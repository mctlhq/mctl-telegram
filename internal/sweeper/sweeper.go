// Package sweeper runs periodic maintenance jobs against the store: session
// TTL enforcement, audit-log retention, and refresh-token expiry. All are
// best-effort — the per-request gates remain authoritative — and all log their
// row counts so an operator can observe turnover in Loki without poking the DB.
package sweeper

import (
	"context"
	"log/slog"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/agent/control"
	"github.com/mctlhq/mctl-telegram/internal/agent/executor"
	"github.com/mctlhq/mctl-telegram/internal/agent/queue"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

// SessionSweeperInterval is how often Sessions() wakes up. One hour is fine
// granularity for 30-day idle / 90-day absolute TTLs and keeps the DB query
// rate negligible.
const SessionSweeperInterval = time.Hour

// Sessions runs Store.SweepExpiredSessions on an interval until ctx is
// cancelled. Logs the row count at info level so an operator can see TTL
// turnover in Loki without digging through the DB.
//
// The sweeper is best-effort: a query error logs and the loop continues —
// CheckSessionValid on the request path is the authoritative gate, so a
// missed sweep just means an expired row sits in storage a bit longer
// before the next per-request check flips it.
func Sessions(ctx context.Context, store *db.Store) {
	ticker := time.NewTicker(SessionSweeperInterval)
	defer ticker.Stop()
	// Run once immediately so a freshly-started pod doesn't wait an hour
	// before clearing any sessions that expired while we were down.
	sweepOnce(ctx, store)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sweepOnce(ctx, store)
		}
	}
}

func sweepOnce(ctx context.Context, store *db.Store) {
	idleRows, idleErr := store.SweepIdleSessions(ctx)
	if idleErr != nil {
		slog.Warn("idle session sweep failed", "err", idleErr)
	} else if idleRows > 0 {
		slog.Info("session sweep", "reason", "idle_expiry", "revoked_rows", idleRows)
	}

	absRows, absErr := store.SweepAbsoluteSessions(ctx)
	if absErr != nil {
		slog.Warn("absolute session sweep failed", "err", absErr)
	} else if absRows > 0 {
		slog.Info("session sweep", "reason", "absolute_expiry", "revoked_rows", absRows)
	}
}

// AuditSweeperInterval is how often AuditLog() wakes up. Daily is plenty —
// the retention window is measured in days, so a missed sweep just leaves a
// handful of rows around for ~24h longer than promised.
const AuditSweeperInterval = 24 * time.Hour

// AuditLog runs Store.SweepAuditLog on an interval until ctx is cancelled.
// retention is the maximum age of a row before it's deleted; values <= 0
// (e.g. AUDIT_RETENTION_DAYS=0) are treated as "keep forever" and the
// sweep becomes a no-op without disabling the goroutine — keeps the
// operator-facing config simple.
func AuditLog(ctx context.Context, store *db.Store, retention time.Duration) {
	ticker := time.NewTicker(AuditSweeperInterval)
	defer ticker.Stop()
	auditSweepOnce(ctx, store, retention)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			auditSweepOnce(ctx, store, retention)
		}
	}
}

func auditSweepOnce(ctx context.Context, store *db.Store, retention time.Duration) {
	rows, err := store.SweepAuditLog(ctx, retention)
	if err != nil {
		slog.Warn("audit sweep failed", "err", err)
		return
	}
	if rows > 0 {
		slog.Info("audit sweep", "deleted_rows", rows, "retention", retention)
	}
}

// RefreshTokenSweeperInterval is how often RefreshTokens() wakes up. Daily is
// plenty — refresh tokens live for weeks, so a missed sweep just leaves expired
// rows in the table ~24h longer; LookupRefreshToken still rejects them.
const RefreshTokenSweeperInterval = 24 * time.Hour

// RefreshTokens runs Store.SweepExpiredRefreshTokens on an interval until ctx
// is cancelled, deleting refresh-token rows past their absolute expiry. Like
// the other sweepers it is best-effort: the per-request LookupRefreshToken
// check is authoritative, so a failed sweep only delays table cleanup.
func RefreshTokens(ctx context.Context, store *db.Store) {
	ticker := time.NewTicker(RefreshTokenSweeperInterval)
	defer ticker.Stop()
	refreshTokenSweepOnce(ctx, store)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refreshTokenSweepOnce(ctx, store)
		}
	}
}

func refreshTokenSweepOnce(ctx context.Context, store *db.Store) {
	rows, err := store.SweepExpiredRefreshTokens(ctx)
	if err != nil {
		slog.Warn("refresh token sweep failed", "err", err)
		return
	}
	if rows > 0 {
		slog.Info("refresh token sweep", "deleted_rows", rows)
	}
}

// ConnectAudience deletes connect audience counters that have left their
// retention window, at boot and then daily until ctx is cancelled.
func ConnectAudience(ctx context.Context, store *db.Store) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if n, err := store.SweepConnectAudience(ctx, time.Now()); err != nil {
			slog.Warn("connect audience sweep failed", "err", err)
		} else if n > 0 {
			slog.Info("connect audience sweep", "deleted_rows", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ForkEvalSweeperInterval is how often open fork eval runs past their TTL are
// expired.
const ForkEvalSweeperInterval = 15 * time.Minute

// ForkEvals runs Store.ExpireForkEvalRuns at boot and then every
// ForkEvalSweeperInterval until ctx is cancelled. A failure is logged and
// retried on the next tick.
func ForkEvals(ctx context.Context, store *db.Store) {
	ticker := time.NewTicker(ForkEvalSweeperInterval)
	defer ticker.Stop()
	forkEvalSweepOnce(ctx, store)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			forkEvalSweepOnce(ctx, store)
		}
	}
}

func forkEvalSweepOnce(ctx context.Context, store *db.Store) {
	n, err := store.ExpireForkEvalRuns(ctx, time.Now().UTC())
	if err != nil {
		slog.Warn("fork eval sweep failed", "err", err)
		return
	}
	if n > 0 {
		slog.Info("fork eval sweep", "expired_runs", n)
	}
}

// JobLeads keeps job_leads in line with the privacy page until ctx is
// cancelled: it deletes leads not updated within retention and encrypts any
// that still have fields in the clear. It runs at boot and then daily.
func JobLeads(ctx context.Context, store *db.Store, retention time.Duration) {
	ticker := time.NewTicker(AgentRetentionSweeperInterval)
	defer ticker.Stop()
	jobLeadsSweepOnce(ctx, store, retention)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			jobLeadsSweepOnce(ctx, store, retention)
		}
	}
}

func jobLeadsSweepOnce(ctx context.Context, store *db.Store, retention time.Duration) {
	deleted, err := store.SweepJobLeads(ctx, retention)
	if err != nil {
		slog.Warn("job lead retention sweep failed", "err", err)
	} else if deleted > 0 {
		slog.Info("job lead retention sweep", "deleted_rows", deleted, "retention", retention)
	}
	sealed, failed, err := store.SealPlaintextJobLeads(ctx)
	if err != nil {
		slog.Warn("job lead seal pass failed", "err", err, "sealed", sealed, "failed", failed)
		return
	}
	if sealed > 0 || failed > 0 {
		slog.Info("job lead seal pass", "sealed", sealed, "failed", failed)
	}
}

// AgentRetentionSweeperInterval is how often AgentRetention() wakes up. Daily
// matches the other retention sweeps; the window is measured in days.
const AgentRetentionSweeperInterval = 24 * time.Hour

// AgentRetention runs Store.SweepAgentMessageBodies on an interval until ctx
// is cancelled, deleting incoming_events and conversation_messages rows older
// than retention. Unlike the other sweepers this one is a privacy control,
// not just table hygiene: the rows carry (encrypted) third-party message
// content that must not accumulate indefinitely. retention <= 0 keeps rows
// forever, matching the audit sweeper convention.
func AgentRetention(ctx context.Context, store *db.Store, retention time.Duration) {
	ticker := time.NewTicker(AgentRetentionSweeperInterval)
	defer ticker.Stop()
	agentRetentionSweepOnce(ctx, store, retention)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			agentRetentionSweepOnce(ctx, store, retention)
		}
	}
}

func agentRetentionSweepOnce(ctx context.Context, store *db.Store, retention time.Duration) {
	rows, err := store.SweepAgentMessageBodies(ctx, retention)
	if err != nil {
		slog.Warn("agent retention sweep failed", "err", err)
		return
	}
	if rows > 0 {
		slog.Info("agent retention sweep", "deleted_rows", rows, "retention", retention)
	}
}

// AgentJobsSweeperInterval is how often AgentJobs() wakes up. One minute keeps
// crash-recovery latency (visibility timeout -> requeue) tight without
// meaningful DB load — the requeue query touches an indexed status column.
const AgentJobsSweeperInterval = time.Minute

// AgentJobs runs queue maintenance until ctx is cancelled: stale processing
// claims return to pending (crash recovery for a worker that died mid-job;
// dead_letter once attempts are exhausted), and pending_approval actions past
// their TTL expire. Like the other sweepers it is best-effort — the queue's
// compare-and-set transitions are the authoritative gates, so a missed sweep
// only delays recovery by a tick.
func AgentJobs(ctx context.Context, q *queue.Queue, visibility, approvalTTL, unclaimedAfter time.Duration) {
	ticker := time.NewTicker(AgentJobsSweeperInterval)
	defer ticker.Stop()
	agentJobsSweepOnce(ctx, q, visibility, approvalTTL, unclaimedAfter)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			agentJobsSweepOnce(ctx, q, visibility, approvalTTL, unclaimedAfter)
		}
	}
}

func agentJobsSweepOnce(ctx context.Context, q *queue.Queue, visibility, approvalTTL, unclaimedAfter time.Duration) {
	requeued, dead, err := q.RequeueStale(ctx, visibility)
	if err != nil {
		slog.Warn("agent job requeue sweep failed", "err", err)
	} else if requeued > 0 || dead > 0 {
		slog.Info("agent job sweep", "requeued", requeued, "dead_lettered", dead, "visibility", visibility)
	}

	if routed, err := q.RouteUnclaimed(ctx, unclaimedAfter); err != nil {
		slog.Warn("agent job unclaimed routing sweep failed", "err", err)
	} else if routed > 0 {
		slog.Info("agent job sweep", "routed_unclaimed", routed, "after", unclaimedAfter)
	}

	if err := q.RefreshUsageGauges(ctx); err != nil {
		slog.Warn("agent usage gauge refresh failed", "err", err)
	}

	expired, err := q.Store.ExpireStaleAgentActions(ctx, approvalTTL)
	if err != nil {
		slog.Warn("agent action expiry sweep failed", "err", err)
	} else if expired > 0 {
		slog.Info("agent action sweep", "expired_approvals", expired, "ttl", approvalTTL)
	}
}

// AgentExecutorSweeperInterval is how often AgentExecutor() wakes up. Half
// of executor.Executor's default StuckGrace (2m), so a crashed send is
// retried on roughly the first sweep after it becomes eligible rather than
// waiting up to a full extra interval.
const AgentExecutorSweeperInterval = time.Minute

// AgentExecutor runs the executor's two background responsibilities until
// ctx is cancelled: retrying sends stuck in `executing` past their grace
// window (crash recovery), and sending guarded-mode actions that were
// auto-approved by propose_reply but never picked up by an owner /mctl
// approve (there is none to wait for in guarded mode).
func AgentExecutor(ctx context.Context, exec *executor.Executor) {
	ticker := time.NewTicker(AgentExecutorSweeperInterval)
	defer ticker.Stop()
	agentExecutorSweepOnce(ctx, exec)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			agentExecutorSweepOnce(ctx, exec)
		}
	}
}

func agentExecutorSweepOnce(ctx context.Context, exec *executor.Executor) {
	if stuck, err := exec.RecoverStuck(ctx); err != nil {
		slog.Warn("executor recovery sweep failed", "err", err)
	} else if stuck > 0 {
		slog.Warn("executor recovered stuck executing actions", "count", stuck)
	}
	if n, err := exec.ProcessApproved(ctx); err != nil {
		slog.Warn("executor approved-action sweep failed", "err", err)
	} else if n > 0 {
		slog.Info("executor sent approved actions", "count", n)
	}
}

// AgentNotifierSweeperInterval is how often AgentNotifier() wakes up. An
// approval request or summary sitting unsent for up to this long is an
// acceptable trade against not hammering Saved Messages sends.
const AgentNotifierSweeperInterval = 30 * time.Second

// AgentNotifier delivers pending owner_notifications rows until ctx is
// cancelled.
func AgentNotifier(ctx context.Context, notifier *control.Notifier) {
	ticker := time.NewTicker(AgentNotifierSweeperInterval)
	defer ticker.Stop()
	agentNotifierSweepOnce(ctx, notifier)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			agentNotifierSweepOnce(ctx, notifier)
		}
	}
}

func agentNotifierSweepOnce(ctx context.Context, notifier *control.Notifier) {
	delivered, failed, err := notifier.DeliverPending(ctx)
	if err != nil {
		slog.Warn("notifier delivery sweep failed", "err", err)
		return
	}
	if delivered > 0 || failed > 0 {
		slog.Info("notifier delivery sweep", "delivered", delivered, "failed", failed)
	}
}
