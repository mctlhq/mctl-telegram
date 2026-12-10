package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"modernc.org/sqlite"
)

// driverFor inspects the DSN scheme and returns the database/sql driver name
// plus a flag for "is Postgres" so Migrate() can pick the right dialect.
func driverFor(dsn string) (driver string, isPg bool) {
	switch {
	case strings.HasPrefix(dsn, "postgres://"), strings.HasPrefix(dsn, "postgresql://"):
		return "pgx", true
	default:
		return "sqlite", false
	}
}

// Open opens a database connection. SQLite (modernc, pure Go) for `file:...`
// DSNs and any unrecognized prefix; pgx/stdlib for `postgres://`.
// maxOpenConns and maxIdleConns are Postgres-only tuning knobs; pass 0 to
// keep the prior defaults (10 open, 2 idle). SQLite always uses 1 open conn.
// Open makes exactly one connect-and-ping attempt and returns immediately on
// failure; see OpenWithRetry for the bounded-retry variant used by the
// server's startup path.
func Open(ctx context.Context, dsn string, maxOpenConns, maxIdleConns int) (*sql.DB, error) {
	driver, isPg := driverFor(dsn)
	dbConn, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", driver, err)
	}
	if err := dbConn.PingContext(ctx); err != nil {
		_ = dbConn.Close()
		return nil, fmt.Errorf("ping %s: %w", driver, err)
	}
	if isPg {
		open := 10
		if maxOpenConns > 0 {
			open = maxOpenConns
		}
		idle := 2
		if maxIdleConns > 0 {
			idle = maxIdleConns
		}
		dbConn.SetMaxOpenConns(open)
		dbConn.SetMaxIdleConns(idle)
	} else {
		dbConn.SetMaxOpenConns(1)
	}
	return dbConn, nil
}

// Migrate applies the schema for whichever dialect Open chose. Idempotent.
// Migrate brings the schema up to date. ttlExemptTelegramIDs, when given,
// are excluded from the expires_at backfill below: those identities are meant
// to carry NULL (no absolute expiry), and re-arming them here — even for the
// few lines until ReconcileTTLExemptions clears it again — is visible to every
// other replica sharing this database. For an identity already past the
// original 90-day mark the backfilled deadline is in the past the instant it
// is written, so a concurrent sweeper tick or an inline CheckSessionValid on
// another replica could revoke the row for good, reproducing #409 on a routine
// rolling restart. Excluding them here means the intermediate state never
// exists.
//
// Passing no ids re-arms every NULL row, which is exactly how an identity
// dropped from the exemption list gets its TTL back.
//
// On Postgres every step runs on one connection that holds the
// session-level advisory lock migrateLockKey (migrate_lock.go), so two
// replicas starting together migrate one after the other.
func Migrate(ctx context.Context, dbConn *sql.DB, ttlExemptTelegramIDs ...int64) error {
	pg, err := dialectOf(dbConn)
	if err != nil {
		return err
	}
	if !pg {
		// SQLite serves one process (MaxOpenConns 1): nothing to race.
		return migrate(ctx, dbConn, false, ttlExemptTelegramIDs)
	}
	return withMigrateLock(ctx, dbConn, func(conn migrateDB) error {
		return migrate(ctx, conn, true, ttlExemptTelegramIDs)
	})
}

// dialectOf reports whether dbConn is a Postgres pool, from the driver Open
// registered it with. It does no I/O, so it cannot mistake a failed read for
// "not Postgres": an earlier SQL probe did, and a transient error on
// Postgres then skipped the migration lock and ran the SQLite DDL. A driver
// that is neither is an error, never a guess.
func dialectOf(dbConn *sql.DB) (pg bool, err error) {
	switch d := dbConn.Driver().(type) {
	case *stdlib.Driver:
		return true, nil
	case *sqlite.Driver:
		return false, nil
	default:
		return false, fmt.Errorf("migrate: unsupported database driver %T", d)
	}
}

// migrate applies the schema on dbConn: the pool on SQLite, the locked
// connection on Postgres.
func migrate(ctx context.Context, dbConn migrateDB, pg bool, ttlExemptTelegramIDs []int64) error {
	var stmts []string
	if pg {
		stmts = pgSchema()
	} else {
		stmts = sqliteSchema()
	}
	for _, s := range stmts {
		if _, err := dbConn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("migrate: %w\nstmt: %s", err, s)
		}
	}
	// Stamp the acquisition capture epoch once, so reports can tell a user
	// created before capture existed from one whose write was missed.
	if _, err := dbConn.ExecContext(ctx,
		`INSERT INTO acquisition_capture_epoch(id, enabled_at) VALUES(1, $1) ON CONFLICT DO NOTHING`,
		time.Now().UTC(),
	); err != nil {
		return fmt.Errorf("migrate: stamp acquisition epoch: %w", err)
	}
	if _, err := dbConn.ExecContext(ctx,
		`INSERT INTO connect_audience_epoch(id, enabled_at) VALUES(1, $1) ON CONFLICT DO NOTHING`,
		time.Now().UTC(),
	); err != nil {
		return fmt.Errorf("migrate: stamp connect audience epoch: %w", err)
	}
	// oauth_pending_auth is only present at this point of the migration on
	// Postgres (UseDBForOAuth is Postgres-only; on SQLite pending state is
	// kept in memory and the table does not exist when this ALTER runs, as
	// the SQLite test suite shows), so the column is added on Postgres only.
	if pg {
		if err := addColumnIfMissing(ctx, dbConn, pg, "oauth_pending_auth", "acquisition",
			"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	// Idempotent ALTER passes for columns added after the initial schema.
	// Each is wrapped in dialect-specific existence checks because CREATE
	// TABLE IF NOT EXISTS does not update existing tables, and we cannot
	// modify the original CREATE TABLE without breaking deployments that
	// already have rows.
	if err := addColumnIfMissing(ctx, dbConn, pg, "telegram_accounts", "last_used_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "telegram_accounts", "expires_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// Hash-chain columns on audit_logs (M3.1). Tamper-evident: each new
	// row stores SHA-256(prev_hash || canonical(row)); VerifyAuditChain
	// recomputes the chain and reports the first mismatch.
	if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", "prev_hash",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", "entry_hash",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	// Local Bridge scaffolding (M4). `mode` distinguishes the legacy
	// server-side MTProto path (hosted) from the Local Bridge path where
	// MTProto runs on the user's machine and tg.mctl.ai is a relay only.
	// Defaults to 'hosted' so existing rows keep their behaviour.
	//
	// A sibling `bridge_token_hash` column was declared alongside it and is
	// dropped below; see dropLegacyColumns.
	if err := addColumnIfMissing(ctx, dbConn, pg, "telegram_accounts", "mode",
		"TEXT NOT NULL DEFAULT 'hosted'", "TEXT NOT NULL DEFAULT 'hosted'"); err != nil {
		return err
	}
	// revoked_reason (issue-668): names why a session was revoked, surfaced
	// by the daily digest's onboarding-stage suffix. Values written today:
	// 'disconnect' and 'unauthorized' (RevokeActiveSession / RevokeSessionByID
	// callers; 'unauthorized' = Telegram rejected the auth key),
	// 'login_incomplete' (CheckSessionValid, on a row a login never
	// finished), 'superseded' (SaveSession, on the rows a fresh login
	// replaces), 'idle_expiry' and 'absolute_expiry' (the two TTL sweeps).
	// This set overlaps the SessionsRevokedTotal metric label but neither
	// contains the other: 'delete' is a metric label with no row to carry it
	// (HardDeleteAccount removes the row), and 'superseded' is a row value
	// with no metric label. Nullable, no default, no
	// backfill: a NULL means "revoked before this column existed, or by a
	// path that names no reason", which is a true statement — the same
	// convention call_path above already uses.
	if err := addColumnIfMissing(ctx, dbConn, pg, "telegram_accounts", "revoked_reason",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// revoked_detail: the Telegram error type behind an 'unauthorized'
	// revoke (AUTH_KEY_UNREGISTERED, SESSION_REVOKED, ...). Before it existed
	// the type survived only in logs, so a session killed by Telegram could
	// not be told apart from one the user terminated once Loki's retention
	// had passed. NULL for every other reason.
	if err := addColumnIfMissing(ctx, dbConn, pg, "telegram_accounts", "revoked_detail",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// call_path column on audit_logs (M4). Distinguishes relay-forwarded
	// calls ('local') from server-side hosted calls (''). No DEFAULT: the
	// column is left NULL for rows that pre-date M4 so they stay
	// distinguishable from M4+ rows (which always write a non-NULL value).
	// A non-NULL default ('hosted') would retroactively change the canonical
	// hash input of every pre-M4 row and make VerifyAuditChain report the
	// whole chain as tampered — see hashAuditEntry's NULL handling.
	if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", "call_path",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// reason column on audit_logs (mctl-telegram#696). Operator-only
	// classification of a failing tool call (scope_denied, invalid_argument,
	// telegram_error, ...), populated by internal/mcp's recording wrapper.
	// Nullable with no DEFAULT, following the call_path precedent exactly:
	// reason is deliberately NOT part of hashAuditEntry's input (see
	// internal/db/audit_chain.go), so adding this column and writing it never
	// changes the canonical hash of any row, old or new — VerifyAuditChain
	// stays byte-for-byte unchanged and a rolled-back binary still verifies
	// every row the new binary wrote.
	if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", "reason",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// deny_code on audit_logs (#1271): the stable machine code of a denial,
	// NULL on every row written before it and on every non-denial row. Unlike
	// reason it IS folded into the row hash, but only when non-NULL (marker
	// 0x02, see hashAuditEntry), so NULL rows hash exactly as before. No
	// default and no backfill, for the same reason as call_path above.
	if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", "deny_code",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// Correlation columns on audit_logs (mctl-telegram#617 Slice 2). They
	// record how the call arrived: edge_request_id is Cf-Ray, edge_route is
	// portal/direct decided by Cf-Worker, and mcp_method / mcp_name /
	// protocol_version are the MCP routing headers the Portal forwards.
	// Nullable with no DEFAULT for the same reason call_path is: a non-NULL
	// default would retroactively change the canonical hash input of every
	// older row and make VerifyAuditChain report the whole chain as tampered.
	for _, col := range []string{"edge_request_id", "edge_route", "mcp_method", "mcp_name", "protocol_version"} {
		if err := addColumnIfMissing(ctx, dbConn, pg, "audit_logs", col, "TEXT", "TEXT"); err != nil {
			return err
		}
	}
	// The correlation columns exist to be joined on: a trail is followed by
	// asking "what else carried this ray", which is a scan of audit_logs
	// without this index. Partial where the dialect allows it -- most rows
	// have no edge id (an internal call, a pre-Slice-2 row) and indexing
	// their NULLs buys nothing.
	// Both dialects take the partial form; it runs here rather than with the
	// table DDL because the column it indexes is added above.
	if _, err := dbConn.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_edge_request_id
		 ON audit_logs(edge_request_id) WHERE edge_request_id IS NOT NULL`); err != nil {
		return fmt.Errorf("create idx_audit_logs_edge_request_id: %w", err)
	}
	// Telegram-native identity columns (users): replaces github_login as the
	// primary key. github_login becomes nullable so widget-issued user rows
	// (which never have a GitHub login) can coexist with legacy ones during
	// the rollout.
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_login_id",
		"BIGINT", "INTEGER"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_username",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_display_name",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// account_deleted_at: when HardDeleteAccount last ran for this user. The
	// users row survives a delete, so the authorization-code exchange reads
	// this to refuse a code issued before the delete (#796).
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "account_deleted_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// access_tier: DB-backed client allowlist. NULL/'none' = unprivileged,
	// 'client' = telegram:* scopes for the user's own account. Admins stay on
	// the TG_LOGIN_ADMINS env allowlist; this column only governs the client
	// tier so it can be managed at runtime via the admin MCP tools.
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "access_tier",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// Client identity/notification model (issue-438). All nullable, no
	// defaults, mirroring the audit_logs.call_path reasoning above: a
	// non-NULL default would make a pre-existing row indistinguishable from
	// one that has actually been through identity capture. See
	// db.ResolveIdentityProvenance for how these are read.
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_first_name",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_last_name",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// telegram_language_code: reserved, left unpopulated by any code path
	// today. No verified source for it exists — see design.md's Open
	// questions. Adding the column now means the backfill/provenance story
	// is already in place if a source is later approved.
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "telegram_language_code",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "identity_source",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "identity_captured_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "onboarding_completed_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "users", "last_seen_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "oauth_refresh_tokens", "client_name",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Rotation-replay grace window (fixes invalid_grant on legitimate refresh
	// races): parent_token_hash lets a replayed predecessor be verified
	// against its live successor with one indexed lookup, mirroring mctl-api.
	// revoked_reason distinguishes a row superseded by normal rotation
	// ('rotated') from one killed by reuse detection or an operator action
	// ('reuse_detected' / 'explicit_revoke') — RevokedAt alone can't tell
	// these apart, and only 'rotated' rows within the grace window are
	// eligible for replay recovery.
	if err := addColumnIfMissing(ctx, dbConn, pg, "oauth_refresh_tokens", "parent_token_hash",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "oauth_refresh_tokens", "revoked_reason",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// redirect_uri of the authorization a refresh-token family descends from,
	// copied onto every rotation, so a tool-profile binding by redirect_uri
	// is re-resolved at refresh (docs/design/core-profiles.md). NULL marks a
	// family issued before the column existed: its redirect_uri is unknown,
	// which the refresh path must not read as "unbound".
	if err := addColumnIfMissing(ctx, dbConn, pg, "oauth_refresh_tokens", "redirect_uri",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	// Unique index on telegram_login_id (partial — NULLs ignored) so multiple
	// pre-migration rows without telegram_login_id remain valid.
	idxStmts := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_telegram_login_id ON users(telegram_login_id) WHERE telegram_login_id IS NOT NULL`,
	}
	for _, s := range idxStmts {
		if _, err := dbConn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("create index: %w\nstmt: %s", err, s)
		}
	}
	// Drop the NOT NULL constraint on users.github_login if present. SQLite
	// cannot alter constraints in-place; in production we run on Postgres
	// (where ALTER COLUMN DROP NOT NULL works) and the SQLite branch keeps
	// the legacy schema for local-dev — that's fine because local-dev never
	// inserts NULL into the column (OperatorLogin is always set).
	if pg {
		if _, err := dbConn.ExecContext(ctx,
			`ALTER TABLE users ALTER COLUMN github_login DROP NOT NULL`,
		); err != nil {
			return fmt.Errorf("drop not null on users.github_login: %w", err)
		}
	}
	// Drop the NOT NULL constraint on telegram_accounts.session_encrypted:
	// local-only accounts (provisioned via ProvisionLocalAccount, never
	// completing a hosted login) have no server-side session to store. Same
	// idempotent, additive pattern as the github_login change above.
	if pg {
		if _, err := dbConn.ExecContext(ctx,
			// Postgres only. An existing local-dev SQLite database keeps
			// session_encrypted NOT NULL forever: SQLite has no ALTER COLUMN
			// and CREATE TABLE IF NOT EXISTS does not revisit an existing
			// table, so the relaxed definition below reaches fresh databases
			// only. Provisioning a local-only account against such a database
			// fails with a NOT NULL constraint error; recreate the dev
			// database. Production is Postgres, so this affects no deployment.
			`ALTER TABLE telegram_accounts ALTER COLUMN session_encrypted DROP NOT NULL`,
		); err != nil {
			return fmt.Errorf("drop not null on telegram_accounts.session_encrypted: %w", err)
		}
	}
	// Backfill: rows that pre-date the columns get last_used_at = connected_at
	// and expires_at = connected_at + 90 days. We do this on every Migrate run
	// rather than as a one-shot script because the platform's gitops loop is
	// re-run on every deploy and we want this to converge regardless.
	backfill := []string{
		`UPDATE telegram_accounts
		 SET last_used_at = connected_at
		 WHERE last_used_at IS NULL AND mode <> 'local'`,
	}
	// Keep exempt identities out of the backfill — see the doc comment.
	exemptClause := ""
	if len(ttlExemptTelegramIDs) > 0 {
		lits := make([]string, 0, len(ttlExemptTelegramIDs))
		for _, id := range ttlExemptTelegramIDs {
			// Integers only: formatted, never interpolated from user input.
			lits = append(lits, strconv.FormatInt(id, 10))
		}
		exemptClause = "\n\t\t\t   AND (telegram_user_id IS NULL OR telegram_user_id NOT IN (" +
			strings.Join(lits, ",") + "))"
	}
	if pg {
		backfill = append(backfill,
			`UPDATE telegram_accounts
			 SET expires_at = connected_at + INTERVAL '90 days'
			 WHERE expires_at IS NULL AND mode <> 'local'`+exemptClause,
		)
	} else {
		// SQLite has no INTERVAL syntax; use the datetime() function.
		backfill = append(backfill,
			`UPDATE telegram_accounts
			 SET expires_at = datetime(connected_at, '+90 days')
			 WHERE expires_at IS NULL AND mode <> 'local'`+exemptClause,
		)
	}
	for _, s := range backfill {
		if _, err := dbConn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("backfill: %w\nstmt: %s", err, s)
		}
	}
	// Client identity backfill (issue-438), same idempotent in-Migrate
	// pattern as the last_used_at/expires_at backfill above.
	//
	// onboarding_completed_at: the earliest non-revoked, finalised
	// telegram_accounts row for the user — see design.md's Open questions
	// for why "first finalised session" was chosen over "OAuth grant time".
	//
	// identity_source = 'backfill_legacy': labels a pre-existing row so its
	// empty first/last name reads as provenance "unknown" (capture never
	// ran), not "not_supplied" (Telegram supplied nothing). Deliberately
	// does NOT split telegram_display_name into first/last name — that
	// column may already hold a username-fallback value written by
	// EnsureUserByTelegramID's effectiveUsername behaviour, and splitting it
	// would fabricate a first/last name that was never actually captured.
	// The runtime writer (Store.SaveSession) stamps onboarding_completed_at
	// on every new session going forward, so this backfill only needs to
	// reach pre-existing rows. The added EXISTS guard bounds it to a
	// one-time backfill: without it, every not-yet-onboarded user (no
	// qualifying telegram_accounts row yet) matches
	// "onboarding_completed_at IS NULL" and gets rewritten to the same NULL
	// value on every boot, forever.
	identityBackfill := []string{
		`UPDATE users SET onboarding_completed_at = (
		     SELECT MIN(ta.connected_at) FROM telegram_accounts ta
		      WHERE ta.user_id = users.id AND ta.revoked_at IS NULL
		        AND ta.telegram_user_id IS NOT NULL)
		  WHERE onboarding_completed_at IS NULL
		    AND EXISTS (
		      SELECT 1 FROM telegram_accounts ta
		       WHERE ta.user_id = users.id AND ta.revoked_at IS NULL
		         AND ta.telegram_user_id IS NOT NULL)`,
		`UPDATE users SET identity_source = 'backfill_legacy'
		  WHERE identity_source IS NULL AND telegram_login_id IS NOT NULL`,
	}
	for _, s := range identityBackfill {
		if _, err := dbConn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("identity backfill: %w\nstmt: %s", err, s)
		}
	}
	// Communication-agent domain tables (M6). Kept in a separate file so the
	// agent schema evolves without touching the core auth/session tables.
	if err := migrateAgent(ctx, dbConn, pg); err != nil {
		return err
	}
	// Local Bridge device-bound credentials (issue-483). All four columns are
	// additive and nullable (device_pubkey_algo carries a default so existing
	// rows read as 'ed25519'), so this migration is safe to run against an
	// existing local dev DB or a fresh one, and idempotent on re-run via
	// addColumnIfMissing.
	//
	// device_pubkey / device_pubkey_algo: the Ed25519 public key registered at
	// activation (task 3/4) and the algorithm it uses, so issuance/refresh can
	// verify a proof-of-possession signature. A row with no device_pubkey can
	// never complete issuance -- see local_bridge_credential.go.
	if err := addColumnIfMissing(ctx, dbConn, pg, "local_bridge_devices", "device_pubkey",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "local_bridge_devices", "device_pubkey_algo",
		"TEXT NOT NULL DEFAULT 'ed25519'", "TEXT NOT NULL DEFAULT 'ed25519'"); err != nil {
		return err
	}
	// current_jti / credential_issued_at: the ONE credential lineage claimed
	// atomically at first issuance (see local_bridge_credential.go's
	// conditional UPDATE) and carried forward unchanged by every later PoP
	// refresh. revoke_local_bridge_device denylists current_jti to revoke the
	// whole lineage in one call.
	if err := addColumnIfMissing(ctx, dbConn, pg, "local_bridge_devices", "current_jti",
		"TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "local_bridge_devices", "credential_issued_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// user_acquisition.heard_from: the optional answer to "How did you hear
	// about us?" on the connect screen. Empty means no answer.
	if err := addColumnIfMissing(ctx, dbConn, pg, "user_acquisition", "heard_from",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// broadcast_campaigns.end_reason (issue-439 delivery): why a campaign
	// ended without delivering to its whole audience -- e.g. the audience
	// grew past the recipient limit between approval and execution. Empty
	// for a campaign that simply ran to completion or was cancelled by an
	// operator (cancelled_by says who).
	if err := addColumnIfMissing(ctx, dbConn, pg, "broadcast_campaigns", "end_reason",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// broadcast_campaigns.source_* (issue-683): the frozen product-update
	// digest a campaign was prepared from -- (digest id, version, content
	// hash). NULL for manual campaigns and every campaign that predates it;
	// written in the campaign's own INSERT by Store.CreateBroadcastCampaign
	// and never changed afterwards.
	for _, col := range []struct{ name, typ string }{
		{"source_digest_id", "TEXT"},
		{"source_digest_version", "INTEGER"},
		{"source_content_hash", "TEXT"},
	} {
		if err := addColumnIfMissing(ctx, dbConn, pg, "broadcast_campaigns", col.name, col.typ, col.typ); err != nil {
			return err
		}
	}
	// broadcast_campaigns.content_format (issue #1209): "plain" (no parse
	// mode, the behaviour before this column) or "html". Existing rows
	// default to plain, which is how they were sent and hashed.
	if err := addColumnIfMissing(ctx, dbConn, pg, "broadcast_campaigns", "content_format",
		"TEXT NOT NULL DEFAULT 'plain'", "TEXT NOT NULL DEFAULT 'plain'"); err != nil {
		return err
	}
	// At most one prepared/approved/sending digest campaign per category
	// (issue-683 Guard 2), held by the database so two concurrent
	// prepare-from-digest submits cannot both insert. Created here rather
	// than in sqliteSchema/pgSchema because it names source_digest_id, which
	// an older database only has once the loop above has run. The same
	// statement is valid in both dialects. Manual campaigns are outside the
	// index; CreateBroadcastCampaign's NOT EXISTS keeps a digest campaign
	// out of a category a manual one already occupies -- but only a manual
	// row that is already committed, since that read is not atomic against a
	// concurrent manual prepare.
	if _, err := dbConn.ExecContext(ctx,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_broadcast_campaigns_digest_category_active
		   ON broadcast_campaigns(category)
		   WHERE source_digest_id IS NOT NULL AND state IN ('prepared', 'approved', 'sending')`); err != nil {
		return fmt.Errorf("create idx_broadcast_campaigns_digest_category_active: %w", err)
	}
	if err := ensureCampaignSourceDigestFK(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant connections (issue #1314); DDL in pa_connections.go.
	if err := migratePAConnections(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant linking secrets (issue #1314); DDL in pa_linking.go.
	if err := migratePALinking(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant consent and conversation state (issue #1313
	// slice b); DDL in pa_convo.go.
	if err := migratePAConvo(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant run-loop queue, ledger and rate window (issue
	// #1313 slice d1); DDL in pa_jobs.go. After pa_convo: it adds a
	// column to pa_updates.
	if err := migratePAJobs(ctx, dbConn, pg); err != nil {
		return err
	}
	if err := migratePAOutbox(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant approval and dispatch ledger (issue #1320 slice
	// P2-S2); DDL in pa_approvals.go.
	if err := migratePAApprovals(ctx, dbConn, pg); err != nil {
		return err
	}
	// Personal Assistant standing permissions (issue #1320 slice P2-S10);
	// DDL in pa_permissions.go.
	if err := migratePAPermissions(ctx, dbConn, pg); err != nil {
		return err
	}
	// Queue of Personal Assistant audit events that are not tool calls
	// (issue #1320 slice P2-S15a); DDL in pa_audit_events.go.
	if err := migratePAAuditEvents(ctx, dbConn, pg); err != nil {
		return err
	}
	return dropLegacyColumns(ctx, dbConn, pg)
}

// dropLegacyColumns removes columns that were declared for a design that was
// then implemented some other way. Runs after the additive pass, so a fresh
// database creates its tables, adds nothing, and drops nothing.
//
// telegram_accounts.bridge_token_hash (M4): declared as the SHA-256 of the
// most recent daemon registration JWT, to "drop stale connections when a new
// token rotates in", and never read or written by any code path. Both halves
// of its job were answered elsewhere:
//
//   - Evicting the stale connection is Hub.Register's (internal/bridge/hub.go),
//     which replaces h.conn[userID] and retires the predecessor on every
//     registration, whatever token it arrived with. A stored hash would not
//     change that decision.
//   - Tying a registered daemon to an issued credential is
//     local_bridge_devices.current_jti / credential_issued_at, claimed
//     atomically at first issuance and denylisted wholesale by
//     revoke_local_bridge_device. That is per device, which is the granularity
//     the question actually has; bridge_token_hash sits on telegram_accounts
//     and so cannot represent a user's second daemon at all.
//
// Wiring it up now would mean a coarser second source of truth for a question
// already answered, so it goes instead. Dropping rather than leaving it is the
// point: DESIGN.md described it as load-bearing, which is a live trap for the
// next reader.
func dropLegacyColumns(ctx context.Context, dbConn migrateDB, pg bool) error {
	return dropColumnIfPresent(ctx, dbConn, pg, "telegram_accounts", "bridge_token_hash")
}

// columnExists reports whether table already has column, in whichever dialect
// is in play. Both catalogs are ordinary reads that take no table lock:
// pg_attribute for Postgres and the pragma table for SQLite.
func columnExists(ctx context.Context, dbConn migrateDB, pg bool, table, column string) (bool, error) {
	q := `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`
	if pg {
		// Resolved through to_regclass so the lookup lands on exactly the
		// table the DDL below will alter. The obvious spellings both get this
		// wrong in opposite directions: an unqualified information_schema
		// table_name matches a same-named table in ANY schema, while
		// table_schema = current_schema() sees only the FIRST schema on the
		// search path -- but an unqualified ALTER TABLE resolves through the
		// whole path, so a table living in a later schema would be reported
		// as column-less and the migration would silently skip it.
		// to_regclass applies the same resolution rules as the statement, and
		// yields NULL (hence count 0) when the table does not exist at all.
		q = `SELECT count(*) FROM pg_attribute
		     WHERE attrelid = to_regclass($1) AND attname = $2
		       AND attnum > 0 AND NOT attisdropped`
	}
	var count int
	if err := dbConn.QueryRowContext(ctx, q, table, column).Scan(&count); err != nil {
		return false, fmt.Errorf("look up column %s.%s: %w", table, column, err)
	}
	return count > 0, nil
}

// dropColumnIfPresent runs an ALTER TABLE ... DROP COLUMN that is a no-op when
// the column is already gone -- the mirror of addColumnIfMissing.
//
// Both dialects pre-check the catalog and issue no DDL at all when there is
// nothing to drop, for reasons that differ per dialect but land in the same
// place:
//
//   - Postgres would accept a bare DROP COLUMN IF EXISTS, but IF EXISTS is
//     evaluated after the lock is taken, so an unconditional statement makes
//     every pod boot for the life of the deployment briefly hold an ACCESS
//     EXCLUSIVE lock on the table to discover there is nothing to do. Migrate
//     runs on every start, so that is the steady state, not a one-off. With the
//     pre-check the steady state is a catalog read that takes no table lock.
//     Note this holds for the drop pass only: the additive pass above still
//     issues its ADD COLUMN IF NOT EXISTS statements unconditionally on
//     Postgres, so Migrate as a whole has not stopped taking that lock. Making
//     it so is a separate change, not a claim this comment makes.
//   - SQLite has neither the IF EXISTS clause nor DROP COLUMN at all before
//     3.35.0, so the pre-check is what keeps an older SQLite working: it never
//     reaches the unsupported statement unless the column exists, and a
//     database old enough to lack DROP COLUMN support predates the column.
//
// The Postgres statement keeps its IF EXISTS anyway. The pre-check is not a
// lock: two pods can boot together, both read "present", and both issue the
// drop, and IF EXISTS is what makes the loser a no-op instead of an error that
// crashloops it.
func dropColumnIfPresent(ctx context.Context, dbConn migrateDB, pg bool, table, column string) error {
	present, err := columnExists(ctx, dbConn, pg, table, column)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	stmt := fmt.Sprintf(`ALTER TABLE %s DROP COLUMN %s`, table, column)
	if pg {
		stmt = fmt.Sprintf(`ALTER TABLE %s DROP COLUMN IF EXISTS %s`, table, column)
	}
	if _, err := dbConn.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("drop column %s.%s: %w", table, column, err)
	}
	return nil
}

// addColumnIfMissing runs an ALTER TABLE ... ADD COLUMN that is a no-op when
// the column is already present. Postgres has `ADD COLUMN IF NOT EXISTS`
// natively; SQLite needs us to inspect pragma_table_info first and skip the
// ALTER when the column is there. Used by Migrate() to fold post-launch
// schema additions into a single idempotent pass.
func addColumnIfMissing(ctx context.Context, dbConn migrateDB, pg bool, table, column, pgType, sqliteType string) error {
	if pg {
		stmt := fmt.Sprintf(
			`ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s`,
			table, column, pgType,
		)
		if _, err := dbConn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("add column %s.%s: %w", table, column, err)
		}
		return nil
	}
	// SQLite path: check column existence via pragma_table_info.
	var count int
	if err := dbConn.QueryRowContext(ctx,
		`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`,
		table, column,
	).Scan(&count); err != nil {
		return fmt.Errorf("pragma table_info(%s): %w", table, err)
	}
	if count > 0 {
		return nil
	}
	stmt := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, sqliteType)
	if _, err := dbConn.ExecContext(ctx, stmt); err != nil {
		return fmt.Errorf("add column %s.%s: %w", table, column, err)
	}
	return nil
}

// ensureCampaignSourceDigestFK makes a campaign's source_ref a reference the
// database holds (issue-683, #715 review): the three source_* columns are
// all NULL (a manual campaign) or all set, and a set (source_digest_id,
// source_digest_version) names a stored product_update_digests row, which
// cannot then be deleted. Without it, DiscardUnusedProductUpdateDigest's
// "no campaign names this digest" read could race a concurrent
// CreateBroadcastCampaign and delete a digest the new campaign names.
//
// Postgres gets a real composite foreign key (ON DELETE RESTRICT) and a
// CHECK. Both are added by ALTER TABLE because the columns themselves are
// added by ALTER on an older database; a replica that loses the race to add
// them treats duplicate_object as done. Both are NOT VALID (as 60e4ad2 first
// added the foreign key), so a database holding an older orphan still
// starts; every new or changed row is checked regardless. A database that
// already has 60e4ad2's fk_broadcast_campaigns_source_digest keeps it: same
// name, same columns, and NO ACTION refuses the same deletes as RESTRICT.
//
// The ALTERs run only when a constraint is missing (the first boot after
// this change): ADD CONSTRAINT locks the table before it can find the name
// taken, and Migrate runs on every start (see dropColumnIfPresent).
//
// SQLite cannot add a constraint to an existing table, and this service
// runs it with PRAGMA foreign_keys off, so the same rules are triggers. The
// two reference triggers raise sqliteSourceDigestNotStored and
// sqliteSourceDigestReferenced, which isSourceDigestFKViolation matches; the completeness trigger raises "CHECK
// constraint failed", which nothing maps -- a half-set source_ref is a
// programming error, not an operator refusal.
func ensureCampaignSourceDigestFK(ctx context.Context, dbConn migrateDB, pg bool) error {
	var stmts []string
	if pg {
		stmts = []string{`DO $$
DECLARE
	have_check boolean;
	have_fk    boolean;
BEGIN
	-- Steady state (every boot after the first): both constraints exist, and
	-- this catalog read is all the block does -- no table lock, so a pod
	-- start never queues behind, or in front of, live broadcast traffic.
	SELECT EXISTS (SELECT 1 FROM pg_constraint
	                WHERE conrelid = to_regclass('broadcast_campaigns')
	                  AND conname = 'chk_broadcast_campaigns_source_ref_complete'),
	       EXISTS (SELECT 1 FROM pg_constraint
	                WHERE conrelid = to_regclass('broadcast_campaigns')
	                  AND conname = 'fk_broadcast_campaigns_source_digest')
	  INTO have_check, have_fk;
	IF have_check AND have_fk THEN
		RETURN;
	END IF;
	-- Lock product_update_digests first, in the mode
	-- DiscardUnusedProductUpdateDigest takes, so this block acquires locks in
	-- the same order (digests, then campaigns) and cannot deadlock with it.
	LOCK TABLE product_update_digests IN SHARE ROW EXCLUSIVE MODE;
	-- duplicate_object covers a replica that added the constraint between
	-- the read above and this ALTER.
	IF NOT have_check THEN
		BEGIN
			ALTER TABLE broadcast_campaigns ADD CONSTRAINT chk_broadcast_campaigns_source_ref_complete
				CHECK ((source_digest_id IS NULL) = (source_digest_version IS NULL)
				   AND (source_digest_id IS NULL) = (source_content_hash IS NULL)) NOT VALID;
		EXCEPTION WHEN duplicate_object THEN NULL;
		END;
	END IF;
	IF NOT have_fk THEN
		BEGIN
			ALTER TABLE broadcast_campaigns ADD CONSTRAINT fk_broadcast_campaigns_source_digest
				FOREIGN KEY (source_digest_id, source_digest_version)
				REFERENCES product_update_digests(id, version) ON DELETE RESTRICT NOT VALID;
		EXCEPTION WHEN duplicate_object THEN NULL;
		END;
	END IF;
END $$`}
	} else {
		const check = `SELECT RAISE(ABORT, 'CHECK constraint failed: broadcast_campaigns source_ref is incomplete')
			 WHERE (NEW.source_digest_id IS NULL) <> (NEW.source_digest_version IS NULL)
			    OR (NEW.source_digest_id IS NULL) <> (NEW.source_content_hash IS NULL);
			SELECT RAISE(ABORT, '` + sqliteSourceDigestNotStored + `')
			 WHERE NEW.source_digest_id IS NOT NULL
			   AND NOT EXISTS (SELECT 1 FROM product_update_digests
			                    WHERE id = NEW.source_digest_id AND version = NEW.source_digest_version);`
		stmts = []string{
			`CREATE TRIGGER IF NOT EXISTS trg_broadcast_campaigns_source_digest_insert
			 BEFORE INSERT ON broadcast_campaigns BEGIN ` + check + ` END`,
			`CREATE TRIGGER IF NOT EXISTS trg_broadcast_campaigns_source_digest_update
			 BEFORE UPDATE OF source_digest_id, source_digest_version, source_content_hash ON broadcast_campaigns
			 BEGIN ` + check + ` END`,
			`CREATE TRIGGER IF NOT EXISTS trg_product_update_digests_restrict_delete
			 BEFORE DELETE ON product_update_digests BEGIN
			  SELECT RAISE(ABORT, '` + sqliteSourceDigestReferenced + `')
			   WHERE EXISTS (SELECT 1 FROM broadcast_campaigns
			                  WHERE source_digest_id = OLD.id AND source_digest_version = OLD.version);
			 END`,
		}
	}
	for _, stmt := range stmts {
		if _, err := dbConn.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("campaign source digest reference: %w", err)
		}
	}
	return nil
}

// The SQLite trigger errors that stand in for
// fk_broadcast_campaigns_source_digest. The text is part of the trigger
// definition already created in existing databases (CREATE TRIGGER IF NOT
// EXISTS never rewrites it), so it must not change.
const (
	sqliteSourceDigestNotStored  = "FOREIGN KEY constraint failed: broadcast_campaigns source digest is not stored"
	sqliteSourceDigestReferenced = "FOREIGN KEY constraint failed: product update digest is a campaign source"
)

// isSourceDigestFKViolation reports whether err is a violation of the
// campaign source digest reference specifically: SQLSTATE 23503 on
// fk_broadcast_campaigns_source_digest on Postgres, or one of the two
// reference trigger errors on SQLite. Any other foreign key (created_by,
// approved_by, ...) is not this refusal and stays an error.
func isSourceDigestFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23503" && pgErr.ConstraintName == "fk_broadcast_campaigns_source_digest"
	}
	return err != nil && (strings.Contains(err.Error(), sqliteSourceDigestNotStored) ||
		strings.Contains(err.Error(), sqliteSourceDigestReferenced))
}

func sqliteSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			github_login TEXT UNIQUE NOT NULL,
			email TEXT,
			provider TEXT NOT NULL DEFAULT 'local-dev',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS telegram_accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			telegram_user_id INTEGER,
			display_name TEXT,
			username TEXT,
			session_encrypted BLOB,
			send_enabled INTEGER NOT NULL DEFAULT 0,
			connected_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			revoked_at DATETIME,
			last_used_at DATETIME,
			expires_at DATETIME,
			mode TEXT NOT NULL DEFAULT 'hosted',
			revoked_reason TEXT,
			revoked_detail TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_telegram_accounts_user_active ON telegram_accounts(user_id) WHERE revoked_at IS NULL`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER REFERENCES users(id),
			tool_name TEXT NOT NULL,
			peer_redacted TEXT,
			status TEXT NOT NULL,
			error TEXT,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			prev_hash BLOB,
			entry_hash BLOB
		)`,
		// OAuth refresh tokens (M5). The opaque token string is never stored —
		// only token_hash (SHA-256). family_id ties a token to its rotation
		// lineage so a replayed (already-rotated) token can revoke the family.
		`CREATE TABLE IF NOT EXISTS oauth_refresh_tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			family_id TEXT NOT NULL,
			token_hash BLOB NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client_id TEXT NOT NULL,
			telegram_id INTEGER NOT NULL,
			telegram_username TEXT,
			scope TEXT,
			client_name TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			expires_at DATETIME NOT NULL,
			revoked_at DATETIME,
			parent_token_hash BLOB,
			revoked_reason TEXT,
			redirect_uri TEXT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_hash ON oauth_refresh_tokens(token_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_family ON oauth_refresh_tokens(family_id)`,
		// Worker token revocations (jti denylist). A row with jti set is a
		// single-token revocation; a row with jti NULL is a blanket
		// revocation for telegram_id (every worker token for that id issued
		// at or before revoked_at). Expected to hold single-digit rows —
		// see internal/auth/localjwt.RevocationCache, which caches this
		// table rather than querying it per request.
		`CREATE TABLE IF NOT EXISTS worker_token_revocations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			jti TEXT,
			telegram_id INTEGER NOT NULL,
			revoked_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			reason TEXT,
			revoked_by INTEGER
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_worker_token_revocations_jti ON worker_token_revocations(jti) WHERE jti IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_worker_token_revocations_tg ON worker_token_revocations(telegram_id)`,
		// Local Bridge device registry (issue-481). One row per registered
		// daemon installation, distinct from the account-wide
		// telegram_accounts.mode flag. Additive only: nothing reads or
		// writes this table yet (see internal/db/local_bridge_devices.go).
		`CREATE TABLE IF NOT EXISTS local_bridge_devices (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			device_id TEXT NOT NULL,
			device_label TEXT,
			idempotency_key TEXT,
			registered_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_seen_at DATETIME,
			revoked_at DATETIME,
			revoked_reason TEXT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_local_bridge_devices_device_id ON local_bridge_devices(device_id)`,
		// Scoped to (user_id, idempotency_key), not idempotency_key alone:
		// the key is client-supplied, so a global unique index lets one
		// user's retry token collide with another's, silently dropping the
		// second registration.
		//
		// Also scoped to live rows. The original predicate covered revoked
		// rows too, which made revocation irreversible: the unique index
		// blocked inserting a replacement, so RegisterDevice's read-back
		// handed back the revoked device_id forever. Dropped and recreated
		// under a new name so existing deployments migrate on boot; the DROP
		// is a no-op on every run after the first.
		//
		// Dropping in place is safe here only because this service deploys
		// stop-before-start: platform-gitops pins mctl-telegram to
		// strategy: Recreate with a single replica, because MTProto auth
		// keys must never be opened by overlapping pods. No pre-#490
		// instance is ever running against the migrated schema. Under a
		// rolling deployment it would not be safe: an old pod's ON CONFLICT
		// names the wider predicate (idempotency_key IS NOT NULL), which
		// does not imply this index's narrower one, so Postgres would find
		// no arbiter index and fail every registration with "no unique or
		// exclusion constraint matching the ON CONFLICT specification".
		// The same asymmetry makes this migration forward-only: rolling the
		// image back to a pre-#490 build after it has run breaks device
		// registration until the old index is recreated by hand.
		`DROP INDEX IF EXISTS idx_local_bridge_devices_idempotency_key`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_local_bridge_devices_idem_live ON local_bridge_devices(user_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND revoked_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_local_bridge_devices_user ON local_bridge_devices(user_id) WHERE revoked_at IS NULL`,
		// Bot reachability (issue-438): whether the login bot may currently
		// initiate a chat with the client, observed only from real delivery
		// results (see internal/notify) -- never probed. One row per user;
		// see Store.RecordBotReachability.
		`CREATE TABLE IF NOT EXISTS client_bot_reachability (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			state TEXT NOT NULL DEFAULT 'unknown',
			reason_code TEXT NOT NULL DEFAULT '',
			observed_at DATETIME,
			source TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// Notification preferences (issue-438): one row per (user, category)
		// only once a client has explicitly decided; absent rows resolve to
		// the Go-computed defaults in Store.ResolveNotificationPrefs so
		// "never decided" stays distinguishable from "decided, then
		// unsubscribed".
		`CREATE TABLE IF NOT EXISTS client_notification_prefs (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			category TEXT NOT NULL,
			state TEXT NOT NULL,
			source TEXT NOT NULL,
			decided_at DATETIME NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (user_id, category)
		)`,
		// Inbound Bot API updates (issue-619). The row IS the acknowledgement
		// boundary: the long-poll loop derives its next getUpdates offset from
		// MAX(update_id) in this table, never from the batch it holds in
		// memory, so an update is only confirmed to Telegram once it is
		// durably here. update_id is Telegram's own identifier and is the
		// primary key, which is what makes acceptance idempotent -- a
		// redelivered update hits ON CONFLICT DO NOTHING and is never
		// dispatched twice.
		//
		// No message text, callback payload, phone number or raw update JSON
		// is stored. kind and chat_id are the routing facts the registry
		// needs; everything else is deliberately dropped at the boundary, so
		// there is no retention question and nothing sensitive to leak from
		// this table. See internal/bot for the parse.
		//
		// processed_at NULL means accepted-but-not-yet-dispatched, which is
		// precisely the state a crash between acceptance and dispatch leaves
		// behind, and is what the startup sweep looks for.
		`CREATE TABLE IF NOT EXISTS bot_updates (
			update_id INTEGER PRIMARY KEY,
			kind TEXT NOT NULL,
			chat_id INTEGER,
			received_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			claimed_at DATETIME,
			processed_at DATETIME,
			outcome TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bot_updates_pending ON bot_updates(update_id) WHERE processed_at IS NULL`,
		// Personal Assistant bot webhook deliveries (issue #1313, threat
		// model T4). A separate table from bot_updates because the PA is a
		// different bot and update_id is only unique per bot. The primary key
		// is the deduplication: a Telegram retry of an update that was
		// already handled hits ON CONFLICT DO NOTHING and never causes a
		// second run or a second budget charge. Only the id and the time are
		// stored -- no chat id, no principal, no content.
		`CREATE TABLE IF NOT EXISTS pa_updates (
			update_id INTEGER PRIMARY KEY,
			received_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// Broadcast campaigns (issue-439). One row per prepared broadcast;
		// the row is also the approval record. content_hash and
		// selector_hash are what a human approval is bound to -- see
		// Store.ApproveBroadcastCampaign, whose single conditional UPDATE
		// makes approval single-use. content is the exact normalized text
		// that will be delivered (operator copy, never private chat
		// content). preview_counts is the JSON eligible/skipped summary
		// shown at prepare time, kept so the approver sees what was
		// previewed rather than a number recomputed later.
		`CREATE TABLE IF NOT EXISTS broadcast_campaigns (
			id TEXT PRIMARY KEY,
			state TEXT NOT NULL,
			category TEXT NOT NULL,
			selector_json TEXT NOT NULL,
			selector_hash TEXT NOT NULL,
			content TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			created_by INTEGER NOT NULL REFERENCES users(id),
			surface TEXT NOT NULL DEFAULT '',
			recipient_limit INTEGER NOT NULL,
			preview_counts TEXT NOT NULL DEFAULT '{}',
			expires_at DATETIME NOT NULL,
			approved_by INTEGER REFERENCES users(id),
			approved_at DATETIME,
			cancelled_by INTEGER REFERENCES users(id),
			cancelled_at DATETIME,
			completed_at DATETIME,
			end_reason TEXT NOT NULL DEFAULT '',
			source_digest_id TEXT,
			source_digest_version INTEGER,
			source_content_hash TEXT,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_broadcast_campaigns_state ON broadcast_campaigns(state, created_at)`,
		// Broadcast deliveries (issue-439): one row per (campaign,
		// recipient), materialized when an approved campaign starts. The
		// primary key IS the idempotency key -- a recipient can be queued
		// for a campaign exactly once, however often materialization runs.
		// status: pending -> sending -> delivered | skipped | failed, or
		// sending -> pending again for a bounded transient retry. A row
		// found in sending after its lease is never re-sent (the outcome is
		// unknown), so a crash cannot duplicate a message. reason carries
		// only a machine code (skip reason, classifier reason code), never
		// Telegram's response text.
		`CREATE TABLE IF NOT EXISTS broadcast_deliveries (
			campaign_id TEXT NOT NULL REFERENCES broadcast_campaigns(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			telegram_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_attempt_at DATETIME NOT NULL,
			claimed_at DATETIME,
			finished_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (campaign_id, user_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_broadcast_deliveries_due ON broadcast_deliveries(status, next_attempt_at)`,
		// Product-update digests (issue-683). The feed itself lives in the
		// repository (docs/product-updates/*.yaml); the database holds only
		// what was frozen and sent from it. A row is a frozen, content-
		// addressed digest (productupdate.FreezeDigest) and is never updated:
		// (id, version) is written once, and Store.SaveProductUpdateDigest
		// refuses the same key with different content. source_refs is the
		// JSON array of "<file>@content-sha256:<hex>" refs, one per entry.
		`CREATE TABLE IF NOT EXISTS product_update_digests (
			id TEXT NOT NULL,
			version INTEGER NOT NULL,
			category TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			source_refs TEXT NOT NULL,
			created_by INTEGER NOT NULL REFERENCES users(id),
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (id, version)
		)`,
		// Product-update publications (issue-683): which feed entries each
		// digest carried. The set of entry ids here is the "published" input
		// to productupdate.DigestCandidates, which is what keeps an entry out
		// of a second digest across releases and channels.
		`CREATE TABLE IF NOT EXISTS product_update_publications (
			digest_id TEXT NOT NULL,
			digest_version INTEGER NOT NULL,
			entry_id TEXT NOT NULL,
			PRIMARY KEY (digest_id, digest_version, entry_id),
			FOREIGN KEY (digest_id, digest_version) REFERENCES product_update_digests(id, version)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_product_update_publications_entry ON product_update_publications(entry_id)`,
		// Product-update entry owners (issue-683): the one digest id that may
		// carry each entry. The primary key is what holds "an entry is carried
		// by at most one digest id" in the database itself, so the invariant
		// does not depend on SaveProductUpdateDigest's Postgres table lock
		// being taken (it is skipped when the dialect probe fails). Later
		// versions of the owning digest carry the entry again freely.
		`CREATE TABLE IF NOT EXISTS product_update_entry_owners (
			entry_id TEXT NOT NULL PRIMARY KEY,
			digest_id TEXT NOT NULL
		)`,
		// Telegram DC stamp (issue #854): which datacenters, production or
		// test, the sessions in this store belong to. One row; see
		// EnsureDCMode.
		`CREATE TABLE IF NOT EXISTS telegram_dc_mode (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			mode TEXT NOT NULL CHECK (mode IN ('production', 'test')),
			stamped_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// Connect first-call funnel (issue #960): one row per
		// authorization_code grant, closed by the first successful MCP call
		// from the same user and client or classified by the reconciler once
		// its window is over. client_id is stored only to match the call to
		// the grant; metrics carry the bounded client label. See
		// connect_first_call.go.
		`CREATE TABLE IF NOT EXISTS connect_first_call (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client_id TEXT NOT NULL,
			client TEXT NOT NULL,
			granted_at DATETIME NOT NULL,
			outcome TEXT,
			reason TEXT NOT NULL DEFAULT '',
			classified_at DATETIME
		)`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_open ON connect_first_call(user_id, client_id, granted_at) WHERE outcome IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_granted ON connect_first_call(granted_at) WHERE outcome IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_classified ON connect_first_call(classified_at) WHERE outcome IS NOT NULL`,
		// Sign-up acquisition source (issue-1072): one immutable row per user,
		// written once when the users row is created. See acquisition.go.
		`CREATE TABLE IF NOT EXISTS user_acquisition (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			state TEXT NOT NULL CHECK (state IN ('attributed','direct','unknown')),
			referrer_host TEXT NOT NULL DEFAULT '',
			utm_source TEXT NOT NULL DEFAULT '',
			utm_medium TEXT NOT NULL DEFAULT '',
			utm_campaign TEXT NOT NULL DEFAULT '',
			utm_content TEXT NOT NULL DEFAULT '',
			utm_term TEXT NOT NULL DEFAULT '',
			landing_path TEXT NOT NULL DEFAULT '',
			mcp_client TEXT NOT NULL DEFAULT '',
			captured_at DATETIME NOT NULL,
			recorded_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS acquisition_capture_epoch (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			enabled_at DATETIME NOT NULL
		)`,
		// Connect audience counters: monthly counts of completed sign-ins by
		// country and, separately, by language. Deliberately no account,
		// client, or timestamp; see connect_audience.go.
		`CREATE TABLE IF NOT EXISTS connect_audience_monthly (
			month TEXT NOT NULL,
			dimension TEXT NOT NULL CHECK (dimension IN ('country','language')),
			value TEXT NOT NULL,
			count BIGINT NOT NULL,
			PRIMARY KEY (month, dimension, value)
		)`,
		// When counting began, so an earlier month reads as not collected
		// and never as zero.
		`CREATE TABLE IF NOT EXISTS connect_audience_epoch (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			enabled_at DATETIME NOT NULL
		)`,
		// Dialogs hidden from every connected client (mctl-telegram#1152);
		// see hidden_dialogs.go.
		`CREATE TABLE IF NOT EXISTS hidden_dialogs (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			peer TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			hidden_at DATETIME NOT NULL,
			PRIMARY KEY (user_id, peer)
		)`,
		// Dashboard templates (MCP Apps). One row per custom template for
		// one account. The body is the validated tg-dashboard/v1 document.
		// Built-in templates are not stored here. No message text is copied
		// into this table by the server; the body is the template the
		// account author saved.
		`CREATE TABLE IF NOT EXISTS dashboard_templates (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			template_id TEXT NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (user_id, template_id)
		)`,
	}
}

func pgSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS users (
			id BIGSERIAL PRIMARY KEY,
			github_login TEXT UNIQUE NOT NULL,
			email TEXT,
			provider TEXT NOT NULL DEFAULT 'mctl-api',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS telegram_accounts (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			telegram_user_id BIGINT,
			display_name TEXT,
			username TEXT,
			session_encrypted BYTEA NOT NULL,
			send_enabled BOOLEAN NOT NULL DEFAULT FALSE,
			connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			revoked_at TIMESTAMPTZ,
			last_used_at TIMESTAMPTZ,
			expires_at TIMESTAMPTZ,
			mode TEXT NOT NULL DEFAULT 'hosted',
			revoked_reason TEXT,
			revoked_detail TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_telegram_accounts_user_active ON telegram_accounts(user_id) WHERE revoked_at IS NULL`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT REFERENCES users(id),
			tool_name TEXT NOT NULL,
			peer_redacted TEXT,
			status TEXT NOT NULL,
			error TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			prev_hash BYTEA,
			entry_hash BYTEA
		)`,
		// OAuth refresh tokens (M5). The opaque token string is never stored —
		// only token_hash (SHA-256). family_id ties a token to its rotation
		// lineage so a replayed (already-rotated) token can revoke the family.
		`CREATE TABLE IF NOT EXISTS oauth_refresh_tokens (
			id BIGSERIAL PRIMARY KEY,
			family_id TEXT NOT NULL,
			token_hash BYTEA NOT NULL,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client_id TEXT NOT NULL,
			telegram_id BIGINT NOT NULL,
			telegram_username TEXT,
			scope TEXT,
			client_name TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			expires_at TIMESTAMPTZ NOT NULL,
			revoked_at TIMESTAMPTZ,
			parent_token_hash BYTEA,
			revoked_reason TEXT,
			redirect_uri TEXT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_hash ON oauth_refresh_tokens(token_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_family ON oauth_refresh_tokens(family_id)`,
		// OAuth transient state tables (issue-66). Only created on Postgres; SQLite
		// deployments keep in-memory maps (single-writer contention makes DB-backed
		// OAuth worse there). Tables are idempotent (IF NOT EXISTS) and contain
		// only transient state (TTL <= 10 min for pending/codes; registration TTL
		// default 24h for clients) — safe to drop without user-visible data loss.
		`CREATE TABLE IF NOT EXISTS oauth_pending_auth (
			state              TEXT PRIMARY KEY,
			client_id          TEXT NOT NULL,
			redirect_uri       TEXT NOT NULL,
			client_state       TEXT NOT NULL DEFAULT '',
			code_challenge     TEXT NOT NULL,
			challenge_method   TEXT NOT NULL DEFAULT 'S256',
			scope              TEXT NOT NULL DEFAULT '',
			nonce              TEXT NOT NULL,
			tg_code_verifier   TEXT NOT NULL,
			created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS oauth_auth_codes (
			code                TEXT PRIMARY KEY,
			client_id           TEXT NOT NULL,
			redirect_uri        TEXT NOT NULL,
			code_challenge      TEXT NOT NULL,
			challenge_method    TEXT NOT NULL DEFAULT 'S256',
			telegram_id         BIGINT NOT NULL,
			telegram_username   TEXT NOT NULL DEFAULT '',
			scope               TEXT NOT NULL DEFAULT '',
			created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS oauth_client_registrations (
			client_id      TEXT PRIMARY KEY,
			client_name    TEXT NOT NULL DEFAULT '',
			redirect_uris  TEXT NOT NULL,
			created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// Indexes on created_at for the three OAuth transient tables — used by
		// sweep (range DELETE WHERE created_at < cutoff) and eviction (ORDER BY
		// created_at ASC LIMIT 1). Without these, both operations do full scans.
		`CREATE INDEX IF NOT EXISTS idx_oauth_pending_auth_created_at ON oauth_pending_auth(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_created_at ON oauth_auth_codes(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_client_regs_created_at ON oauth_client_registrations(created_at)`,
		// Client assertion jtis already used (RFC 7523 section 3, item 7) by
		// private_key_jwt CIMD clients (mctl-telegram#773), keyed by
		// SHA-256(client_id NUL jti): both are client-chosen and a jti may
		// carry bytes TEXT cannot hold. A row lives until
		// its assertion would be refused as expired anyway; an expired row is
		// reused in place and swept. Postgres only, like the tables above.
		`CREATE TABLE IF NOT EXISTS oauth_client_assertion_jtis (
			jti_hash    BYTEA PRIMARY KEY,
			expires_at  TIMESTAMPTZ NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_oauth_client_assertion_jtis_expires ON oauth_client_assertion_jtis(expires_at)`,
		// Worker token revocations (jti denylist) — see the sqliteSchema
		// comment on this table for the row-shape explanation.
		`CREATE TABLE IF NOT EXISTS worker_token_revocations (
			id BIGSERIAL PRIMARY KEY,
			jti TEXT,
			telegram_id BIGINT NOT NULL,
			revoked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			reason TEXT,
			revoked_by BIGINT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_worker_token_revocations_jti ON worker_token_revocations(jti) WHERE jti IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_worker_token_revocations_tg ON worker_token_revocations(telegram_id)`,
		// Local Bridge device registry (issue-481) -- see the sqliteSchema
		// comment on this table for the column-shape rationale.
		`CREATE TABLE IF NOT EXISTS local_bridge_devices (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			device_id TEXT NOT NULL,
			device_label TEXT,
			idempotency_key TEXT,
			registered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			last_seen_at TIMESTAMPTZ,
			revoked_at TIMESTAMPTZ,
			revoked_reason TEXT
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_local_bridge_devices_device_id ON local_bridge_devices(device_id)`,
		// Scoped to (user_id, idempotency_key), not idempotency_key alone:
		// the key is client-supplied, so a global unique index lets one
		// user's retry token collide with another's, silently dropping the
		// second registration.
		//
		// Also scoped to live rows. The original predicate covered revoked
		// rows too, which made revocation irreversible: the unique index
		// blocked inserting a replacement, so RegisterDevice's read-back
		// handed back the revoked device_id forever. Dropped and recreated
		// under a new name so existing deployments migrate on boot; the DROP
		// is a no-op on every run after the first.
		//
		// Dropping in place is safe here only because this service deploys
		// stop-before-start: platform-gitops pins mctl-telegram to
		// strategy: Recreate with a single replica, because MTProto auth
		// keys must never be opened by overlapping pods. No pre-#490
		// instance is ever running against the migrated schema. Under a
		// rolling deployment it would not be safe: an old pod's ON CONFLICT
		// names the wider predicate (idempotency_key IS NOT NULL), which
		// does not imply this index's narrower one, so Postgres would find
		// no arbiter index and fail every registration with "no unique or
		// exclusion constraint matching the ON CONFLICT specification".
		// The same asymmetry makes this migration forward-only: rolling the
		// image back to a pre-#490 build after it has run breaks device
		// registration until the old index is recreated by hand.
		`DROP INDEX IF EXISTS idx_local_bridge_devices_idempotency_key`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_local_bridge_devices_idem_live ON local_bridge_devices(user_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND revoked_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_local_bridge_devices_user ON local_bridge_devices(user_id) WHERE revoked_at IS NULL`,
		// Bot reachability (issue-438) -- see the sqliteSchema comment on
		// this table for the column-shape rationale.
		`CREATE TABLE IF NOT EXISTS client_bot_reachability (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			state TEXT NOT NULL DEFAULT 'unknown',
			reason_code TEXT NOT NULL DEFAULT '',
			observed_at TIMESTAMPTZ,
			source TEXT NOT NULL DEFAULT '',
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// Notification preferences (issue-438) -- see the sqliteSchema
		// comment on this table for the column-shape rationale.
		`CREATE TABLE IF NOT EXISTS client_notification_prefs (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			category TEXT NOT NULL,
			state TEXT NOT NULL,
			source TEXT NOT NULL,
			decided_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (user_id, category)
		)`,
		// Inbound Bot API updates (issue-619) -- see the sqliteSchema comment
		// on this table for why the row is the acknowledgement boundary and
		// why no update content is stored.
		`CREATE TABLE IF NOT EXISTS bot_updates (
			update_id BIGINT PRIMARY KEY,
			kind TEXT NOT NULL,
			chat_id BIGINT,
			received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			claimed_at TIMESTAMPTZ,
			processed_at TIMESTAMPTZ,
			outcome TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bot_updates_pending ON bot_updates(update_id) WHERE processed_at IS NULL`,
		// PA bot webhook deliveries (issue #1313) -- see the sqliteSchema
		// comment on this table.
		`CREATE TABLE IF NOT EXISTS pa_updates (
			update_id BIGINT PRIMARY KEY,
			received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// Broadcast campaigns (issue-439) -- see the sqliteSchema comment on
		// this table for why the row is also the approval record.
		`CREATE TABLE IF NOT EXISTS broadcast_campaigns (
			id TEXT PRIMARY KEY,
			state TEXT NOT NULL,
			category TEXT NOT NULL,
			selector_json TEXT NOT NULL,
			selector_hash TEXT NOT NULL,
			content TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			created_by BIGINT NOT NULL REFERENCES users(id),
			surface TEXT NOT NULL DEFAULT '',
			recipient_limit INTEGER NOT NULL,
			preview_counts TEXT NOT NULL DEFAULT '{}',
			expires_at TIMESTAMPTZ NOT NULL,
			approved_by BIGINT REFERENCES users(id),
			approved_at TIMESTAMPTZ,
			cancelled_by BIGINT REFERENCES users(id),
			cancelled_at TIMESTAMPTZ,
			completed_at TIMESTAMPTZ,
			end_reason TEXT NOT NULL DEFAULT '',
			source_digest_id TEXT,
			source_digest_version INTEGER,
			source_content_hash TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_broadcast_campaigns_state ON broadcast_campaigns(state, created_at)`,
		// Broadcast deliveries (issue-439) -- see the sqliteSchema comment
		// on this table for the status machine and why the primary key is
		// the idempotency key.
		`CREATE TABLE IF NOT EXISTS broadcast_deliveries (
			campaign_id TEXT NOT NULL REFERENCES broadcast_campaigns(id) ON DELETE CASCADE,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			telegram_id BIGINT NOT NULL,
			status TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMPTZ NOT NULL,
			claimed_at TIMESTAMPTZ,
			finished_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (campaign_id, user_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_broadcast_deliveries_due ON broadcast_deliveries(status, next_attempt_at)`,
		// Product-update digests and publications (issue-683) -- see the
		// sqliteSchema comments on these tables: a digest row is written once
		// and never updated, and the publications are the dedupe set.
		`CREATE TABLE IF NOT EXISTS product_update_digests (
			id TEXT NOT NULL,
			version INTEGER NOT NULL,
			category TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			source_refs TEXT NOT NULL,
			created_by BIGINT NOT NULL REFERENCES users(id),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (id, version)
		)`,
		`CREATE TABLE IF NOT EXISTS product_update_publications (
			digest_id TEXT NOT NULL,
			digest_version INTEGER NOT NULL,
			entry_id TEXT NOT NULL,
			PRIMARY KEY (digest_id, digest_version, entry_id),
			FOREIGN KEY (digest_id, digest_version) REFERENCES product_update_digests(id, version)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_product_update_publications_entry ON product_update_publications(entry_id)`,
		`CREATE TABLE IF NOT EXISTS product_update_entry_owners (
			entry_id TEXT NOT NULL PRIMARY KEY,
			digest_id TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS telegram_dc_mode (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			mode TEXT NOT NULL CHECK (mode IN ('production', 'test')),
			stamped_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// Connect first-call funnel (issue #960) -- see the sqliteSchema
		// comment on this table.
		`CREATE TABLE IF NOT EXISTS connect_first_call (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client_id TEXT NOT NULL,
			client TEXT NOT NULL,
			granted_at TIMESTAMPTZ NOT NULL,
			outcome TEXT,
			reason TEXT NOT NULL DEFAULT '',
			classified_at TIMESTAMPTZ
		)`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_open ON connect_first_call(user_id, client_id, granted_at) WHERE outcome IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_granted ON connect_first_call(granted_at) WHERE outcome IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_connect_first_call_classified ON connect_first_call(classified_at) WHERE outcome IS NOT NULL`,
		// Sign-up acquisition source (issue-1072): one immutable row per user,
		// written once when the users row is created. See acquisition.go.
		`CREATE TABLE IF NOT EXISTS user_acquisition (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			state TEXT NOT NULL CHECK (state IN ('attributed','direct','unknown')),
			referrer_host TEXT NOT NULL DEFAULT '',
			utm_source TEXT NOT NULL DEFAULT '',
			utm_medium TEXT NOT NULL DEFAULT '',
			utm_campaign TEXT NOT NULL DEFAULT '',
			utm_content TEXT NOT NULL DEFAULT '',
			utm_term TEXT NOT NULL DEFAULT '',
			landing_path TEXT NOT NULL DEFAULT '',
			mcp_client TEXT NOT NULL DEFAULT '',
			captured_at TIMESTAMPTZ NOT NULL,
			recorded_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS acquisition_capture_epoch (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			enabled_at TIMESTAMPTZ NOT NULL
		)`,
		// Connect audience counters: monthly counts of completed sign-ins by
		// country and, separately, by language. Deliberately no account,
		// client, or timestamp; see connect_audience.go.
		`CREATE TABLE IF NOT EXISTS connect_audience_monthly (
			month TEXT NOT NULL,
			dimension TEXT NOT NULL CHECK (dimension IN ('country','language')),
			value TEXT NOT NULL,
			count BIGINT NOT NULL,
			PRIMARY KEY (month, dimension, value)
		)`,
		// When counting began, so an earlier month reads as not collected
		// and never as zero.
		`CREATE TABLE IF NOT EXISTS connect_audience_epoch (
			id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
			enabled_at TIMESTAMPTZ NOT NULL
		)`,
		// Dialogs hidden from every connected client (mctl-telegram#1152) --
		// see the sqliteSchema comment on this table.
		`CREATE TABLE IF NOT EXISTS hidden_dialogs (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			peer TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			hidden_at TIMESTAMPTZ NOT NULL,
			PRIMARY KEY (user_id, peer)
		)`,
		// Dashboard templates (MCP Apps). See the sqliteSchema comment.
		`CREATE TABLE IF NOT EXISTS dashboard_templates (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			template_id TEXT NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (user_id, template_id)
		)`,
	}
}
