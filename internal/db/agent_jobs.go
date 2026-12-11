package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrAgentJobNotFound is returned when a job id does not match, or a status
// transition loses its compare-and-set race.
var ErrAgentJobNotFound = errors.New("agent job not found")

// ErrAgentJobResultRequired is returned when status=completed is requested
// without an exact durable action/lead id to bind to the job.
var ErrAgentJobResultRequired = errors.New("agent job durable result required")

// ErrAgentJobResultInvalid is returned when a supplied result id does not
// belong to the same user and job.
var ErrAgentJobResultInvalid = errors.New("agent job durable result invalid")

// Agent job statuses. A job is the unit of at-least-once delivery from an
// incoming event to the external Claude agent:
//
//	pending → processing → completed | failed | ignored
//	processing → pending           (retry with backoff, or stale requeue)
//	processing/pending → dead_letter (attempts exhausted)
//
// The claim (pending→processing) increments attempts; retries re-arm
// next_run_at with exponential backoff computed from the attempt count.
const (
	JobPending    = "pending"
	JobProcessing = "processing"
	JobCompleted  = "completed"
	JobFailed     = "failed"
	JobDeadLetter = "dead_letter"
	JobIgnored    = "ignored"
	// JobCoalesced marks a member of a coalesced turn; the head job
	// (coalesced_into) carries the turn through the lifecycle. Terminal.
	JobCoalesced = "coalesced"
	// JobRouted marks a never-claimed job forwarded to the operator by the
	// unclaimed sweep. Terminal.
	JobRouted = "routed"
)

// AgentJob is one queued unit of agent work, keyed 1:1 to an incoming event.
type AgentJob struct {
	// InstallRevision is the account's install revision when the job was
	// last claimed (#1018); its actions inherit it.
	InstallRevision int64
	// Runtime is the runtime the job was last claimed under (own|managed);
	// empty for a job never claimed since the column existed.
	Runtime        string
	ID             int64
	EventID        string
	UserID         int64
	ConversationID int64 // 0 ⇒ not associated yet
	Status         string
	Attempts       int
	MaxAttempts    int
	NextRunAt      time.Time
	ClaimedBy      string
	ClaimedAt      time.Time // zero value ⇒ never claimed
	LastError      string
	ResultActionID int64
	ResultLeadID   int64
	// CostUSD is the last-reported Claude spend for this job (see
	// RecordAgentJobCost). sql.NullFloat64, not float64: an unreported job
	// must read as SQL NULL, never a false 0 that would understate spend —
	// the same nullable-added-column shape peer_access_hash's own regression
	// (agent_schema_test.go) documents getting wrong once already.
	CostUSD   sql.NullFloat64
	CreatedAt time.Time
	UpdatedAt time.Time
	// TurnID is set when the job was claimed through turn coalescing.
	TurnID string
	// CoalescedInto is the head job id of a coalesced member, else 0.
	CoalescedInto int64
	// SourceEventIDs lists the event ids of the turn, head first, in arrival
	// order. Filled by ClaimAgentJobs and GetAgentJob; for a job with no
	// members it is just the job's own event. An edit job that carries turn
	// context (#962) lists those events too, in the arrival order of the
	// original messages, so its own event need not come first.
	SourceEventIDs []string
}

// AgentJobBackoff returns the retry delay before attempt n+1 given n failed
// attempts so far: min(30s * 2^(n-1), 30m). Exposed as a pure function so the
// schedule is unit-testable without a database.
func AgentJobBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	d := 30 * time.Second
	for i := 1; i < attempts; i++ {
		d *= 2
		if d >= 30*time.Minute {
			return 30 * time.Minute
		}
	}
	return d
}

// isPostgres reports (and caches) whether the underlying connection is
// Postgres, using the same pg_catalog probe as Migrate. The claim query is
// the one place the two dialects genuinely diverge (FOR UPDATE SKIP LOCKED).
//
// The result is cached only once the probe returns a DEFINITIVE answer:
// nil error (the pg_catalog table exists ⇒ Postgres) or SQLite's
// "no such table" (⇒ not Postgres). Any other error — a cancelled/timed-out
// context, a dropped connection — is NOT cached, so a probe that fails for a
// reason unrelated to the dialect re-probes next call instead of permanently
// poisoning every future claim onto the wrong path. An unresolved probe
// returns false, which is safe (ClaimAgentJobs guards the outer UPDATE on
// status) but slower; the next call re-probes.
func (s *Store) isPostgres(ctx context.Context) bool {
	pg, _ := s.resolveDialect(ctx)
	return pg
}

// resolveDialect probes (or reads the cached answer for) the dialect in a
// single pgMu critical section and reports whether the answer is conclusive.
func (s *Store) resolveDialect(ctx context.Context) (pg, resolved bool) {
	s.pgMu.Lock()
	defer s.pgMu.Unlock()
	if s.pgResolved {
		return s.pgFlag, true
	}
	var err error
	if s.probeFail != nil {
		err = s.probeFail()
	} else {
		err = s.DB.QueryRowContext(ctx,
			"SELECT 1 FROM pg_catalog.pg_database WHERE datname = current_database()",
		).Scan(new(int))
	}
	switch {
	case err == nil:
		s.pgFlag, s.pgResolved = true, true
	case strings.Contains(err.Error(), "no such table"):
		// SQLite rejecting the pg_catalog reference — a definitive "not
		// Postgres". Every other failure (cancelled context, dropped
		// connection, server restart) says nothing about the dialect, so it
		// must not be cached: a Postgres store that hit a startup hiccup would
		// otherwise be stuck on the non-SKIP-LOCKED claim path forever.
		s.pgFlag, s.pgResolved = false, true
	}
	return s.pgFlag, s.pgResolved
}

// postgresDialect is isPostgres for callers that decide on the answer
// whether to take a lock. There an inconclusive probe must not read as "not
// Postgres": that would silently drop the lock on a live Postgres, so it is
// an error instead.
func (s *Store) postgresDialect(ctx context.Context) (bool, error) {
	pg, resolved := s.resolveDialect(ctx)
	if !resolved {
		return false, errors.New("database dialect probe was inconclusive")
	}
	return pg, nil
}

// EnqueueAgentJob inserts a pending job for an event. Idempotent on event_id:
// returns enqueued=false (no error) when a job for that event already exists,
// mirroring InsertIncomingEvent so redelivered updates cannot double-enqueue.
func (s *Store) EnqueueAgentJob(ctx context.Context, eventID string, userID, conversationID int64) (jobID int64, enqueued bool, err error) {
	if eventID == "" {
		return 0, false, errors.New("event id required")
	}
	if userID <= 0 {
		return 0, false, errors.New("user id required")
	}
	// A non-zero conversation must belong to the enqueuing user, matching the
	// guards on InsertAgentAction / InsertConversationMessage. Without it a job
	// could be claimed as one user but tied to another user's conversation.
	if conversationID != 0 {
		if _, err := s.GetConversation(ctx, userID, conversationID); err != nil {
			return 0, false, err
		}
	}
	var convID any
	if conversationID != 0 {
		convID = conversationID
	}
	// Source the insert from incoming_events: a job whose event row does not
	// exist for this user is a poison pill — the worker loads the payload via
	// GetIncomingEvent(user_id, event_id), fails every attempt, and
	// dead-letters. Requiring the pair here turns that runtime failure loop
	// into an immediate ErrEventNotFound for the caller.
	err = s.DB.QueryRowContext(ctx,
		`INSERT INTO agent_jobs(event_id, user_id, conversation_id)
		 SELECT $1, $2, $3 FROM incoming_events
		  WHERE event_id = $1 AND user_id = $2
		 ON CONFLICT (event_id) DO NOTHING
		 RETURNING id`,
		eventID, userID, convID,
	).Scan(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		// Either the job already exists (idempotent success) or the event row
		// is missing (caller bug). Distinguish so the bad call surfaces.
		var one int
		probeErr := s.DB.QueryRowContext(ctx,
			`SELECT 1 FROM incoming_events WHERE event_id = $1 AND user_id = $2`,
			eventID, userID,
		).Scan(&one)
		if errors.Is(probeErr, sql.ErrNoRows) {
			return 0, false, ErrIncomingEventNotFound
		}
		if probeErr != nil {
			return 0, false, fmt.Errorf("enqueue agent job: %w", probeErr)
		}
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("enqueue agent job: %w", err)
	}
	return jobID, true, nil
}

// InsertEventAndEnqueueJob persists an incoming event and its job in ONE
// transaction, returning enqueued=false when the event was already ingested.
//
// This is the listener's ingestion primitive and exists because the two writes
// must not be separable: InsertIncomingEvent's dedup contract says a duplicate
// event must not be re-enqueued, so a crash after the event commit but before a
// separate enqueue would strand that event with no job — every gotd redelivery
// would then dedup and the message would never reach the agent. Committing both
// together makes ingestion all-or-nothing, so a redelivery either finds the
// complete pair or recreates it.
func (s *Store) InsertEventAndEnqueueJob(ctx context.Context, ev IncomingEvent, conversationID int64) (jobID int64, enqueued bool, err error) {
	if ev.EventID == "" {
		return 0, false, errors.New("event id required")
	}
	if ev.UserID <= 0 {
		return 0, false, errors.New("user id required")
	}
	if ev.Kind == "" {
		return 0, false, errors.New("event kind required")
	}
	if conversationID != 0 {
		if _, err := s.GetConversation(ctx, ev.UserID, conversationID); err != nil {
			return 0, false, err
		}
	}
	var body []byte
	if ev.Body != "" {
		body, err = s.Crypt.SealForUser([]byte(ev.Body), ev.UserID)
		if err != nil {
			return 0, false, fmt.Errorf("seal event body: %w", err)
		}
	}
	meta := ev.Meta
	if meta == "" {
		meta = "{}"
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("begin ingest tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var eventRowID int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO incoming_events
		   (event_id, user_id, kind, chat_tg_id, sender_tg_id, message_id, body_encrypted, meta)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		 ON CONFLICT (event_id) DO NOTHING
		 RETURNING id`,
		ev.EventID, ev.UserID, ev.Kind, ev.ChatTGID, ev.SenderTGID, ev.MessageID, body, meta,
	).Scan(&eventRowID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil // already ingested (with its job) — nothing to do
	}
	if err != nil {
		return 0, false, fmt.Errorf("insert incoming event: %w", err)
	}

	var convID any
	if conversationID != 0 {
		convID = conversationID
	}
	err = tx.QueryRowContext(ctx,
		`INSERT INTO agent_jobs(event_id, user_id, conversation_id, body_bytes)
		 VALUES($1,$2,$3,$4)
		 ON CONFLICT (event_id) DO NOTHING
		 RETURNING id`,
		ev.EventID, ev.UserID, convID, len(ev.Body),
	).Scan(&jobID)
	if errors.Is(err, sql.ErrNoRows) {
		// An orphan job already exists for this event id (only reachable if a
		// prior partial write is being repaired); the event row is now present,
		// so treat the pair as complete.
		if err := tx.Commit(); err != nil {
			return 0, false, fmt.Errorf("commit ingest tx: %w", err)
		}
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("enqueue agent job: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("commit ingest tx: %w", err)
	}
	return jobID, true, nil
}

// claimRuntimePredicate separates own and managed jobs in SQL: a job is
// claimable only by the runtime its account's profile names (an account with
// no profile row is own). Both claim queries append a placeholder.
const claimRuntimePredicate = "COALESCE((SELECT ap.runtime FROM agent_profiles ap WHERE ap.user_id = j.user_id), 'own') = "

// ClaimAgentJobs atomically claims up to limit due pending jobs for this
// replica, scoped to userID: flips them to processing, increments attempts,
// stamps claimed_by/claimed_at, and opens an agent_job_attempts row per
// claim.
//
// The user_id filter is load-bearing, not an optimization: the agent API's
// POST /jobs/claim is called with a specific caller's aud=agent token, and
// without this filter a worker authenticated for one account could claim —
// and thereby leak the event_id/conversation_id of, and starve — another
// account's jobs. userID must be > 0; callers outside a per-user request
// context (none currently exist) would need a separate cross-account
// entrypoint, not a userID<=0 escape hatch here.
//
// On Postgres the inner SELECT uses FOR UPDATE SKIP LOCKED so concurrent
// replicas never claim the same row. SQLite runs with a single connection
// (Open sets SetMaxOpenConns(1)), so the plain form is race-free there.
func (s *Store) ClaimAgentJobs(ctx context.Context, replicaID string, userID int64, runtime string, limit int) ([]AgentJob, error) {
	return s.claimAgentJobs(ctx, replicaID, userID, runtime, limit, 0)
}

// ClaimManagedAgentJobs is ClaimAgentJobs for the managed-runtime pool, with
// the per-account in-flight cap enforced inside the claim transaction: at
// most maxInflight jobs of userID are processing once it commits, however
// many pool claims run at the same time. The candidate list the pool reads
// first is only a hint; this is the authority.
func (s *Store) ClaimManagedAgentJobs(ctx context.Context, replicaID string, userID int64, limit, maxInflight int) ([]AgentJob, error) {
	if maxInflight < 1 {
		return nil, fmt.Errorf("claim managed agent jobs: max in-flight must be >= 1, got %d", maxInflight)
	}
	return s.claimAgentJobs(ctx, replicaID, userID, RuntimeManaged, limit, maxInflight)
}

// managedClaimLockNamespace prefixes the per-account advisory lock key that
// serializes managed claims of one account on Postgres.
const managedClaimLockNamespace = "mctl-telegram:managed-claim:"

// reserveInflight serializes this transaction against every other capped
// claim of userID and returns how many jobs it may still claim (0 when the
// account is at the cap). On Postgres a transaction-scoped advisory lock per
// account makes the count and the claim that follows atomic: a second claim
// blocks until the first commits and then, under READ COMMITTED, counts the
// first one's processing rows. SQLite runs on a single connection, so the
// transaction itself serializes. pg comes from managedClaimDialect, resolved
// before the transaction opens.
func (s *Store) reserveInflight(ctx context.Context, tx *sql.Tx, pg bool, userID int64, limit, maxInflight int) (int, error) {
	if pg {
		if _, err := tx.ExecContext(ctx,
			`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
			managedClaimLockNamespace+strconv.FormatInt(userID, 10)); err != nil {
			return 0, fmt.Errorf("lock managed claim: %w", err)
		}
	}
	var inflight int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM agent_jobs WHERE user_id = $1 AND status = $2`,
		userID, JobProcessing).Scan(&inflight); err != nil {
		return 0, fmt.Errorf("count managed in-flight jobs: %w", err)
	}
	room := maxInflight - inflight
	if room <= 0 {
		return 0, nil
	}
	return min(limit, room), nil
}

// managedClaimDialect resolves the dialect for a capped claim before its
// transaction opens (the probe needs a connection of its own, and SQLite has
// one). An inconclusive probe is an error, not a guess: a cap that might not
// be enforced is not applied.
func (s *Store) managedClaimDialect(ctx context.Context, maxInflight int) (bool, error) {
	if maxInflight <= 0 {
		return false, nil
	}
	pg, err := s.postgresDialect(ctx)
	if err != nil {
		return false, fmt.Errorf("managed claim: %w", err)
	}
	return pg, nil
}

func (s *Store) claimAgentJobs(ctx context.Context, replicaID string, userID int64, runtime string, limit, maxInflight int) ([]AgentJob, error) {
	if userID <= 0 {
		return nil, errors.New("user id required")
	}
	if runtime != RuntimeOwn && runtime != RuntimeManaged {
		return nil, fmt.Errorf("claim agent jobs: invalid runtime %q", runtime)
	}
	if limit <= 0 {
		limit = 1
	}
	if s.turnCfg != nil {
		return s.claimCoalesced(ctx, replicaID, userID, runtime, limit, maxInflight)
	}
	now := time.Now().UTC()
	budgeted := s.budgeted(runtime, maxInflight)
	lock := ""
	if s.isPostgres(ctx) {
		lock = " FOR UPDATE SKIP LOCKED"
	}
	capPG, err := s.managedClaimDialect(ctx, maxInflight)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Lock order: the global budget lock, then the account lock, then the
	// claim's row locks. See lockManagedBudget.
	if budgeted {
		if err := s.lockManagedBudget(ctx, tx, capPG, userID); err != nil {
			return nil, err
		}
	}
	if maxInflight > 0 {
		if limit, err = s.reserveInflight(ctx, tx, capPG, userID, limit, maxInflight); err != nil || limit == 0 {
			return nil, err
		}
	}
	if budgeted {
		room, ev, err := s.reserveBudget(ctx, tx, userID, limit)
		if err != nil {
			return nil, err
		}
		if room == 0 {
			// A durable exhaustion wrote the pause and its notification.
			if err := tx.Commit(); err != nil {
				return nil, fmt.Errorf("commit budget tx: %w", err)
			}
			s.countBudgetEvent(ev)
			return nil, nil
		}
		limit = room
	}

	// The outer UPDATE re-checks status = pending. With SKIP LOCKED this is
	// redundant; without it (SQLite, or a Postgres claim while the dialect
	// probe is unresolved) it is what makes a concurrent double-select safe:
	// the loser blocks on the row lock, re-evaluates the predicate against the
	// winner's committed row, sees processing, and skips it.
	//
	// The NOT EXISTS clause serializes each conversation: a job is claimable
	// only when no earlier job (by id — arrival order) of the same
	// conversation is still pending or in flight. Without it, two replicas
	// could claim messages 1 and 2 of one dialog concurrently (SKIP LOCKED
	// happily skips past a locked older row) and answer message 2 first —
	// e.g. replying after an owner takeover that message 1 would have
	// recorded. Head-of-line blocking per conversation is intentional:
	// message order beats throughput inside a dialog. Jobs without a
	// conversation are unconstrained (the NULL comparison never matches).
	//
	// The due rows are picked in a CTE, not an IN (subquery ... LIMIT), for
	// the reason ClaimBroadcastDeliveries gives: Postgres may plan the IN as
	// a nested-loop semi join that re-runs the LIMIT ... SKIP LOCKED subquery
	// per outer row. On a table without statistics that was observed
	// claiming all 8 due jobs for limit 1, which also defeated the managed
	// in-flight cap. A CTE with FOR UPDATE is never inlined, so it runs once.
	rows, err := tx.QueryContext(ctx,
		`WITH due AS (
		        SELECT j.id FROM agent_jobs j
		         WHERE j.status = $4 AND j.next_run_at <= $3 AND j.user_id = $6
		           AND `+claimRuntimePredicate+`$7
		           AND NOT EXISTS (
		               SELECT 1 FROM agent_jobs p
		                WHERE p.conversation_id = j.conversation_id
		                  AND (p.status = $1 OR (p.status = $4 AND p.id < j.id))
		           )
		         ORDER BY j.next_run_at, j.id
		         LIMIT $5`+lock+`
		)
		UPDATE agent_jobs
		    SET status = $1, attempts = attempts + 1,
		        claimed_by = $2, claimed_at = $3, updated_at = $3,
		        install_revision = COALESCE((SELECT install_revision FROM agent_profiles WHERE user_id = agent_jobs.user_id), 1),
		        runtime = $7
		  WHERE status = $4 AND id IN (SELECT id FROM due)
		 RETURNING id, event_id, user_id, conversation_id, status, attempts,
		           max_attempts, next_run_at, claimed_by, claimed_at, last_error,
		           result_action_id, result_lead_id, cost_usd, created_at, updated_at,
		           turn_id, coalesced_into, install_revision, runtime`,
		JobProcessing, replicaID, now, JobPending, limit, userID, runtime,
	)
	if err != nil {
		return nil, fmt.Errorf("claim agent jobs: %w", err)
	}
	jobs, err := scanAgentJobs(rows)
	if err != nil {
		return nil, err
	}
	// UPDATE ... RETURNING makes no ordering promise, so re-establish the
	// subquery's oldest-first order before handing the batch to the worker —
	// messages in one conversation must be processed in arrival order.
	sort.Slice(jobs, func(i, k int) bool {
		if !jobs[i].NextRunAt.Equal(jobs[k].NextRunAt) {
			return jobs[i].NextRunAt.Before(jobs[k].NextRunAt)
		}
		return jobs[i].ID < jobs[k].ID
	})
	for i, j := range jobs {
		jobs[i].SourceEventIDs = []string{j.EventID}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO agent_job_attempts(job_id, attempt, started_at) VALUES($1,$2,$3)`,
			j.ID, j.Attempts, now,
		); err != nil {
			return nil, fmt.Errorf("insert job attempt: %w", err)
		}
		if err := storeTurnContext(ctx, tx, &jobs[i]); err != nil {
			return nil, err
		}
		if budgeted {
			if err := s.insertReservation(ctx, tx, jobs[i]); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim tx: %w", err)
	}
	return jobs, nil
}

func scanAgentJobs(rows *sql.Rows) ([]AgentJob, error) {
	defer func() { _ = rows.Close() }()
	var out []AgentJob
	for rows.Next() {
		var (
			j                            AgentJob
			convID                       sql.NullInt64
			claimedBy                    sql.NullString
			claimedAt                    sql.NullTime
			lastErr                      sql.NullString
			resultActionID, resultLeadID sql.NullInt64
			costUSD                      sql.NullFloat64
			turnID                       sql.NullString
			coalescedInto                sql.NullInt64
			runtime                      sql.NullString
		)
		if err := rows.Scan(&j.ID, &j.EventID, &j.UserID, &convID, &j.Status, &j.Attempts,
			&j.MaxAttempts, &j.NextRunAt, &claimedBy, &claimedAt, &lastErr,
			&resultActionID, &resultLeadID, &costUSD, &j.CreatedAt, &j.UpdatedAt,
			&turnID, &coalescedInto, &j.InstallRevision, &runtime); err != nil {
			return nil, fmt.Errorf("scan agent job: %w", err)
		}
		j.ConversationID = convID.Int64
		j.ClaimedBy = claimedBy.String
		j.LastError = lastErr.String
		j.ResultActionID = resultActionID.Int64
		j.ResultLeadID = resultLeadID.Int64
		j.CostUSD = costUSD
		j.TurnID = turnID.String
		j.CoalescedInto = coalescedInto.Int64
		j.Runtime = runtime.String
		if claimedAt.Valid {
			j.ClaimedAt = claimedAt.Time
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// GetAgentJob returns a job by id, scoped to the owning user.
func (s *Store) GetAgentJob(ctx context.Context, userID, id int64) (*AgentJob, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, event_id, user_id, conversation_id, status, attempts,
		        max_attempts, next_run_at, claimed_by, claimed_at, last_error,
		        result_action_id, result_lead_id, cost_usd, created_at, updated_at,
		        turn_id, coalesced_into, install_revision, runtime
		   FROM agent_jobs WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return nil, fmt.Errorf("get agent job: %w", err)
	}
	jobs, err := scanAgentJobs(rows)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, ErrAgentJobNotFound
	}
	if err := s.fillSourceEvents(ctx, s.DB, jobs[:1]); err != nil {
		return nil, err
	}
	stored, err := loadTurnContext(ctx, s.DB, userID, id)
	if err != nil {
		return nil, err
	}
	if stored != nil {
		jobs[0].SourceEventIDs = stored
	}
	return &jobs[0], nil
}

// fillSourceEvents sets SourceEventIDs on each job: its own event first, then
// the events of the members coalesced into it, in arrival (id) order.
func (s *Store) fillSourceEvents(ctx context.Context, q rowsQueryer, jobs []AgentJob) error {
	for i := range jobs {
		jobs[i].SourceEventIDs = []string{jobs[i].EventID}
		if jobs[i].CoalescedInto != 0 {
			continue
		}
		rows, err := q.QueryContext(ctx,
			`SELECT event_id FROM agent_jobs WHERE coalesced_into = $1 AND user_id = $2 ORDER BY id`,
			jobs[i].ID, jobs[i].UserID)
		if err != nil {
			return fmt.Errorf("load turn members: %w", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan turn member: %w", err)
			}
			jobs[i].SourceEventIDs = append(jobs[i].SourceEventIDs, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		_ = rows.Close()
	}
	return nil
}

// rowsQueryer is the read half shared by *sql.DB and *sql.Tx.
type rowsQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// completeRuntimeFence refuses the terminal transition of an attempt claimed
// under a runtime the account no longer runs (ADR 0008 runtime switch): the
// job stays processing, RequeueStaleAgentJobs returns it to pending after the
// visibility timeout, and the new runtime's claim picks it up. A job claimed
// before agent_jobs.runtime existed (NULL) is not fenced.
const completeRuntimeFence = `(runtime IS NULL OR runtime = COALESCE((SELECT ap.runtime FROM agent_profiles ap WHERE ap.user_id = agent_jobs.user_id), 'own'))`

// routeCompletedJobTx forwards a finishing job's event to the operator stream
// when it failed, or when it ends with its reply still denied: a redraftable
// denial is not forwarded when it is recorded (#1646). The first reason wins
// per event, so a denial forwarded earlier is not repeated.
func (s *Store) routeCompletedJobTx(ctx context.Context, tx *sql.Tx, jobID int64, status string) (bool, error) {
	if !s.operatorRouting || s.outbox == nil {
		return false, nil
	}
	if status == JobFailed {
		return s.routeJobEventTx(ctx, tx, jobID, RouteWorkerFailure)
	}
	var denied bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM agent_actions
		   WHERE job_id = $1 AND action_type = $2 AND status = $3 AND policy_decision = $4)`,
		jobID, ActionTypeReply, ActionDenied, PolicyDeny,
	).Scan(&denied); err != nil {
		return false, fmt.Errorf("load denied reply for routing: %w", err)
	}
	if !denied {
		return false, nil
	}
	return s.routeJobEventTx(ctx, tx, jobID, RoutePolicyDeny)
}

// CompleteAgentJob closes a processing job with a terminal status
// (completed, failed, or ignored) and finishes its open attempt row.
//
// attempt is the claim identity: the Attempts value the caller received from
// ClaimAgentJobs. The compare-and-set matches on it as well as the status, so
// a worker whose claim has since been requeued by the stale-claim sweeper (and
// re-claimed by another worker, incrementing attempts) cannot overwrite the
// newer claim's outcome. Returns ErrAgentJobNotFound when the job is not
// processing under that exact claim.
func (s *Store) CompleteAgentJob(ctx context.Context, jobID int64, attempt int, status, note string) error {
	if status != JobCompleted && status != JobFailed && status != JobIgnored {
		return fmt.Errorf("invalid terminal job status %q", status)
	}
	now := time.Now().UTC()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin complete tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE agent_jobs SET status = $1, last_error = $2, updated_at = $3
		  WHERE id = $4 AND status = $5 AND attempts = $6 AND `+completeRuntimeFence,
		status, nullable(note), now, jobID, JobProcessing, attempt,
	)
	if err != nil {
		return fmt.Errorf("complete agent job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAgentJobNotFound
	}
	if err := finishOpenAttempt(ctx, tx, jobID, status, note, now); err != nil {
		return err
	}
	if err := s.queueUnansweredAlertTx(ctx, tx, jobID, status, now); err != nil {
		return err
	}
	routed, err := s.routeCompletedJobTx(ctx, tx, jobID, status)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit complete tx: %w", err)
	}
	s.notifyOutbox(routed)
	return nil
}

// CompleteAgentJobWithResult atomically verifies exact durable result ids and
// closes one user-scoped claim. The result checks and terminal transition run
// in the same transaction and are fenced by attempt, eliminating the
// handler-level "EXISTS then complete" TOCTOU window.
func (s *Store) CompleteAgentJobWithResult(
	ctx context.Context,
	userID, jobID int64,
	attempt int,
	status, note string,
	resultActionID, resultLeadID int64,
) error {
	if userID <= 0 {
		return errors.New("user id required")
	}
	if status != JobCompleted && status != JobFailed && status != JobIgnored {
		return fmt.Errorf("invalid terminal job status %q", status)
	}
	if resultActionID < 0 || resultLeadID < 0 {
		return ErrAgentJobResultInvalid
	}
	if status == JobCompleted && resultActionID <= 0 && resultLeadID <= 0 {
		return ErrAgentJobResultRequired
	}
	if status != JobCompleted && (resultActionID != 0 || resultLeadID != 0) {
		return ErrAgentJobResultInvalid
	}

	now := time.Now().UTC()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin complete-with-result tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if resultActionID > 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(
			    SELECT 1 FROM agent_actions
			     WHERE id = $1 AND job_id = $2 AND user_id = $3
			)`,
			resultActionID, jobID, userID,
		).Scan(&exists); err != nil {
			return fmt.Errorf("verify job result action: %w", err)
		}
		if !exists {
			return ErrAgentJobResultInvalid
		}
	}
	if resultLeadID > 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS(
			    SELECT 1
			      FROM agent_job_lead_results r
			      JOIN job_leads l ON l.id = r.lead_id
			     WHERE r.lead_id = $1 AND r.job_id = $2
			       AND r.user_id = $3 AND l.user_id = $3
			)`,
			resultLeadID, jobID, userID,
		).Scan(&exists); err != nil {
			return fmt.Errorf("verify job result lead: %w", err)
		}
		if !exists {
			return ErrAgentJobResultInvalid
		}
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE agent_jobs
		    SET status = $1, last_error = $2,
		        result_action_id = $3, result_lead_id = $4, updated_at = $5
		  WHERE id = $6 AND user_id = $7 AND status = $8 AND attempts = $9 AND `+completeRuntimeFence,
		status, nullable(note), nullableInt(resultActionID), nullableInt(resultLeadID),
		now, jobID, userID, JobProcessing, attempt,
	)
	if err != nil {
		return fmt.Errorf("complete agent job with result: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAgentJobNotFound
	}
	if err := finishOpenAttempt(ctx, tx, jobID, status, note, now); err != nil {
		return err
	}
	if err := s.queueUnansweredAlertTx(ctx, tx, jobID, status, now); err != nil {
		return err
	}
	routed, err := s.routeCompletedJobTx(ctx, tx, jobID, status)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit complete-with-result tx: %w", err)
	}
	s.notifyOutbox(routed)
	return nil
}

// RecordAgentJobCost persists the worker-observed Claude spend for one
// user-scoped job, fenced on the exact claim attempt the caller was given by
// ClaimAgentJobs. This is the same claim fencing CompleteAgentJob and
// CompleteAgentJobWithResult use, so a stale worker whose claim was requeued
// (and re-claimed by another worker, incrementing attempts) cannot overwrite
// a newer attempt's recorded cost. Deliberately no status predicate: a cost
// report can legitimately arrive after the job has already reached a
// terminal state (it is sent between ParseClaudeResult and CheckResult,
// which runs after completion is possible) — only the attempt identity
// matters here, unlike the terminal-transition writers above. Returns
// ErrAgentJobNotFound on zero rows affected (job id/user mismatch, or a
// stale attempt), mirroring every other claim-fenced write in this file.
//
// last-reported-attempt-wins (a plain SET), not a running sum: this keeps
// the report idempotent under an HTTP retry. Cumulative spend across
// retries remains available from mctl_agent_job_cost_usd_total.
func (s *Store) RecordAgentJobCost(ctx context.Context, userID, jobID int64, attempt int, cost float64) error {
	_, err := s.RecordAgentJobUsage(ctx, userID, jobID, attempt, Usage{CostUSD: cost})
	return err
}

// RetryAgentJob returns a processing job to the queue after a transient
// failure. When attempts have reached max_attempts the job goes to
// dead_letter instead; otherwise it becomes pending with next_run_at pushed
// out by the exponential backoff for its attempt count. Returns the resulting
// status so the caller can count dead-letters.
func (s *Store) RetryAgentJob(ctx context.Context, jobID int64, attempt int, errMsg string) (string, error) {
	return s.retryAgentJob(ctx, jobID, attempt, errMsg, AgentJobBackoff, false)
}

// WorkerRetryBackoff is the delay before a job whose invocation the worker
// itself reported as failed runs again: min(5s * 2^(n-1), AgentJobBackoff(n)).
// The visibility timeout (minutes) is for a worker that vanished; a worker
// that is alive and says the run failed does not need to wait for it, and a
// conversation is blocked meanwhile because claims serialize per
// conversation. The cap keeps a deterministic failure from being retried
// faster than the general schedule would allow.
func WorkerRetryBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	d := 5 * time.Second
	for i := 1; i < attempts && d < time.Minute; i++ {
		d *= 2
	}
	if g := AgentJobBackoff(attempts); g < d {
		return g
	}
	return d
}

// WorkerRetryShortAttempts is how many failed attempts a worker-reported
// failure may requeue quickly. Later failures are left to the visibility
// sweeper: a provider outage of a few minutes must not burn the whole
// max_attempts budget in about a minute and dead-letter every in-flight job,
// which is what the minutes-long sweeper schedule used to prevent.
const WorkerRetryShortAttempts = 2

// RequeueFailedInvocation is RetryAgentJob with the short worker-reported
// delay (WorkerRetryBackoff), for the first WorkerRetryShortAttempts failed
// attempts only. Attempt accounting is unchanged: the attempt already counts,
// the open attempt row is closed as failed. The CAS on status and attempt
// means a worker that lost its claim cannot requeue a newer attempt's job
// (ErrAgentJobNotFound).
//
// It writes nothing, and returns JobProcessing, when the job is better left
// to RequeueStaleAgentJobs: the account switched runtime since the claim
// (completeRuntimeFence; the sweeper requeues such a job and grants it one
// more attempt, so a cut-short attempt never exhausts it), or the failure is
// past WorkerRetryShortAttempts. It never moves a job to dead_letter itself.
func (s *Store) RequeueFailedInvocation(ctx context.Context, jobID int64, attempt int, errMsg string) (string, error) {
	return s.retryAgentJob(ctx, jobID, attempt, errMsg, WorkerRetryBackoff, true)
}

func (s *Store) retryAgentJob(ctx context.Context, jobID int64, attempt int, errMsg string, delay func(attempts int) time.Duration, worker bool) (string, error) {
	now := time.Now().UTC()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin retry tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var attempts, maxAttempts int
	var fenceOK bool
	err = tx.QueryRowContext(ctx,
		`SELECT attempts, max_attempts, `+completeRuntimeFence+` FROM agent_jobs
		  WHERE id = $1 AND status = $2 AND attempts = $3`,
		jobID, JobProcessing, attempt,
	).Scan(&attempts, &maxAttempts, &fenceOK)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAgentJobNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select job for retry: %w", err)
	}

	if worker && (!fenceOK || attempts > WorkerRetryShortAttempts) {
		return JobProcessing, nil
	}
	status := JobPending
	nextRun := now.Add(delay(attempts))
	if attempts >= maxAttempts {
		if worker {
			// A worker-reported failure never spends the last attempt: the
			// sweeper decides, as it always did.
			return JobProcessing, nil
		}
		status = JobDeadLetter
		nextRun = now
	}
	// The SELECT above took no row lock, so between it and this UPDATE another
	// transaction (e.g. the stale-claim sweeper) may have moved the row out of
	// processing. Guard on status again and check RowsAffected: a zero count
	// means we lost that race, so roll back and report it rather than
	// returning a status we never actually wrote.
	// The worker variant repeats the runtime fence here: it was read above
	// without a lock, and a runtime switch in between must not let a fenced
	// attempt be counted as failed. A zero count is ErrAgentJobNotFound.
	updateFence := ""
	if worker {
		updateFence = " AND " + completeRuntimeFence
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE agent_jobs
		    SET status = $1, next_run_at = $2, last_error = $3, updated_at = $4
		  WHERE id = $5 AND status = $6 AND attempts = $7`+updateFence,
		status, nextRun, nullable(errMsg), now, jobID, JobProcessing, attempt,
	)
	if err != nil {
		return "", fmt.Errorf("retry agent job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrAgentJobNotFound
	}
	if err := finishOpenAttempt(ctx, tx, jobID, JobFailed, errMsg, now); err != nil {
		return "", err
	}
	var routed bool
	if status == JobDeadLetter {
		if err := s.queueUnansweredAlertTx(ctx, tx, jobID, status, now); err != nil {
			return "", err
		}
		if routed, err = s.routeJobEventTx(ctx, tx, jobID, RouteWorkerFailure); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit retry tx: %w", err)
	}
	s.notifyOutbox(routed)
	return status, nil
}

// ReleaseUnissuedClaim undoes a claim whose credential was never issued (the
// job token could not be minted, so no envelope, token or worker holds the
// attempt). Unlike RetryAgentJob it is not a failed attempt: the job returns
// from processing to pending with its attempt count restored, so a signer
// outage never moves it toward dead_letter. The open attempt row is removed
// (the attempt never ran); turn_id and coalesced members are left as they
// are, exactly as on a retry. The CAS covers status, attempt and claimant;
// zero rows is ErrAgentJobNotFound and nothing is written.
func (s *Store) ReleaseUnissuedClaim(ctx context.Context, jobID int64, attempt int, replicaID string) error {
	now := time.Now().UTC()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin release tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx,
		`UPDATE agent_jobs
		    SET status = $1, attempts = attempts - 1, claimed_by = NULL, claimed_at = NULL,
		        next_run_at = $2, last_error = $3, updated_at = $4
		  WHERE id = $5 AND status = $6 AND attempts = $7 AND claimed_by = $8`,
		JobPending, now.Add(releaseUnissuedDelay), "job token mint failed", now,
		jobID, JobProcessing, attempt, replicaID,
	)
	if err != nil {
		return fmt.Errorf("release unissued claim: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAgentJobNotFound
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM agent_job_attempts WHERE job_id = $1 AND attempt = $2 AND finished_at IS NULL`,
		jobID, attempt,
	); err != nil {
		return fmt.Errorf("delete unissued attempt: %w", err)
	}
	// No token for this attempt ever left the server and the attempt number is
	// reused by the next claim, so its reservation goes. This is the only path
	// that removes a reservation without a cost report.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM agent_usage WHERE job_id = $1 AND attempt = $2 AND status = $3`,
		jobID, attempt, UsageReserved,
	); err != nil {
		return fmt.Errorf("delete unissued reservation: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit release tx: %w", err)
	}
	return nil
}

// releaseUnissuedDelay is the fixed short delay before a released claim is
// due again; deliberately not AgentJobBackoff, so repeated outages do not
// grow the delay.
const releaseUnissuedDelay = time.Second

// AgentJobOwner returns the user id owning a job, for attributing audit rows
// of a request that names a job but carries no account identity.
func (s *Store) AgentJobOwner(ctx context.Context, jobID int64) (int64, bool, error) {
	var uid int64
	err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM agent_jobs WHERE id = $1`, jobID).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("agent job owner: %w", err)
	}
	return uid, true, nil
}

// finishOpenAttempt closes the newest still-running attempt row for a job.
func finishOpenAttempt(ctx context.Context, ex execer, jobID int64, status, errMsg string, now time.Time) error {
	if _, err := ex.ExecContext(ctx,
		`UPDATE agent_job_attempts SET finished_at = $1, status = $2, error = $3
		  WHERE id = (
		        SELECT id FROM agent_job_attempts
		         WHERE job_id = $4 AND finished_at IS NULL
		         ORDER BY id DESC LIMIT 1
		  )`,
		now, status, nullable(errMsg), jobID,
	); err != nil {
		return fmt.Errorf("finish job attempt: %w", err)
	}
	return nil
}

// RequeueStaleAgentJobs returns processing jobs whose claim is older than
// visibility to the queue (crash recovery: the worker died mid-job). Jobs
// that have exhausted their attempts go to dead_letter instead of looping
// forever. Returns (requeued, deadLettered).
func (s *Store) RequeueStaleAgentJobs(ctx context.Context, visibility time.Duration) (int64, int64, error) {
	if visibility <= 0 {
		return 0, 0, nil
	}
	now := time.Now().UTC()
	cutoff := now.Add(-visibility)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("begin requeue tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Lock order matters: workers (CompleteAgentJob / RetryAgentJob) update
	// agent_jobs first and agent_job_attempts second, so the sweep must do the
	// same — transition the stale jobs first, collect the ids it actually
	// moved, then close those jobs' attempt rows. Touching attempts first
	// would take the two tables' locks in the opposite order and deadlock on
	// Postgres against a still-alive worker finishing the same job.
	//
	// A stale job the completion fence refused (claimed under a runtime the
	// account no longer runs, ADR 0008) is requeued first, before the
	// dead-letter rule can see it: the switch cut its attempt short, so it
	// must not be the attempt that exhausts the job. It gets one more attempt
	// when it was on its last one; attempt numbers stay monotonic, so the
	// claim identity is never reused.
	fencedIDs, err := requeueTransition(ctx, tx,
		`UPDATE agent_jobs
		    SET status = $1, next_run_at = $2, last_error = $3, updated_at = $2,
		        max_attempts = CASE WHEN attempts >= max_attempts THEN attempts + 1 ELSE max_attempts END
		  WHERE status = $4 AND claimed_at < $5 AND NOT `+completeRuntimeFence+`
		 RETURNING id`,
		JobPending, now, "runtime switched, requeued for the new runtime", JobProcessing, cutoff,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("requeue runtime-fenced jobs: %w", err)
	}
	deadIDs, err := requeueTransition(ctx, tx,
		`UPDATE agent_jobs
		    SET status = $1, last_error = $2, updated_at = $3
		  WHERE status = $4 AND claimed_at < $5 AND attempts >= max_attempts
		 RETURNING id`,
		JobDeadLetter, "visibility timeout, attempts exhausted", now, JobProcessing, cutoff,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("dead-letter stale jobs: %w", err)
	}
	requeuedIDs, err := requeueTransition(ctx, tx,
		`UPDATE agent_jobs
		    SET status = $1, next_run_at = $2, last_error = $3, updated_at = $2
		  WHERE status = $4 AND claimed_at < $5
		 RETURNING id`,
		JobPending, now, "visibility timeout, requeued", JobProcessing, cutoff,
	)
	if err != nil {
		return 0, 0, fmt.Errorf("requeue stale jobs: %w", err)
	}

	// Close the abandoned attempt rows of exactly the jobs transitioned above.
	// Otherwise the timed-out attempt stays open forever: the next claim opens
	// another running attempt and finishOpenAttempt only ever closes the
	// newest one, corrupting attempt history and any open-attempt monitoring.
	closeAttempts := func(ids []int64, reason string) error {
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx,
				`UPDATE agent_job_attempts
				    SET finished_at = $1, status = $2, error = $3
				  WHERE job_id = $4 AND finished_at IS NULL`,
				now, JobFailed, reason, id,
			); err != nil {
				return fmt.Errorf("close stale attempts: %w", err)
			}
		}
		return nil
	}
	if err := closeAttempts(append(append([]int64{}, deadIDs...), requeuedIDs...), "visibility timeout"); err != nil {
		return 0, 0, err
	}
	if err := closeAttempts(fencedIDs, "runtime switched"); err != nil {
		return 0, 0, err
	}
	// agent_jobs was locked first above; the ledger follows. The attempts'
	// tokens have left the server, so their reservations are held, never
	// released.
	for _, ids := range [][]int64{fencedIDs, deadIDs, requeuedIDs} {
		if err := holdReservations(ctx, tx, ids, now); err != nil {
			return 0, 0, err
		}
	}
	// Attempts the worker itself ended (complete, fail, retry, dead-letter)
	// without a cost report: hold their reservations once the grace has passed.
	if err := holdEndedReservations(ctx, tx, now); err != nil {
		return 0, 0, err
	}
	var routed bool
	for _, id := range deadIDs {
		if err := s.queueUnansweredAlertTx(ctx, tx, id, JobDeadLetter, now); err != nil {
			return 0, 0, err
		}
		wrote, err := s.routeJobEventTx(ctx, tx, id, RouteWorkerFailure)
		if err != nil {
			return 0, 0, err
		}
		routed = routed || wrote
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("commit requeue tx: %w", err)
	}
	s.notifyOutbox(routed)
	return int64(len(requeuedIDs) + len(fencedIDs)), int64(len(deadIDs)), nil
}

// requeueTransition runs one stale-claim UPDATE ... RETURNING id and collects
// the ids of the rows it transitioned.
func requeueTransition(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// purgeAgentJobs deletes a user's queue rows within the caller's transaction.
// Registered with the base purgeAgentData (agent_domain.go) via
// purgeAgentJobsHook so account deletion also drops queued/attempted jobs; the
// queue tables live in this PR, so their purge lives here rather than in the
// base list.
func purgeAgentJobs(ctx context.Context, ex execer, userID int64) error {
	stmts := []string{
		// Take the job row locks FIRST, matching the worker's lock order
		// (agent_jobs → agent_job_attempts). Deleting attempts before locking
		// the jobs would take the two tables in the opposite order and could
		// deadlock on Postgres against CompleteAgentJob/RetryAgentJob running
		// for the same user's processing job. The self-assignment is a no-op
		// write whose only purpose is acquiring those locks.
		`UPDATE agent_jobs SET updated_at = updated_at WHERE user_id = $1`,
		`DELETE FROM agent_job_attempts WHERE job_id IN (SELECT id FROM agent_jobs WHERE user_id = $1)`,
		`DELETE FROM agent_usage WHERE user_id = $1`,
		`DELETE FROM agent_jobs WHERE user_id = $1`,
	}
	for _, q := range stmts {
		if _, err := ex.ExecContext(ctx, q, userID); err != nil {
			return fmt.Errorf("purge agent jobs: %w", err)
		}
	}
	return nil
}

func init() { purgeAgentJobsHook = purgeAgentJobs }

// CountAgentJobs returns the number of jobs per status, for the queue gauges.
func (s *Store) CountAgentJobs(ctx context.Context) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT status, COUNT(*) FROM agent_jobs GROUP BY status`,
	)
	if err != nil {
		return nil, fmt.Errorf("count agent jobs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string]int64)
	for rows.Next() {
		var status string
		var n int64
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("scan job count: %w", err)
		}
		out[status] = n
	}
	return out, rows.Err()
}
