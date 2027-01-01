package metrics

// Personal Assistant bot metrics (issue #1313 slice d2): webhook ingress,
// the outbox, and the getWebhookInfo monitor (threat model T4).

import (
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// PAWebhookProblems is pa.WebhookProblems(): the closed problem label set
// (TestPAWebhookProblemLabels in internal/pa keeps them equal).
var PAWebhookProblems = []string{"url_changed", "allowed_updates_changed", "delivery_error", "secret_rejected"}

// PAOutboxOutcomes is the closed outcome label set of mctl_pa_outbox_total
// (the pa.OutboxOutcome* constants).
var PAOutboxOutcomes = []string{
	"sent", "retry", "failed", "refused", "dropped", "unknown", "stale", "claim_error",
	"button_expired", "update_reused",
}

// PACallbackAnswerOutcomes is the closed outcome label set of
// mctl_pa_callback_answers_total (the pa.CallbackAnswer* constants).
var PACallbackAnswerOutcomes = []string{"answered", "failed"}

// PAUpdateOutcomes is the closed outcome label set of
// mctl_pa_updates_total (the pa.Outcome* constants of the webhook).
var PAUpdateOutcomes = []string{
	"accepted", "duplicate", "malformed", "unsupported_kind", "business", "not_private",
	"chat_from_mismatch", "sender_chat", "via_bot", "no_sender", "bot_sender",
	"inline_callback", "callback_no_data", "game_callback",
	"bad_secret", "bad_method", "too_large", "read_error", "dedup_error", "handler_error", "gave_up",
}

// PARunPhases is the closed phase label set of mctl_pa_run_phase_seconds
// (pa.RunPhases(); TestPARunPhaseLabels in internal/pa keeps them equal).
var PARunPhases = []string{"queue", "model", "tool", "run", "total", "delivery"}

// PARunUnansweredOutcomes is the closed outcome label set of
// mctl_pa_run_unanswered_seconds (the pa.Unanswered* constants).
var PARunUnansweredOutcomes = []string{"failed", "cancelled", "lease_expired"}

// PARunObservations are the valid (completeness, reason) pairs of
// mctl_pa_run_observations_total (the pa.Obs* constants).
var PARunObservations = [][2]string{
	{"complete", "none"},
	{"partial", "timer_missing"},
	{"partial", "unknown_created_at"},
	{"missing", "no_trace_context"},
}

// PAWorkerStages and PAWorkerResults are the closed label sets of
// mctl_pa_worker_stage_seconds (the agentworker.PAStage* and PAResult*
// constants).
var (
	PAWorkerStages  = []string{"model_call", "tool_call", "reply_post"}
	PAWorkerResults = []string{"ok", "error", "timeout", "cancelled", "denied", "approval_pending"}
)

// Closed label sets of the PA usage telemetry (#1446): the worker's
// attempt, token, cost and run-usage series and the server's settlement
// series. A test keeps the worker ones equal to the agentworker
// constants and PASettleBases equal to jobs.SettleBases.
var (
	PAWorkerAttemptOutcomes = []string{"ok", "error", "timeout", "cancelled", "rate_limited", "server_error"}
	PAWorkerReturnedClasses = []string{"same", "different", "absent"}
	PAWorkerUsagePresence   = []string{"reported", "unreported"}
	PAWorkerTokenKinds      = []string{"input", "output", "cached", "reasoning"}
	// PAWorkerCostBases excludes "actual": it is reserved and never emitted.
	PAWorkerCostBases    = []string{"estimated", "subscription", "unknown"}
	PAUsageCoverages     = []string{"complete", "partial", "missing"}
	PAWorkerRunOutcomes  = []string{"replied", "stopped", "abandoned"}
	PASettleBases        = []string{"reported", "capped", "floor", "reservation"}
	PASettleCoverages    = []string{"complete", "partial", "missing", "none"}
	PASettleTokenDirects = []string{"input", "output"}
)

// paSettleBuckets are the buckets of mctl_pa_run_settled_usd.
var paSettleBuckets = []float64{0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1}

// paRunBuckets are the buckets of every PA duration histogram.
var paRunBuckets = []float64{0.25, 0.5, 1, 2, 4, 8, 15, 30, 60, 120, 300}

// PAFailureReasons is the closed reason label set of mctl_pa_job_failures_total
// (jobs.FailureReasons(); TestPAFailureReasonLabels in internal/pa keeps them equal).
var PAFailureReasons = []string{
	"provider_rate_limit",
	"provider_server",
	"provider_request",
	"provider_error",
	"empty_answer",
	"context_limit",
	"cost_limit",
	"tool_cap",
	"tool_error",
	"tool_after_card",
	"lease_short",
	"lease_expired",
	"claim_failed",
	"turn_timeout",
	"reply_timeout",
	"deadline",
	"invalid_claim",
	"abandoned",
}

type paCollectors struct {
	// phases is where a run's time went, per phase (internal/pa/timing.go).
	phases                *prometheus.HistogramVec
	unanswered            *prometheus.HistogramVec
	traceDrops            prometheus.Counter
	observed              *prometheus.CounterVec
	workerStage           *prometheus.HistogramVec
	jobFailures           *prometheus.CounterVec
	operatorAlertFailures prometheus.Counter

	// Usage telemetry (#1446). Observational only.
	workerAttempts *prometheus.CounterVec
	workerTokens   *prometheus.CounterVec
	workerCost     *prometheus.CounterVec
	workerRunUsage *prometheus.CounterVec
	settledTotal   *prometheus.CounterVec
	settledHist    *prometheus.HistogramVec
	usageReports   *prometheus.CounterVec
	settledTokens  *prometheus.CounterVec

	updates *prometheus.CounterVec
	outbox  *prometheus.CounterVec
	answers *prometheus.CounterVec
	checks  *prometheus.CounterVec
	// problemChecks counts readable checks per problem found. The problem
	// gauge holds the last check's value until the next one, so its
	// samples count scrapes, not checks; alerts that need "seen at two
	// checks" count increments of this instead.
	problemChecks *prometheus.CounterVec
	// up, ok and lastOK have no labels but are vectors so that they do
	// not exist at all until the monitor starts: with PA_ENABLED off there
	// is no webhook to watch, and a 0 would read as "unreadable".
	up      *prometheus.GaugeVec
	ok      *prometheus.GaugeVec
	lastOK  *prometheus.GaugeVec
	problem *prometheus.GaugeVec
	pending *prometheus.GaugeVec
	lastErr *prometheus.GaugeVec
}

func newPACollectors() *paCollectors {
	c := &paCollectors{
		phases: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mctl_pa_run_phase_seconds",
			Help:    "Time a Personal Assistant run spent per phase: queue (created to claimed), model and tool (summed over the run), run (claimed to reply), total (created to reply). Only runs one replica saw end to end.",
			Buckets: paRunBuckets,
		}, []string{"phase"}),
		traceDrops: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mctl_pa_trace_spans_dropped_total",
			Help: "Personal Assistant trace spans not confirmed exported: queue overflow, a span ended after shutdown, a batch whose export failed or timed out (it may still have arrived), or spans left at the shutdown deadline. Always 0 while tracing is disabled.",
		}),
		unanswered: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mctl_pa_run_unanswered_seconds",
			Help:    "Claim-to-end time of a Personal Assistant run that ended without a reply, by outcome: failed, cancelled or lease_expired. Only runs whose claim this replica saw.",
			Buckets: paRunBuckets,
		}, []string{"outcome"}),
		observed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_run_observations_total",
			Help: "Terminal Personal Assistant runs by how completely they were observed: complete, partial (timer_missing: this replica did not see the claim, a restart or another replica; unknown_created_at) or missing (no_trace_context). Counted once, by the process whose terminal update affected the row. Not cross-replica coverage.",
		}, []string{"completeness", "reason"}),
		workerStage: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mctl_pa_worker_stage_seconds",
			Help:    "Duration of one PA worker stage: model_call (the model call alone; it differs from the server's model phase), tool_call or reply_post, by result. Lost with a scrape gap: the per-run totals in the worker log are the durable record.",
			Buckets: paRunBuckets,
		}, []string{"stage", "result"}),
		jobFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_job_failures_total",
			Help: "Personal Assistant runs that ended without an answer, by closed failure reason.",
		}, []string{"reason"}),
		operatorAlertFailures: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mctl_pa_operator_alert_failures_total",
			Help: "Failed attempts to send a PA run-failure alert to a configured admin (TG_LOGIN_ADMINS), one per admin per failed send.",
		}),
		workerAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_worker_model_attempts_total",
			Help: "PA provider attempts by configured model, returned-model class (same, different or absent: the provider's model field against AGENT_MODEL), outcome and whether the provider reported usage.",
		}, []string{"model", "returned", "outcome", "usage"}),
		workerTokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_worker_tokens_total",
			Help: "Tokens the provider reported for PA calls, by configured model and kind (input, output, cached, reasoning). Only fields the provider supplied are added; absent is never counted as zero.",
		}, []string{"model", "kind"}),
		workerCost: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_worker_estimated_cost_usd_total",
			Help: "List-price estimate in USD of PA calls whose usage was reported, by configured model and cost basis (estimated, subscription or unknown). Not a billed amount.",
		}, []string{"model", "basis"}),
		workerRunUsage: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_worker_run_usage_total",
			Help: "Finished PA runs on the worker by usage coverage (complete, partial or missing) and outcome.",
		}, []string{"coverage", "outcome"}),
		settledTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_run_settled_usd_total",
			Help: "USD settled against the PA windows by finished runs, by settle basis: reported, capped (cut to the settle factor), floor (the per-turn floor decided) or reservation (cost unreported).",
		}, []string{"basis"}),
		settledHist: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mctl_pa_run_settled_usd",
			Help:    "USD settled per finished PA run, by settle basis.",
			Buckets: paSettleBuckets,
		}, []string{"basis"}),
		usageReports: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_run_usage_reports_total",
			Help: "Settled PA runs by the coverage of the worker's usage report: complete, partial, missing, or none (no valid report).",
		}, []string{"coverage"}),
		settledTokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_run_tokens_total",
			Help: "Tokens reported by workers for settled PA runs, by direction and bounded model. Only counts the worker reported as known.",
		}, []string{"direction", "model"}),
		updates: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_updates_total",
			Help: "PA webhook deliveries by outcome. bad_secret counts requests without the PA_WEBHOOK_SECRET token.",
		}, []string{"outcome"}),
		outbox: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_outbox_total",
			Help: "PA outbox rows by delivery outcome. unknown: a row outlived its send lease and is not resent; claim_error: the outbox could not be read; button_expired: a consent prompt not sent because its button no longer resolves; update_reused: a reply not queued because a row for the same update id and kind exists.",
		}, []string{"outcome"}),
		answers: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_callback_answers_total",
			Help: "PA answerCallbackQuery calls after a button press committed, by outcome: answered or failed (best effort, never retried).",
		}, []string{"outcome"}),
		checks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_webhook_info_checks_total",
			Help: "getWebhookInfo checks by result: ok, problem or unreadable.",
		}, []string{"result"}),
		problemChecks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mctl_pa_webhook_problem_checks_total",
			Help: "Readable getWebhookInfo checks that found the problem. Exists from the monitor start.",
		}, []string{"problem"}),
		up: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_info_up",
			Help: "1 when the last getWebhookInfo read succeeded, 0 when it failed (state unknown, never healthy). Absent while the monitor is not running.",
		}, nil),
		ok: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_info_ok",
			Help: "1 when the last check read the webhook and found no problem; 0 on a problem or an unreadable check.",
		}, nil),
		lastOK: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_info_last_success_timestamp_seconds",
			Help: "Unix time of the last readable getWebhookInfo check; 0 from the monitor start until the first one.",
		}, nil),
		problem: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_problem",
			Help: "1 when the last readable check found the problem, else 0. Absent while the webhook is unreadable.",
		}, []string{"problem"}),
		pending: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_pending_updates",
			Help: "getWebhookInfo pending_update_count. Absent while the webhook is unreadable.",
		}, nil),
		lastErr: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "mctl_pa_webhook_info_last_error_timestamp_seconds",
			Help: "getWebhookInfo last_error_date (0: none). Absent while the webhook is unreadable.",
		}, nil),
	}
	for _, o := range PAUpdateOutcomes {
		c.updates.WithLabelValues(o).Add(0)
	}
	for _, o := range PAOutboxOutcomes {
		c.outbox.WithLabelValues(o).Add(0)
	}
	for _, o := range PACallbackAnswerOutcomes {
		c.answers.WithLabelValues(o).Add(0)
	}
	for _, o := range PARunObservations {
		c.observed.WithLabelValues(o[0], o[1]).Add(0)
	}
	for _, r := range PAFailureReasons {
		c.jobFailures.WithLabelValues(r).Add(0)
	}
	for _, b := range PASettleBases {
		c.settledTotal.WithLabelValues(b).Add(0)
	}
	for _, cv := range PASettleCoverages {
		c.usageReports.WithLabelValues(cv).Add(0)
	}
	for _, r := range []string{"ok", "problem", "unreadable"} {
		c.checks.WithLabelValues(r).Add(0)
	}
	return c
}

func (c *paCollectors) collectors() []prometheus.Collector {
	return []prometheus.Collector{c.phases, c.unanswered, c.traceDrops, c.observed, c.workerStage, c.jobFailures, c.operatorAlertFailures, c.workerAttempts, c.workerTokens, c.workerCost, c.workerRunUsage, c.settledTotal, c.settledHist, c.usageReports, c.settledTokens, c.updates, c.outbox, c.answers, c.checks, c.problemChecks, c.up, c.ok, c.lastOK, c.problem, c.pending, c.lastErr}
}

// CountPAJobFailure counts one PA run that ended without an answer. Satisfies
// pa.FailureCounter. Unknown reasons map to "abandoned".
func (r *Registry) CountPAJobFailure(reason string) {
	for _, known := range PAFailureReasons {
		if known == reason {
			r.pa.jobFailures.WithLabelValues(reason).Inc()
			return
		}
	}
	r.pa.jobFailures.WithLabelValues("abandoned").Inc()
}

// CountPAOperatorAlertFailed counts one failed attempt to send a PA
// run-failure alert to a configured admin. Satisfies pa.FailureCounter.
func (r *Registry) CountPAOperatorAlertFailed() {
	r.pa.operatorAlertFailures.Inc()
}

// CountPAUpdate counts one webhook delivery. Satisfies pa.Counter.
func (r *Registry) CountPAUpdate(outcome string) {
	r.pa.updates.WithLabelValues(outcome).Inc()
}

// ObservePARunPhase records one run phase duration. Satisfies
// pa.PhaseObserver. A phase outside the closed set is dropped.
func (r *Registry) ObservePARunPhase(phase string, d time.Duration) {
	for _, p := range PARunPhases {
		if p == phase {
			r.pa.phases.WithLabelValues(phase).Observe(d.Seconds())
			return
		}
	}
}

// AddPATraceSpansDropped counts spans the PA trace exporter dropped. Satisfies
// telemetry.DropCounter. A non-positive n is ignored.
func (r *Registry) AddPATraceSpansDropped(n int) {
	if n > 0 {
		r.pa.traceDrops.Add(float64(n))
	}
}

// ObservePARunUnanswered records the claim-to-end time of a run that ended
// without a reply. Satisfies pa.RunObserver. An outcome outside the closed
// set is dropped.
func (r *Registry) ObservePARunUnanswered(outcome string, d time.Duration) {
	for _, o := range PARunUnansweredOutcomes {
		if o == outcome {
			r.pa.unanswered.WithLabelValues(outcome).Observe(d.Seconds())
			return
		}
	}
}

// CountPARunObservation counts one terminal run by completeness. Satisfies
// pa.RunObserver. A pair outside the closed set is dropped.
func (r *Registry) CountPARunObservation(completeness, reason string) {
	for _, o := range PARunObservations {
		if o[0] == completeness && o[1] == reason {
			r.pa.observed.WithLabelValues(completeness, reason).Inc()
			return
		}
	}
}

// ObservePAWorkerStage records one PA worker stage duration. A stage or
// result outside the closed sets is dropped.
func (r *Registry) ObservePAWorkerStage(stage, result string, d time.Duration) {
	if !slices.Contains(PAWorkerStages, stage) || !slices.Contains(PAWorkerResults, result) {
		return
	}
	r.pa.workerStage.WithLabelValues(stage, result).Observe(d.Seconds())
}

// ObservePAWorkerAttempt counts one provider attempt. model is the
// configured model (bounded by UsageModel). A value outside the closed sets
// is dropped.
func (r *Registry) ObservePAWorkerAttempt(model, returned, outcome, usage string) {
	if !slices.Contains(PAWorkerReturnedClasses, returned) || !slices.Contains(PAWorkerAttemptOutcomes, outcome) ||
		!slices.Contains(PAWorkerUsagePresence, usage) {
		return
	}
	r.pa.workerAttempts.WithLabelValues(r.UsageModel(model, true), returned, outcome, usage).Inc()
}

// AddPAWorkerTokens adds tokens the provider reported. A kind outside the
// closed set or a negative count is dropped.
func (r *Registry) AddPAWorkerTokens(model, kind string, n int64) {
	if n < 0 || !slices.Contains(PAWorkerTokenKinds, kind) {
		return
	}
	r.pa.workerTokens.WithLabelValues(r.UsageModel(model, true), kind).Add(float64(n))
}

// AddPAWorkerEstimatedCost adds a list-price estimate. A basis outside the
// closed set (including the reserved "actual") or a negative amount is
// dropped.
func (r *Registry) AddPAWorkerEstimatedCost(model, basis string, usd float64) {
	if !(usd >= 0) || !slices.Contains(PAWorkerCostBases, basis) {
		return
	}
	r.pa.workerCost.WithLabelValues(r.UsageModel(model, true), basis).Add(usd)
}

// CountPAWorkerRunUsage counts one finished run by usage coverage and
// outcome. A value outside the closed sets is dropped.
func (r *Registry) CountPAWorkerRunUsage(coverage, outcome string) {
	if !slices.Contains(PAUsageCoverages, coverage) || !slices.Contains(PAWorkerRunOutcomes, outcome) {
		return
	}
	r.pa.workerRunUsage.WithLabelValues(coverage, outcome).Inc()
}

// ObservePASettled records one committed PA settlement and its usage report.
// Satisfies pa.UsageObserver. An unknown basis or coverage drops the
// matching series; a nil token count adds nothing.
func (r *Registry) ObservePASettled(basis string, settledUSD float64, coverage, model string, inputTokens, outputTokens *int64) {
	if slices.Contains(PASettleBases, basis) && settledUSD >= 0 {
		r.pa.settledTotal.WithLabelValues(basis).Add(settledUSD)
		r.pa.settledHist.WithLabelValues(basis).Observe(settledUSD)
	}
	if slices.Contains(PASettleCoverages, coverage) {
		r.pa.usageReports.WithLabelValues(coverage).Inc()
	}
	for _, t := range []struct {
		dir string
		n   *int64
	}{{"input", inputTokens}, {"output", outputTokens}} {
		if t.n != nil && *t.n >= 0 {
			r.pa.settledTokens.WithLabelValues(t.dir, r.paSettledModel(model)).Add(float64(*t.n))
		}
	}
}

// paSettledModel is the model label of a settled PA run: the model the worker
// reported, bounded by PA's own slots.
func (r *Registry) paSettledModel(model string) string {
	if model == "" {
		return "unknown"
	}
	return r.paSettledModels.label(model, true)
}

// CountPAOutbox counts one outbox outcome. Satisfies pa.OutboxCounter.
func (r *Registry) CountPAOutbox(outcome string) {
	r.pa.outbox.WithLabelValues(outcome).Inc()
}

// CountPACallbackAnswer counts one callback answer. Satisfies
// pa.CallbackCounter.
func (r *Registry) CountPACallbackAnswer(outcome string) {
	r.pa.answers.WithLabelValues(outcome).Inc()
}

// ObservePAWebhookInfo exports one getWebhookInfo check. Satisfies
// pa.WebhookGauges. An unreadable check withdraws the per-state series
// rather than leaving the last values (or zeros) to read as current.
func (r *Registry) ObservePAWebhookInfo(readable bool, problems []string, pendingUpdates int, lastErrorUnix int64, at time.Time) {
	c := r.pa
	if !readable {
		c.checks.WithLabelValues("unreadable").Inc()
		c.up.WithLabelValues().Set(0)
		c.ok.WithLabelValues().Set(0)
		c.problem.Reset()
		c.pending.Reset()
		c.lastErr.Reset()
		return
	}
	c.up.WithLabelValues().Set(1)
	c.lastOK.WithLabelValues().Set(float64(at.Unix()))
	c.pending.WithLabelValues().Set(float64(pendingUpdates))
	c.lastErr.WithLabelValues().Set(float64(lastErrorUnix))
	found := map[string]bool{}
	for _, p := range problems {
		found[p] = true
	}
	for _, p := range PAWebhookProblems {
		v := 0.0
		if found[p] {
			v = 1
			c.problemChecks.WithLabelValues(p).Inc()
		}
		c.problem.WithLabelValues(p).Set(v)
	}
	if len(problems) > 0 {
		c.checks.WithLabelValues("problem").Inc()
		c.ok.WithLabelValues().Set(0)
		return
	}
	c.checks.WithLabelValues("ok").Inc()
	c.ok.WithLabelValues().Set(1)
}

// StartPAWebhookMonitor marks the monitor as running: the last-success
// timestamp exists (at 0) from now on, so a monitor that never reads the
// webhook is visibly stale instead of absent.
func (r *Registry) StartPAWebhookMonitor() {
	r.pa.lastOK.WithLabelValues().Set(0)
	r.pa.up.WithLabelValues().Set(0)
	r.pa.ok.WithLabelValues().Set(0)
	for _, p := range PAWebhookProblems {
		r.pa.problemChecks.WithLabelValues(p).Add(0)
	}
}
