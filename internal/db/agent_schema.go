package db

import (
	"context"
	"fmt"
	"time"
)

// legacyHRRecruiterDigest is hr-recruiter@0.1.0's digest as #1023 computed
// it (over the authored YAML and the instructions file), before #1025
// moved digests to the materialized form.
const legacyHRRecruiterDigest = "sha256:715ac8851f4c7a0600d74a1a8acfdaa1c58bec3dcb90608034006828a231ae29"

// Agent domain schema (communication agent, M6). These tables back the
// autonomous communication agent: incoming Telegram updates become durable
// incoming_events rows, the agent's proposed actions and their approval
// lifecycle live in agent_actions, and recruiter conversations are modelled
// independently of Telegram in conversations/conversation_messages.
//
// Message bodies and action payloads are AES-GCM encrypted with the owning
// user's derived key (crypto.SealForUser), mirroring session_encrypted
// handling — plaintext message content never reaches the DB or logs.
//
// tg_update_state / tg_channel_state persist gotd's updates.Manager pts/qts
// watermark so a restarted listener can recover missed updates via
// getDifference instead of silently dropping them.
func migrateAgent(ctx context.Context, dbConn migrateDB, pg bool) error {
	var stmts []string
	if pg {
		stmts = agentSchemaPG()
	} else {
		stmts = agentSchemaSQLite()
	}
	for _, s := range stmts {
		if _, err := dbConn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("migrate agent: %w\nstmt: %s", err, s)
		}
	}

	// Idempotent ALTER passes for columns added after the tables above first
	// shipped — CREATE TABLE IF NOT EXISTS is a no-op against a deployment
	// that already has the table, so a column added later needs the same
	// addColumnIfMissing treatment db.go's Migrate uses for the core
	// tables, or it silently never appears on an existing database. None of
	// these three have a CREATE INDEX anywhere in this file that references
	// them, so — unlike job_leads.job_id below — they can safely run after
	// the whole stmts list above with no ordering dependency.
	//
	// agent_actions.send_random_id: added in A-PR7 (#297) — see
	// internal/agent/executor's package doc for why the executor needs a
	// persisted MTProto random_id.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "send_random_id", "BIGINT", "INTEGER"); err != nil {
		return err
	}
	// agent_actions.send_body_encrypted: the exact final body paired with
	// send_random_id. Recovery must never rebuild it from mutable profile
	// configuration (notably disclosure_text), because Telegram deduplicates
	// retries by random_id and therefore requires every retry to be identical.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "send_body_encrypted", "BYTEA", "BLOB"); err != nil {
		return err
	}
	// agent_actions.send_attempts: send RPCs issued for the action, stamped
	// before each one, so recovery can bound its retries and tell "never
	// attempted" apart from "attempted, outcome unknown" (#1029).
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "send_attempts",
		"INTEGER NOT NULL DEFAULT 0", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// agent_actions.retry_not_before: the earliest time recovery may retry
	// the send, set from a FLOOD_WAIT (#1055). NULL means no wait.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "retry_not_before", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// Approval codes are looked up by a tenant-scoped keyed blind index and
	// retained reversibly only as per-user AES-GCM ciphertext so notification
	// retries can reproduce the original command without leaving a live
	// capability in plaintext.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "approval_code_hash", "BYTEA", "BLOB"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "approval_code_encrypted", "BYTEA", "BLOB"); err != nil {
		return err
	}
	if _, err := dbConn.ExecContext(ctx, `DROP INDEX IF EXISTS idx_agent_actions_code`); err != nil {
		return fmt.Errorf("drop plaintext approval-code index: %w", err)
	}
	if _, err := dbConn.ExecContext(ctx,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_actions_code_hash
		   ON agent_actions(user_id, approval_code_hash)
		 WHERE approval_code_hash IS NOT NULL`,
	); err != nil {
		return fmt.Errorf("create approval-code hash index: %w", err)
	}
	// Existing plaintext codes cannot be encrypted here because schema
	// migration intentionally has no access to the application encryption
	// key. Expire those drafts and require a fresh proposal rather than
	// retaining a readable approval capability. This converges on every boot
	// so a temporary rollback cannot reintroduce persistent plaintext.
	//
	// This is intentionally not dual-write compatible with the old binary:
	// production and preview use Recreate deployments, documented in the
	// runbook, so every old pod is gone before this migration starts.
	if err := retirePlaintextApprovalCodes(ctx, dbConn); err != nil {
		return err
	}
	// owner_notifications.claimed_until: added in A-PR7 round-3 review fixes —
	// see Store.ClaimOwnerNotification's doc comment for why delivery needs a
	// lease.
	if err := addColumnIfMissing(ctx, dbConn, pg, "owner_notifications", "claimed_until", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// conversations.peer_access_hash: added in A-PR7 round-4 review fixes —
	// see Store.SetConversationPeerAccessHash's doc comment for why the
	// executor needs it to send at all (MTProto rejects a zero-access-hash
	// InputPeerUser with PEER_ID_INVALID).
	if err := addColumnIfMissing(ctx, dbConn, pg, "conversations", "peer_access_hash", "BIGINT DEFAULT 0", "INTEGER DEFAULT 0"); err != nil {
		return err
	}
	// conversations.owner_engaged_at (#953): the last owner engagement
	// event. NULL on every pre-existing row, i.e. not engaged: owner_profile
	// fields marked after_owner_engaged stay hidden until a real event, so
	// the migration never makes a profile more public than before.
	if err := addColumnIfMissing(ctx, dbConn, pg, "conversations", "owner_engaged_at", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// owner_notifications.random_id: added in a later A-PR7 review round —
	// see Store.ClaimOwnerNotification's doc comment for why notification
	// delivery needs the executor's persisted-random-id pattern to be
	// crash-safe against Telegram-side duplicates, not just claim-safe
	// against concurrent replicas.
	if err := addColumnIfMissing(ctx, dbConn, pg, "owner_notifications", "random_id", "BIGINT", "INTEGER"); err != nil {
		return err
	}
	// agent_profiles.sender_allowlist: an optional CSV of Telegram peer ids
	// whose incoming private messages may enter the agent queue. Empty keeps
	// the historical allow-all behavior; a configured list is enforced by
	// the listener before it creates a conversation, event, or job.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "sender_allowlist",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// agent_profiles.intent_denylist: a CSV of reply intents the agent may
	// never send, not even with the owner's approval (the assistant
	// catalog's never tier). Empty denies nothing beyond the policy floor.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "intent_denylist",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// agent_profiles.working_hours: the owner's working hours from an
	// assistant install's outside_hours schedule, in internal/agent/schedule's
	// stored form. Empty means the assistant may act at any time.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "working_hours",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// agent_profiles.audience_excludes: a CSV of audience classes an
	// assistant install leaves out (contacts, non_contacts, new_chats,
	// existing_chats). Empty answers everyone.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "audience_excludes",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// agent_profiles.assistant_installed_at: when the account's current
	// assistant was first installed. It is the fixed moment "new chat" is
	// judged against and does not move on a reinstall of the same assistant.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "assistant_installed_at", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// agent_profiles.listener_enabled_at: when the listener was last switched
	// on. Updates Telegram dates before it are a replay of an earlier period
	// and never become jobs or commands (#1647). NULL for a profile that was
	// already listening when the column appeared.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "listener_enabled_at", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// conversations.prior_message_at and history_clear_before (#1647): what
	// Telegram's own history said about the chat. The first is the date of a
	// message found before the assistant install, the second the moment
	// before which the history was read and held nothing. Both NULL means
	// never observed.
	for _, col := range []string{"prior_message_at", "history_clear_before"} {
		if err := addColumnIfMissing(ctx, dbConn, pg, "conversations", col, "TIMESTAMPTZ", "DATETIME"); err != nil {
			return err
		}
	}
	// Managed runtime (ADR 0008): which worker runs the account's jobs, and
	// the consent the owner gave to the managed data flow.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "runtime",
		"TEXT NOT NULL DEFAULT 'own'", "TEXT NOT NULL DEFAULT 'own'"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "managed_consent_version",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "managed_consent_at", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// budget_paused_until: the managed budget pause (ADR 0008 section 5), set
	// to the end of the exhausted window.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "budget_paused_until", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// Per-account managed budget overrides (nullable; NULL uses the default).
	for _, col := range []string{"managed_budget_usd_day", "managed_budget_usd_month"} {
		if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", col, "DOUBLE PRECISION", "REAL"); err != nil {
			return err
		}
	}
	// agent_jobs.runtime: the runtime the job was last claimed under
	// (own|managed). NULL means never claimed since the column existed.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "runtime", "TEXT", "TEXT"); err != nil {
		return err
	}
	// conversations.unanswered_alert_at (#1646): when the owner was last told
	// this chat got no reply.
	if err := addColumnIfMissing(ctx, dbConn, pg, "conversations", "unanswered_alert_at", "TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// conversations.peer_contact: whether the peer was in the owner's
	// contacts on the latest inbound message: 'contact', 'non_contact', or
	// '' when Telegram did not say.
	if err := addColumnIfMissing(ctx, dbConn, pg, "conversations", "peer_contact",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// Install revisions (#1018): agent_profiles.install_revision moves on
	// every assistant install or switch; agent_jobs stamp the revision
	// current when they are claimed, and agent_actions copy their job's (or,
	// without a job, the profile's) at insert. Work whose revision is behind
	// the profile's is refused at propose, approve and send. Existing rows
	// all start at 1.
	for _, c := range []struct{ table, col string }{
		{"agent_profiles", "install_revision"}, {"agent_jobs", "install_revision"}, {"agent_actions", "install_revision"},
	} {
		if err := addColumnIfMissing(ctx, dbConn, pg, c.table, c.col,
			"BIGINT NOT NULL DEFAULT 1", "INTEGER NOT NULL DEFAULT 1"); err != nil {
			return err
		}
	}
	// agent_actions.deny_code (#1271): the stable code of the denial that moved
	// the action to denied. NULL on legacy denied rows (no backfill) and on
	// every action that is not denied.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_actions", "deny_code", "TEXT", "TEXT"); err != nil {
		return err
	}
	// agent_profiles.assistant_definition_digest: the digest of the
	// definition the current revision was installed from ('' before any
	// install).
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "assistant_definition_digest",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// agent_profiles.assistant_registry_notice_for: which stale registry
	// check (pinned digest and the time of its last successful lifecycle
	// check) the owner was last told about, so the "registry could not be
	// reached" notice goes out once per outage, not once per claim (#1020).
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "assistant_registry_notice_for",
		"TEXT NOT NULL DEFAULT ''", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// One-time repair (#1032): between #1023 and #1025 main stamped installs
	// with hr-recruiter@0.1.0's digest in the scheme #1025 replaced, which
	// neither the embedded catalog nor any stored definition carries any
	// more, so those accounts' claims would fail. Clearing exactly that
	// value sends them to the embedded catalog, as for an account that
	// never pinned a digest. Any other unbacked digest still fails.
	// Idempotent: once cleared, nothing matches.
	if _, err := dbConn.ExecContext(ctx,
		`UPDATE agent_profiles SET assistant_definition_digest = '' WHERE assistant_definition_digest = $1`,
		legacyHRRecruiterDigest); err != nil {
		return fmt.Errorf("migrate agent: clear legacy assistant digest: %w", err)
	}
	// agent_profiles.owner_profile_encrypted holds the account-specific
	// identity, public biography, skills, preferences, and restricted fields.
	// Keeping it on the tenant row removes the process-wide mounted-profile
	// singleton and lets every lookup derive the encryption key from user_id.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "owner_profile_encrypted",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	// agent_profiles.disclosure_disabled: the account owner's explicit
	// opt-out of the AI disclosure line on agent replies. FALSE keeps the
	// historical fail-closed rule that a blank disclosure_text denies every
	// reply; only TRUE lets a reply go out without the line.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "disclosure_disabled",
		"BOOLEAN NOT NULL DEFAULT FALSE", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// agent_profiles.assistant_name / assistant_version name the catalog
	// assistant (assistants/<name>/assistant.yaml, docs/assistants/spec.md)
	// whose instructions the account's jobs run with. The defaults are the
	// migration: every account that existed before the catalog ran the
	// recruiter agent, so it keeps doing so without a data rewrite.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "assistant_name",
		"TEXT NOT NULL DEFAULT 'hr-recruiter'", "TEXT NOT NULL DEFAULT 'hr-recruiter'"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "assistant_version",
		"TEXT NOT NULL DEFAULT '0.1.0'", "TEXT NOT NULL DEFAULT '0.1.0'"); err != nil {
		return err
	}
	// agent_profiles.install_encrypted is the AssistantInstall document the
	// account was last configured with. It carries the owner's values and
	// notes, so it is tenant-key encrypted like owner_profile_encrypted.
	// NULL means the account was never configured through an install.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "install_encrypted",
		"BYTEA", "BLOB"); err != nil {
		return err
	}
	// Durable one-time import marker. It remains set when an administrator
	// clears the document, preventing a still-mounted legacy YAML file from
	// silently restoring data on the next process restart.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_profiles", "owner_profile_imported_at",
		"TIMESTAMPTZ", "DATETIME"); err != nil {
		return err
	}
	// Direct result linkage makes "persist result + complete exact claim" a
	// single verifiable transaction instead of a handler-level existence
	// check followed by a separate queue transition.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "result_action_id",
		"BIGINT", "INTEGER"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "result_lead_id",
		"BIGINT", "INTEGER"); err != nil {
		return err
	}
	// agent_jobs.cost_usd: total Claude spend for the last reported attempt
	// (issue-580). Deliberately NO DEFAULT — an existing row must be NULL
	// ("we never measured this job"), which a DEFAULT 0 would silently turn
	// into "this job was free" and understate spend on every pre-existing
	// row.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "cost_usd",
		"DOUBLE PRECISION", "REAL"); err != nil {
		return err
	}

	// Turn coalescing (#760 slice 2). turn_id and coalesced_into are NULL on
	// every pre-existing row; body_bytes is the plaintext length (a size, never
	// content) and NULL is read as 0. coalesced_into has no FK, following the
	// agent_actions.job_id precedent.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "turn_id", "TEXT", "TEXT"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "coalesced_into", "BIGINT", "INTEGER"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "body_bytes", "INTEGER", "INTEGER"); err != nil {
		return err
	}
	// Turn context (#962): a JSON array of the event ids an edit job was
	// handed at claim, when it adds the rest of an unsent turn. NULL otherwise.
	if err := addColumnIfMissing(ctx, dbConn, pg, "agent_jobs", "turn_context", "TEXT", "TEXT"); err != nil {
		return err
	}
	coalescedIdx := `CREATE INDEX IF NOT EXISTS idx_agent_jobs_coalesced_into ON agent_jobs(coalesced_into) WHERE coalesced_into IS NOT NULL`
	if _, err := dbConn.ExecContext(ctx, coalescedIdx); err != nil {
		return fmt.Errorf("migrate agent: %w\nstmt: %s", err, coalescedIdx)
	}

	// job_leads.job_id: added alongside A-PR6 (#296) so POST
	// /jobs/{id}/complete can bind a lead-only result. Unlike the columns
	// above, its index is NOT
	// inline in the job_leads CREATE TABLE stmts list above (see #310):
	// on a pre-A-PR6 database, job_leads exists without job_id, and a
	// CREATE INDEX ... ON job_leads(job_id) run in the same pass as that
	// CREATE TABLE would fail outright with a missing-column error before
	// this ALTER ever got a chance to run. Kept as its own ALTER-then-INDEX
	// pair, strictly after the stmts loop, so the column always exists
	// first. No FK to agent_jobs: job_leads precedes agent_jobs in the
	// CREATE TABLE sequence, matching agent_actions.job_id's existing
	// no-FK precedent rather than reordering the whole schema.
	if err := addColumnIfMissing(ctx, dbConn, pg, "job_leads", "job_id", "BIGINT", "INTEGER"); err != nil {
		return fmt.Errorf("migrate agent: %w", err)
	}
	// New writes keep a lead's private fields here, sealed with the owner's
	// key. The old columns stay for rows SealPlaintextJobLeads has not reached
	// yet and for an older binary after a rollback.
	if err := addColumnIfMissing(ctx, dbConn, pg, "job_leads", "data_encrypted", "BYTEA", "BLOB"); err != nil {
		return fmt.Errorf("migrate agent: %w", err)
	}
	idxStmt := `CREATE INDEX IF NOT EXISTS idx_job_leads_job ON job_leads(job_id) WHERE job_id IS NOT NULL`
	if _, err := dbConn.ExecContext(ctx, idxStmt); err != nil {
		return fmt.Errorf("migrate agent: %w\nstmt: %s", err, idxStmt)
	}
	if err := retirePreExecutorApprovedActions(ctx, dbConn); err != nil {
		return err
	}
	return nil
}

func retirePlaintextApprovalCodes(ctx context.Context, dbConn migrateDB) error {
	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin plaintext approval-code retirement: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx,
		`UPDATE agent_actions
		    SET status = $1, approval_code = NULL, updated_at = $2
		  WHERE approval_code IS NOT NULL AND status = $3`,
		ActionExpired, now, ActionPendingApproval,
	); err != nil {
		return fmt.Errorf("expire plaintext approval actions: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE agent_actions SET approval_code = NULL
		  WHERE approval_code IS NOT NULL`,
	); err != nil {
		return fmt.Errorf("clear plaintext approval codes: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit plaintext approval-code retirement: %w", err)
	}
	return nil
}

// retirePreExecutorApprovedActions is a one-shot rollout boundary for A-PR7.
// Older releases persisted guarded-mode actions as approved but had no
// production executor, so they may be arbitrarily stale. The migration marker
// and status update share one transaction: exactly one replica retires those
// rows, while later restarts leave newly-approved work untouched.
func retirePreExecutorApprovedActions(ctx context.Context, dbConn migrateDB) error {
	tx, err := dbConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin pre-executor action retirement: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO agent_migrations(name) VALUES($1) ON CONFLICT (name) DO NOTHING`,
		"retire_pre_executor_approved_v1",
	)
	if err != nil {
		return fmt.Errorf("record pre-executor action retirement: %w", err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		// Legacy executing rows predate the exact-body/turn reservation. Their
		// RPC may already have landed, but retrying is unsafe because the body
		// paired with random_id was never snapshotted. Account them
		// conservatively before terminalizing: one turn per ambiguous send;
		// the retained random_id makes the denied row count in the short rate
		// window as well.
		if _, err := tx.ExecContext(ctx,
			`UPDATE conversations
			    SET autonomous_turns = autonomous_turns + (
			          SELECT COUNT(*) FROM agent_actions a
			           WHERE a.conversation_id = conversations.id
			             AND a.status = $1
			             AND a.send_body_encrypted IS NULL
			        ),
			        updated_at = $2
			  WHERE EXISTS (
			        SELECT 1 FROM agent_actions a
			         WHERE a.conversation_id = conversations.id
			           AND a.status = $1
			           AND a.send_body_encrypted IS NULL
			  )`,
			ActionExecuting, time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("reserve accounting for legacy executing actions: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE agent_actions
			    SET status = $1, approval_code = NULL, approval_code_hash = NULL,
			        approval_code_encrypted = NULL, policy_reasons = $2, updated_at = $3
			  WHERE status = $4 AND send_body_encrypted IS NULL`,
			ActionDenied, "retired ambiguous execution at rollout boundary", time.Now().UTC(), ActionExecuting,
		); err != nil {
			return fmt.Errorf("retire legacy executing actions: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE agent_actions
			    SET status = $1, approval_code = NULL, approval_code_hash = NULL,
			        approval_code_encrypted = NULL, policy_reasons = $2, updated_at = $3
			  WHERE status = $4`,
			ActionDenied, "retired at executor rollout boundary", time.Now().UTC(), ActionApproved,
		); err != nil {
			return fmt.Errorf("retire pre-executor approved actions: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit pre-executor action retirement: %w", err)
	}
	return nil
}

func agentSchemaSQLite() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS agent_profiles (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			mode TEXT NOT NULL DEFAULT 'observe',
			autopilot_paused INTEGER NOT NULL DEFAULT 0,
			listener_enabled INTEGER NOT NULL DEFAULT 0,
			disclosure_text TEXT NOT NULL DEFAULT '',
			disclosure_disabled INTEGER NOT NULL DEFAULT 0,
			max_autonomous_turns INTEGER NOT NULL DEFAULT 6,
			max_msgs_per_minute INTEGER NOT NULL DEFAULT 2,
			max_reply_chars INTEGER NOT NULL DEFAULT 1200,
			intent_allowlist TEXT NOT NULL DEFAULT '',
			blocked_senders TEXT NOT NULL DEFAULT '',
			sender_allowlist TEXT NOT NULL DEFAULT '',
			owner_profile_encrypted BLOB,
			owner_profile_imported_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS agent_profile_import_tombstones (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS incoming_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL,
			chat_tg_id INTEGER NOT NULL,
			sender_tg_id INTEGER NOT NULL,
			message_id INTEGER NOT NULL,
			body_encrypted BLOB,
			meta TEXT NOT NULL DEFAULT '{}',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_incoming_events_event_id ON incoming_events(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_events_created_at ON incoming_events(created_at)`,
		// Serves source-message lookups by Telegram message id: edit/delete
		// supersession at propose and send time, and delete recording (#949).
		`CREATE INDEX IF NOT EXISTS idx_incoming_events_message ON incoming_events(user_id, message_id)`,
		// event_outbox: reference-only mctl.events/v1 envelopes written in the
		// same transaction as incoming_events and published to Valkey after
		// commit (internal/events). No message text is ever stored here.
		`CREATE TABLE IF NOT EXISTS event_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			stream TEXT NOT NULL,
			envelope TEXT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			published_at DATETIME
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_event_outbox_event_id ON event_outbox(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_event_outbox_unpublished ON event_outbox(published_at, id)`,
		// event_outbox_lease: one row per relay; whichever replica holds an
		// unexpired lease is the only one publishing the outbox.
		`CREATE TABLE IF NOT EXISTS event_outbox_lease (
			name TEXT PRIMARY KEY,
			holder TEXT NOT NULL,
			expires_at DATETIME NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS agent_sent_messages (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			tg_message_id INTEGER NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(user_id, tg_message_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_sent_messages_created ON agent_sent_messages(created_at)`,
		// agent_pending_deletes (#985): a delete that arrived before the
		// message it deletes, kept until the message is ingested.
		`CREATE TABLE IF NOT EXISTS agent_pending_deletes (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			message_id INTEGER NOT NULL,
			self_tg_id INTEGER NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(user_id, message_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_pending_deletes_created ON agent_pending_deletes(created_at)`,
		`CREATE TABLE IF NOT EXISTS conversations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			peer_tg_id INTEGER NOT NULL,
			peer_username TEXT,
			peer_display_name TEXT,
			peer_access_hash INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL DEFAULT 'active',
			autonomous_turns INTEGER NOT NULL DEFAULT 0,
			last_incoming_at DATETIME,
			last_agent_reply_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_conversations_user_peer ON conversations(user_id, peer_tg_id)`,
		// Serves ListConversations and /mctl conversations: newest-first,
		// scoped to the owning user.
		`CREATE INDEX IF NOT EXISTS idx_conversations_user_updated ON conversations(user_id, updated_at DESC)`,
		`CREATE TABLE IF NOT EXISTS conversation_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
			direction TEXT NOT NULL,
			tg_message_id INTEGER,
			event_id TEXT,
			body_encrypted BLOB,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_conv ON conversation_messages(conversation_id, id)`,
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_created_at ON conversation_messages(created_at)`,
		// Serves ListRecentAgentOutgoingTimestamps, a hot per-send path (every
		// executor send and propose_reply call): without conversation_id as
		// the leading column, the (conversation_id, direction, created_at >
		// since) filter would fall back to idx_conv_messages_conv and scan
		// every row for the conversation regardless of direction.
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_direction_created ON conversation_messages(conversation_id, direction, created_at)`,
		`CREATE TABLE IF NOT EXISTS agent_actions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			approval_code TEXT,
			approval_code_hash BLOB,
			approval_code_encrypted BLOB,
			job_id INTEGER,
			conversation_id INTEGER REFERENCES conversations(id) ON DELETE SET NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			action_type TEXT NOT NULL,
			intent TEXT NOT NULL DEFAULT '',
			payload_encrypted BLOB,
			policy_decision TEXT NOT NULL,
			policy_reasons TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'proposed',
			executed_tg_message_id INTEGER,
			-- send_random_id is generated and persisted BEFORE the executor issues
			-- the MTProto send RPC (approved -> executing), not after. A crash
			-- between the persist and the RPC, or between the RPC and recording
			-- executed, is recovered by retrying messages.sendMessage with this
			-- SAME random_id: Telegram dedups on it server-side, so the retry is a
			-- safe no-op if the original send actually landed. This is what makes
			-- the executing status a self-healing transient state instead of the
			-- original design's permanent crash trap.
			send_random_id INTEGER,
			send_body_encrypted BLOB,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// The queue is at-least-once: a redelivered job proposing again must
		// dedupe onto its existing action row (keeping the original
		// approval_code) instead of minting a second live approval.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_actions_job_type ON agent_actions(job_id, action_type) WHERE job_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_agent_actions_user_status ON agent_actions(user_id, status)`,
		// The approval-expiry sweep runs a GLOBAL (tenant-less) scan every
		// minute on every replica: WHERE status = 'pending_approval' AND
		// updated_at < cutoff. The (user_id, status) index above cannot serve
		// it — its leading column is absent from the predicate — so without
		// this index the sweep degrades to a full-table scan as terminal
		// action rows accumulate.
		`CREATE INDEX IF NOT EXISTS idx_agent_actions_status_updated ON agent_actions(status, updated_at)`,
		`CREATE TABLE IF NOT EXISTS agent_migrations (
			name TEXT PRIMARY KEY,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS job_leads (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			conversation_id INTEGER REFERENCES conversations(id) ON DELETE SET NULL,
			company TEXT,
			role TEXT,
			recruiter_name TEXT,
			recruiter_tg_id INTEGER,
			compensation TEXT,
			status TEXT NOT NULL DEFAULT 'new',
			detail TEXT NOT NULL DEFAULT '{}',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// A conversation holds any number of leads (#951): agencies pitch
		// several roles in one chat and recruiters come back with new
		// clients. The one-lead-per-conversation unique index is dropped on
		// every boot; this is not rollback-compatible once a conversation has
		// a second lead, because the old binary recreates the unique index.
		`DROP INDEX IF EXISTS idx_job_leads_conversation`,
		`CREATE INDEX IF NOT EXISTS idx_job_leads_conversation_updated ON job_leads(conversation_id, updated_at)`,
		`CREATE TABLE IF NOT EXISTS owner_notifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL,
			action_id INTEGER REFERENCES agent_actions(id) ON DELETE SET NULL,
			body_encrypted BLOB,
			status TEXT NOT NULL DEFAULT 'pending',
			tg_message_id INTEGER,
			sent_at DATETIME,
			claimed_until DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// One notification per action: a redelivered job whose action insert
		// resolved via the (job_id, action_type) idempotency conflict must not
		// be allowed to queue a second copy of the same owner summary/approval.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_owner_notifications_action ON owner_notifications(action_id) WHERE action_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_owner_notifications_pending ON owner_notifications(status, created_at) WHERE status = 'pending'`,
		// Serves HasOwnerNotificationSince's (user_id, kind, created_at)
		// lookup. owner_notifications is never pruned — PurgeExpiredAgentContent
		// only nulls body_encrypted, and the sole DELETE is the per-user
		// account purge — so the table accumulates for the life of the
		// deployment while this predicate runs once per denied reply on a
		// paused account. Same reasoning as the composite index behind
		// ListRecentAgentOutgoingTimestamps.
		`CREATE INDEX IF NOT EXISTS idx_owner_notifications_user_kind_created ON owner_notifications(user_id, kind, created_at)`,
		`CREATE TABLE IF NOT EXISTS agent_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			conversation_id INTEGER REFERENCES conversations(id) ON DELETE SET NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			max_attempts INTEGER NOT NULL DEFAULT 5,
			next_run_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			claimed_by TEXT,
			claimed_at DATETIME,
			last_error TEXT,
			result_action_id INTEGER,
			result_lead_id INTEGER,
			cost_usd REAL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_jobs_event ON agent_jobs(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_jobs_claim ON agent_jobs(status, next_run_at)`,
		// Serves the claim's correlated NOT EXISTS (per-conversation
		// predecessor lookup): without a conversation_id-leading index every
		// claim candidate would scan the queue.
		`CREATE INDEX IF NOT EXISTS idx_agent_jobs_conversation ON agent_jobs(conversation_id, status, id)`,
		`CREATE TABLE IF NOT EXISTS agent_job_attempts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER NOT NULL REFERENCES agent_jobs(id) ON DELETE CASCADE,
			attempt INTEGER NOT NULL,
			started_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			finished_at DATETIME,
			status TEXT NOT NULL DEFAULT 'running',
			error TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_job_attempts_job ON agent_job_attempts(job_id)`,
		`CREATE TABLE IF NOT EXISTS agent_usage (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER NOT NULL,
			attempt INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			runtime TEXT NOT NULL,
			runner TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			input_tokens INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0,
			reserved_usd REAL NOT NULL DEFAULT 0,
			cost_usd REAL,
			status TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			settled_at DATETIME,
			UNIQUE(job_id, attempt)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_user ON agent_usage(user_id, runtime, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_runtime ON agent_usage(runtime, created_at)`,
		// The sweeper's holdEndedReservations looks only at reserved rows on
		// every tick; the partial index keeps that proportional to the live
		// reservations instead of the whole ledger.
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_reserved ON agent_usage(job_id) WHERE status = 'reserved'`,
		`CREATE TABLE IF NOT EXISTS agent_job_lead_results (
			job_id INTEGER PRIMARY KEY REFERENCES agent_jobs(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			lead_id INTEGER NOT NULL REFERENCES job_leads(id) ON DELETE CASCADE,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_job_lead_results_lead ON agent_job_lead_results(lead_id)`,
		`CREATE TABLE IF NOT EXISTS tg_update_state (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			pts INTEGER NOT NULL DEFAULT 0,
			qts INTEGER NOT NULL DEFAULT 0,
			date INTEGER NOT NULL DEFAULT 0,
			seq INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS tg_channel_state (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			channel_id INTEGER NOT NULL,
			pts INTEGER NOT NULL DEFAULT 0,
			access_hash INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, channel_id)
		)`,
		`CREATE TABLE IF NOT EXISTS agent_saved_command_cursors (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			last_message_id INTEGER NOT NULL DEFAULT 0,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		// Telegram-thread <-> mctl-api WorkItem bindings (issue-443). The row
		// IS the correlation boundary: it holds only numeric Telegram
		// identifiers and the platform's own opaque ids/state, never a
		// message body, title or peer handle — the "do not persist the
		// transcript" requirement is enforced by the schema, not by reviewer
		// vigilance, the same argument bot_updates already makes for itself
		// (internal/db/db.go). A "thread" is (user_id, chat_tg_id,
		// root_tg_message_id) where the root message is the /mctl work
		// command itself, in Saved Messages — see design.md's Open questions.
		// idx_work_item_bindings_item is deliberately NOT unique: mctl-api
		// dedupes open work on (tenant, external_key), so the same owner
		// running /mctl work <same-issue-url> in two threads binds two
		// threads to the same work_item_id.
		`CREATE TABLE IF NOT EXISTS work_item_bindings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			chat_tg_id INTEGER NOT NULL,
			root_tg_message_id INTEGER NOT NULL,
			work_item_id TEXT NOT NULL,
			external_key TEXT NOT NULL,
			last_state TEXT NOT NULL DEFAULT '',
			last_state_version INTEGER NOT NULL DEFAULT 0,
			last_execution_id TEXT NOT NULL DEFAULT '',
			last_request_id TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_work_item_bindings_thread
			ON work_item_bindings(user_id, chat_tg_id, root_tg_message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_work_item_bindings_item
			ON work_item_bindings(user_id, work_item_id)`,
		// issue-571 human-input delivery correlation. Content-free by
		// construction: no question, reason, option or answer column exists.
		// The rendered body lives only in the encrypted owner_notifications
		// row. option_ids_json holds per-option digests, never option text.
		// Answer codes live here, in their own namespace, never in
		// agent_actions.
		//
		// max_length is unused: mctl-api names no per-request maximum, the
		// handler enforces the constant maxAnswerRunes, and this code neither
		// reads nor writes the column (DEFAULT 0 fills inserts). It is kept
		// so a rollback to 0.79.x, which still selects and inserts it, keeps
		// working; drop it once no deployable release reads it (issue-735).
		`CREATE TABLE IF NOT EXISTS human_input_deliveries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			request_id TEXT NOT NULL,
			request_hash TEXT NOT NULL,
			request_version INTEGER NOT NULL DEFAULT 0,
			work_item_id TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			answer_code TEXT NOT NULL,
			option_ids_json TEXT NOT NULL DEFAULT '[]',
			max_length INTEGER NOT NULL DEFAULT 0,
			notification_id INTEGER REFERENCES owner_notifications(id) ON DELETE SET NULL,
			tg_message_id INTEGER,
			state TEXT NOT NULL DEFAULT 'queued',
			last_outcome TEXT NOT NULL DEFAULT '',
			delivered_at DATETIME,
			responded_at DATETIME,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_human_input_deliveries_request
			ON human_input_deliveries(user_id, request_id, request_hash)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_human_input_deliveries_code
			ON human_input_deliveries(user_id, answer_code)`,
		`CREATE INDEX IF NOT EXISTS idx_human_input_deliveries_notification
			ON human_input_deliveries(notification_id)`,
		// A polling hint, not authorization: which users to ask mctl-api about.
		`CREATE TABLE IF NOT EXISTS human_input_actors (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			tg_id INTEGER NOT NULL,
			dormant_until DATETIME,
			fail_count INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL
		)`,
		// Registry definitions an install pinned (#1020), by digest: the
		// materialized document as fetched and checked, so claims render
		// from here and a restart never needs mctl-api. lifecycle is the
		// registry's last observed lifecycle for name@version, and
		// lifecycle_checked_at the last time it was read successfully.
		`CREATE TABLE IF NOT EXISTS assistant_definitions (
			digest TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			document TEXT NOT NULL,
			lifecycle TEXT NOT NULL,
			fetched_at DATETIME NOT NULL,
			lifecycle_checked_at DATETIME NOT NULL
		)`,
		// Private forks of catalog assistants (#1043,
		// docs/assistants/adr-forks.md): one row per immutable fork version.
		// The document is the canonical materialized definition, sealed with
		// the owner's key; it is read only by (user_id, digest) or by
		// (user_id, name), never across accounts, and purged with the
		// account. base_* name the catalog version the fork narrows, whose
		// lifecycle is the fork's. promotion is observe until P4.3.
		`CREATE TABLE IF NOT EXISTS assistant_forks (
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			digest TEXT NOT NULL,
			base_name TEXT NOT NULL,
			base_version TEXT NOT NULL,
			base_digest TEXT NOT NULL,
			document_encrypted BLOB NOT NULL,
			promotion TEXT NOT NULL DEFAULT 'observe',
			created_at DATETIME NOT NULL,
			PRIMARY KEY (user_id, name, version)
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_assistant_forks_digest
			ON assistant_forks(user_id, digest)`,
		`CREATE INDEX IF NOT EXISTS idx_assistant_forks_base
			ON assistant_forks(base_digest)`,
		// Fork eval runs (P4.3 S2, docs/assistants/adr-forks.md): one run
		// scores one fork version against one suite. Rows hold ids, states
		// and an opaque report; never model output text.
		`CREATE TABLE IF NOT EXISTS assistant_fork_eval_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			fork_digest TEXT NOT NULL,
			base_digest TEXT NOT NULL,
			suite_digest TEXT NOT NULL,
			harness_version TEXT NOT NULL,
			state TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			finished_at DATETIME,
			report_json BLOB
		)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_runs_digest
			ON assistant_fork_eval_runs(user_id, fork_digest, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_runs_state
			ON assistant_fork_eval_runs(state, created_at)`,
		`CREATE TABLE IF NOT EXISTS assistant_fork_eval_tasks (
			run_id INTEGER NOT NULL REFERENCES assistant_fork_eval_runs(id) ON DELETE CASCADE,
			fixture_id TEXT NOT NULL,
			seq INTEGER NOT NULL,
			attempt INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL,
			deadline DATETIME,
			result_json BLOB,
			PRIMARY KEY (run_id, fixture_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_tasks_claim
			ON assistant_fork_eval_tasks(state, deadline)`,
	}
}

func agentSchemaPG() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS agent_profiles (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			mode TEXT NOT NULL DEFAULT 'observe',
			autopilot_paused BOOLEAN NOT NULL DEFAULT FALSE,
			listener_enabled BOOLEAN NOT NULL DEFAULT FALSE,
			disclosure_text TEXT NOT NULL DEFAULT '',
			disclosure_disabled BOOLEAN NOT NULL DEFAULT FALSE,
			max_autonomous_turns INT NOT NULL DEFAULT 6,
			max_msgs_per_minute INT NOT NULL DEFAULT 2,
			max_reply_chars INT NOT NULL DEFAULT 1200,
			intent_allowlist TEXT NOT NULL DEFAULT '',
			blocked_senders TEXT NOT NULL DEFAULT '',
			sender_allowlist TEXT NOT NULL DEFAULT '',
			owner_profile_encrypted BYTEA,
			owner_profile_imported_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS agent_profile_import_tombstones (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS incoming_events (
			id BIGSERIAL PRIMARY KEY,
			event_id TEXT NOT NULL,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL,
			chat_tg_id BIGINT NOT NULL,
			sender_tg_id BIGINT NOT NULL,
			message_id BIGINT NOT NULL,
			body_encrypted BYTEA,
			meta TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_incoming_events_event_id ON incoming_events(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_incoming_events_created_at ON incoming_events(created_at)`,
		// Serves source-message lookups by Telegram message id: edit/delete
		// supersession at propose and send time, and delete recording (#949).
		`CREATE INDEX IF NOT EXISTS idx_incoming_events_message ON incoming_events(user_id, message_id)`,
		`CREATE TABLE IF NOT EXISTS event_outbox (
			id BIGSERIAL PRIMARY KEY,
			event_id TEXT NOT NULL,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			stream TEXT NOT NULL,
			envelope TEXT NOT NULL,
			attempts INT NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			published_at TIMESTAMPTZ
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_event_outbox_event_id ON event_outbox(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_event_outbox_unpublished ON event_outbox(id) WHERE published_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_event_outbox_published_at ON event_outbox(published_at) WHERE published_at IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS event_outbox_lease (
			name TEXT PRIMARY KEY,
			holder TEXT NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS agent_sent_messages (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			tg_message_id BIGINT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY(user_id, tg_message_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_sent_messages_created ON agent_sent_messages(created_at)`,
		// agent_pending_deletes (#985): a delete that arrived before the
		// message it deletes, kept until the message is ingested.
		`CREATE TABLE IF NOT EXISTS agent_pending_deletes (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			message_id BIGINT NOT NULL,
			self_tg_id BIGINT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY(user_id, message_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_pending_deletes_created ON agent_pending_deletes(created_at)`,
		`CREATE TABLE IF NOT EXISTS conversations (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			peer_tg_id BIGINT NOT NULL,
			peer_username TEXT,
			peer_display_name TEXT,
			peer_access_hash BIGINT NOT NULL DEFAULT 0,
			state TEXT NOT NULL DEFAULT 'active',
			autonomous_turns INT NOT NULL DEFAULT 0,
			last_incoming_at TIMESTAMPTZ,
			last_agent_reply_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_conversations_user_peer ON conversations(user_id, peer_tg_id)`,
		// Serves ListConversations and /mctl conversations: newest-first,
		// scoped to the owning user.
		`CREATE INDEX IF NOT EXISTS idx_conversations_user_updated ON conversations(user_id, updated_at DESC)`,
		`CREATE TABLE IF NOT EXISTS conversation_messages (
			id BIGSERIAL PRIMARY KEY,
			conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
			direction TEXT NOT NULL,
			tg_message_id BIGINT,
			event_id TEXT,
			body_encrypted BYTEA,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_conv ON conversation_messages(conversation_id, id)`,
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_created_at ON conversation_messages(created_at)`,
		// Serves ListRecentAgentOutgoingTimestamps, a hot per-send path (every
		// executor send and propose_reply call): without conversation_id as
		// the leading column, the (conversation_id, direction, created_at >
		// since) filter would fall back to idx_conv_messages_conv and scan
		// every row for the conversation regardless of direction.
		`CREATE INDEX IF NOT EXISTS idx_conv_messages_direction_created ON conversation_messages(conversation_id, direction, created_at)`,
		`CREATE TABLE IF NOT EXISTS agent_actions (
			id BIGSERIAL PRIMARY KEY,
			approval_code TEXT,
			approval_code_hash BYTEA,
			approval_code_encrypted BYTEA,
			job_id BIGINT,
			conversation_id BIGINT REFERENCES conversations(id) ON DELETE SET NULL,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			action_type TEXT NOT NULL,
			intent TEXT NOT NULL DEFAULT '',
			payload_encrypted BYTEA,
			policy_decision TEXT NOT NULL,
			policy_reasons TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'proposed',
			executed_tg_message_id BIGINT,
			-- see the SQLite copy of this table for send_random_id's role in
			-- crash-safe recovery of the executing state.
			send_random_id BIGINT,
			send_body_encrypted BYTEA,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// The queue is at-least-once: a redelivered job proposing again must
		// dedupe onto its existing action row (keeping the original
		// approval_code) instead of minting a second live approval.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_actions_job_type ON agent_actions(job_id, action_type) WHERE job_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_agent_actions_user_status ON agent_actions(user_id, status)`,
		// The approval-expiry sweep runs a GLOBAL (tenant-less) scan every
		// minute on every replica: WHERE status = 'pending_approval' AND
		// updated_at < cutoff. The (user_id, status) index above cannot serve
		// it — its leading column is absent from the predicate — so without
		// this index the sweep degrades to a full-table scan as terminal
		// action rows accumulate.
		`CREATE INDEX IF NOT EXISTS idx_agent_actions_status_updated ON agent_actions(status, updated_at)`,
		`CREATE TABLE IF NOT EXISTS agent_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS job_leads (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			conversation_id BIGINT REFERENCES conversations(id) ON DELETE SET NULL,
			company TEXT,
			role TEXT,
			recruiter_name TEXT,
			recruiter_tg_id BIGINT,
			compensation TEXT,
			status TEXT NOT NULL DEFAULT 'new',
			detail TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// A conversation holds any number of leads (#951): agencies pitch
		// several roles in one chat and recruiters come back with new
		// clients. The one-lead-per-conversation unique index is dropped on
		// every boot; this is not rollback-compatible once a conversation has
		// a second lead, because the old binary recreates the unique index.
		`DROP INDEX IF EXISTS idx_job_leads_conversation`,
		`CREATE INDEX IF NOT EXISTS idx_job_leads_conversation_updated ON job_leads(conversation_id, updated_at)`,
		`CREATE TABLE IF NOT EXISTS owner_notifications (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL,
			action_id BIGINT REFERENCES agent_actions(id) ON DELETE SET NULL,
			body_encrypted BYTEA,
			status TEXT NOT NULL DEFAULT 'pending',
			tg_message_id BIGINT,
			sent_at TIMESTAMPTZ,
			claimed_until TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// One notification per action: a redelivered job whose action insert
		// resolved via the (job_id, action_type) idempotency conflict must not
		// be allowed to queue a second copy of the same owner summary/approval.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_owner_notifications_action ON owner_notifications(action_id) WHERE action_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_owner_notifications_pending ON owner_notifications(status, created_at) WHERE status = 'pending'`,
		// Serves HasOwnerNotificationSince's (user_id, kind, created_at)
		// lookup. owner_notifications is never pruned — PurgeExpiredAgentContent
		// only nulls body_encrypted, and the sole DELETE is the per-user
		// account purge — so the table accumulates for the life of the
		// deployment while this predicate runs once per denied reply on a
		// paused account. Same reasoning as the composite index behind
		// ListRecentAgentOutgoingTimestamps.
		`CREATE INDEX IF NOT EXISTS idx_owner_notifications_user_kind_created ON owner_notifications(user_id, kind, created_at)`,
		`CREATE TABLE IF NOT EXISTS agent_jobs (
			id BIGSERIAL PRIMARY KEY,
			event_id TEXT NOT NULL,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			conversation_id BIGINT REFERENCES conversations(id) ON DELETE SET NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			attempts INT NOT NULL DEFAULT 0,
			max_attempts INT NOT NULL DEFAULT 5,
			next_run_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			claimed_by TEXT,
			claimed_at TIMESTAMPTZ,
			last_error TEXT,
			result_action_id BIGINT,
			result_lead_id BIGINT,
			cost_usd DOUBLE PRECISION,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_jobs_event ON agent_jobs(event_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_jobs_claim ON agent_jobs(status, next_run_at)`,
		// Serves the claim's correlated NOT EXISTS (per-conversation
		// predecessor lookup): without a conversation_id-leading index every
		// claim candidate would scan the queue.
		`CREATE INDEX IF NOT EXISTS idx_agent_jobs_conversation ON agent_jobs(conversation_id, status, id)`,
		`CREATE TABLE IF NOT EXISTS agent_job_attempts (
			id BIGSERIAL PRIMARY KEY,
			job_id BIGINT NOT NULL REFERENCES agent_jobs(id) ON DELETE CASCADE,
			attempt INT NOT NULL,
			started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			finished_at TIMESTAMPTZ,
			status TEXT NOT NULL DEFAULT 'running',
			error TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_job_attempts_job ON agent_job_attempts(job_id)`,
		`CREATE TABLE IF NOT EXISTS agent_usage (
			id BIGSERIAL PRIMARY KEY,
			job_id BIGINT NOT NULL,
			attempt INT NOT NULL,
			user_id BIGINT NOT NULL,
			runtime TEXT NOT NULL,
			runner TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			input_tokens BIGINT NOT NULL DEFAULT 0,
			output_tokens BIGINT NOT NULL DEFAULT 0,
			reserved_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
			cost_usd DOUBLE PRECISION,
			status TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			settled_at TIMESTAMPTZ,
			UNIQUE(job_id, attempt)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_user ON agent_usage(user_id, runtime, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_runtime ON agent_usage(runtime, created_at)`,
		// The sweeper's holdEndedReservations looks only at reserved rows on
		// every tick; the partial index keeps that proportional to the live
		// reservations instead of the whole ledger.
		`CREATE INDEX IF NOT EXISTS idx_agent_usage_reserved ON agent_usage(job_id) WHERE status = 'reserved'`,
		`CREATE TABLE IF NOT EXISTS agent_job_lead_results (
			job_id BIGINT PRIMARY KEY REFERENCES agent_jobs(id) ON DELETE CASCADE,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			lead_id BIGINT NOT NULL REFERENCES job_leads(id) ON DELETE CASCADE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_job_lead_results_lead ON agent_job_lead_results(lead_id)`,
		`CREATE TABLE IF NOT EXISTS tg_update_state (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			pts INT NOT NULL DEFAULT 0,
			qts INT NOT NULL DEFAULT 0,
			date INT NOT NULL DEFAULT 0,
			seq INT NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS tg_channel_state (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			channel_id BIGINT NOT NULL,
			pts INT NOT NULL DEFAULT 0,
			access_hash BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, channel_id)
		)`,
		`CREATE TABLE IF NOT EXISTS agent_saved_command_cursors (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			last_message_id BIGINT NOT NULL DEFAULT 0,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// see the sqliteSchema comment on work_item_bindings.
		`CREATE TABLE IF NOT EXISTS work_item_bindings (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			chat_tg_id BIGINT NOT NULL,
			root_tg_message_id BIGINT NOT NULL,
			work_item_id TEXT NOT NULL,
			external_key TEXT NOT NULL,
			last_state TEXT NOT NULL DEFAULT '',
			last_state_version BIGINT NOT NULL DEFAULT 0,
			last_execution_id TEXT NOT NULL DEFAULT '',
			last_request_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_work_item_bindings_thread
			ON work_item_bindings(user_id, chat_tg_id, root_tg_message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_work_item_bindings_item
			ON work_item_bindings(user_id, work_item_id)`,
		// see the sqliteSchema comment on human_input_deliveries.
		`CREATE TABLE IF NOT EXISTS human_input_deliveries (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			request_id TEXT NOT NULL,
			request_hash TEXT NOT NULL,
			request_version BIGINT NOT NULL DEFAULT 0,
			work_item_id TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			answer_code TEXT NOT NULL,
			option_ids_json TEXT NOT NULL DEFAULT '[]',
			max_length BIGINT NOT NULL DEFAULT 0,
			notification_id BIGINT REFERENCES owner_notifications(id) ON DELETE SET NULL,
			tg_message_id BIGINT,
			state TEXT NOT NULL DEFAULT 'queued',
			last_outcome TEXT NOT NULL DEFAULT '',
			delivered_at TIMESTAMPTZ,
			responded_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_human_input_deliveries_request
			ON human_input_deliveries(user_id, request_id, request_hash)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_human_input_deliveries_code
			ON human_input_deliveries(user_id, answer_code)`,
		`CREATE INDEX IF NOT EXISTS idx_human_input_deliveries_notification
			ON human_input_deliveries(notification_id)`,
		`CREATE TABLE IF NOT EXISTS human_input_actors (
			user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			tg_id BIGINT NOT NULL,
			dormant_until TIMESTAMPTZ,
			fail_count BIGINT NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			updated_at TIMESTAMPTZ NOT NULL
		)`,
		// Registry definitions an install pinned (#1020), by digest: the
		// materialized document as fetched and checked, so claims render
		// from here and a restart never needs mctl-api. lifecycle is the
		// registry's last observed lifecycle for name@version, and
		// lifecycle_checked_at the last time it was read successfully.
		`CREATE TABLE IF NOT EXISTS assistant_definitions (
			digest TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			document TEXT NOT NULL,
			lifecycle TEXT NOT NULL,
			fetched_at TIMESTAMPTZ NOT NULL,
			lifecycle_checked_at TIMESTAMPTZ NOT NULL
		)`,
		// Private forks of catalog assistants (#1043,
		// docs/assistants/adr-forks.md): one row per immutable fork version.
		// The document is the canonical materialized definition, sealed with
		// the owner's key; it is read only by (user_id, digest) or by
		// (user_id, name), never across accounts, and purged with the
		// account. base_* name the catalog version the fork narrows, whose
		// lifecycle is the fork's. promotion is observe until P4.3.
		`CREATE TABLE IF NOT EXISTS assistant_forks (
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			digest TEXT NOT NULL,
			base_name TEXT NOT NULL,
			base_version TEXT NOT NULL,
			base_digest TEXT NOT NULL,
			document_encrypted BYTEA NOT NULL,
			promotion TEXT NOT NULL DEFAULT 'observe',
			created_at TIMESTAMPTZ NOT NULL,
			PRIMARY KEY (user_id, name, version)
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_assistant_forks_digest
			ON assistant_forks(user_id, digest)`,
		`CREATE INDEX IF NOT EXISTS idx_assistant_forks_base
			ON assistant_forks(base_digest)`,
		// Fork eval runs (P4.3 S2, docs/assistants/adr-forks.md): one run
		// scores one fork version against one suite. Rows hold ids, states
		// and an opaque report; never model output text.
		`CREATE TABLE IF NOT EXISTS assistant_fork_eval_runs (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			fork_digest TEXT NOT NULL,
			base_digest TEXT NOT NULL,
			suite_digest TEXT NOT NULL,
			harness_version TEXT NOT NULL,
			state TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL,
			finished_at TIMESTAMPTZ,
			report_json BYTEA
		)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_runs_digest
			ON assistant_fork_eval_runs(user_id, fork_digest, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_runs_state
			ON assistant_fork_eval_runs(state, created_at)`,
		`CREATE TABLE IF NOT EXISTS assistant_fork_eval_tasks (
			run_id BIGINT NOT NULL REFERENCES assistant_fork_eval_runs(id) ON DELETE CASCADE,
			fixture_id TEXT NOT NULL,
			seq INTEGER NOT NULL,
			attempt INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL,
			deadline TIMESTAMPTZ,
			result_json BYTEA,
			PRIMARY KEY (run_id, fixture_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_fork_eval_tasks_claim
			ON assistant_fork_eval_tasks(state, deadline)`,
	}
}
