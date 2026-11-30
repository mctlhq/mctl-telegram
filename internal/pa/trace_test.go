package pa

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/pa/convo"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

// obsRecorder is a phaseRecorder that also records unanswered runs and
// observation completeness (RunObserver).
type obsRecorder struct {
	phaseRecorder
	omu        sync.Mutex
	unanswered []string
	observed   [][2]string
}

func (r *obsRecorder) ObservePARunUnanswered(outcome string, _ time.Duration) {
	r.omu.Lock()
	defer r.omu.Unlock()
	r.unanswered = append(r.unanswered, outcome)
}

func (r *obsRecorder) CountPARunObservation(c, reason string) {
	r.omu.Lock()
	defer r.omu.Unlock()
	r.observed = append(r.observed, [2]string{c, reason})
}

func (r *obsRecorder) wantObserved(t *testing.T, want ...[2]string) {
	t.Helper()
	r.omu.Lock()
	defer r.omu.Unlock()
	if !slices.Equal(r.observed, want) {
		t.Fatalf("observations = %v, want %v", r.observed, want)
	}
}

func (r *obsRecorder) wantUnanswered(t *testing.T, want ...string) {
	t.Helper()
	r.omu.Lock()
	defer r.omu.Unlock()
	if !slices.Equal(r.unanswered, want) {
		t.Fatalf("unanswered = %v, want %v", r.unanswered, want)
	}
}

func withObs(r *obsRecorder) rlOption {
	return func(c *RunLoopConfig, _ *runLoopHarness) { c.Phases = r }
}

func withTracing(tc TracingConfig) rlOption {
	return func(c *RunLoopConfig, _ *runLoopHarness) { c.Tracing = tc }
}

func (h *runLoopHarness) storedTrace(id int64) string {
	h.t.Helper()
	var s string
	if err := h.convoHarness.store.DB.QueryRow(`SELECT trace_context FROM pa_jobs WHERE id = $1`, id).Scan(&s); err != nil {
		h.t.Fatal(err)
	}
	return s
}

func (h *runLoopHarness) clearTrace() {
	h.t.Helper()
	if _, err := h.convoHarness.store.DB.Exec(`UPDATE pa_jobs SET trace_context = ''`); err != nil {
		h.t.Fatal(err)
	}
}

// captureLog routes slog to a buffer for the test.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&syncWriter{mu: &mu, b: &buf}, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

type syncWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

// logRecords returns the decoded JSON log records whose msg is msg.
func logRecords(t *testing.T, all, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(all, "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if m["msg"] == msg {
			out = append(out, m)
		}
	}
	return out
}

// T1: fresh contexts differ and parse; the parser is strict.
func TestRunContext_NewAndParse(t *testing.T) {
	a, b := newRunContext(true), newRunContext(true)
	if a == b {
		t.Fatal("two fresh contexts are equal")
	}
	ca, ok := parseRunContext(a)
	if !ok || !ca.sampled || len(a) != traceParentLen {
		t.Fatalf("parse(%q) = %+v, %v", a, ca, ok)
	}
	if c, ok := parseRunContext(newRunContext(false)); !ok || c.sampled {
		t.Fatalf("unsampled context parsed as %+v, %v", c, ok)
	}
	const tid, sid = "0af7651916cd43dd8448eb211c80319c", "b7ad6b7169203331"
	if _, ok := parseRunContext("00-" + tid + "-" + sid + "-01"); !ok {
		t.Fatal("a valid context was refused")
	}
	for name, bad := range map[string]string{
		"empty":       "",
		"short":       "00-" + tid + "-" + sid + "-0",
		"long":        "00-" + tid + "-" + sid + "-011",
		"version":     "01-" + tid + "-" + sid + "-01",
		"upper":       "00-" + strings.ToUpper(tid) + "-" + sid + "-01",
		"zero trace":  "00-" + strings.Repeat("0", 32) + "-" + sid + "-01",
		"zero span":   "00-" + tid + "-" + strings.Repeat("0", 16) + "-01",
		"flags":       "00-" + tid + "-" + sid + "-03",
		"not hex":     "00-" + strings.Repeat("g", 32) + "-" + sid + "-01",
		"bad dash":    "00_" + tid + "-" + sid + "-01",
		"extra field": "00-" + tid + "-" + sid + "-01-x",
	} {
		if _, ok := parseRunContext(bad); ok {
			t.Fatalf("%s: %q accepted", name, bad)
		}
	}
}

func TestAttemptSpanID(t *testing.T) {
	c, _ := parseRunContext(newRunContext(true))
	a1, a1b, a2 := attemptSpanID(c.traceID, c.spanID, 1), attemptSpanID(c.traceID, c.spanID, 1), attemptSpanID(c.traceID, c.spanID, 2)
	if a1 != a1b {
		t.Fatal("not deterministic")
	}
	if a1 == a2 || a1 == c.spanID {
		t.Fatalf("attempt span ids collide: %x %x root %x", a1, a2, c.spanID)
	}
	if zero(a1[:]) || zero(a2[:]) {
		t.Fatal("zero attempt span id")
	}
}

// T2: the sampled flag follows the configuration.
func TestTracingConfig_Sampled(t *testing.T) {
	if (TracingConfig{}).sampled() || (TracingConfig{Ratio: 1}).sampled() {
		t.Fatal("tracing off must never sample")
	}
	if (TracingConfig{Enabled: true, Ratio: 0}).sampled() {
		t.Fatal("ratio 0 sampled")
	}
	if !(TracingConfig{Enabled: true, Ratio: 1}).sampled() {
		t.Fatal("ratio 1 not sampled")
	}
	draw := 0.4
	tc := TracingConfig{Enabled: true, Ratio: 0.5, Draw: func() float64 { return draw }}
	if !tc.sampled() {
		t.Fatal("draw below ratio not sampled")
	}
	draw = 0.6
	if tc.sampled() {
		t.Fatal("draw above ratio sampled")
	}
}

func TestRunLoop_StoredContextFlags(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg  TracingConfig
		want string
	}{
		"disabled":      {TracingConfig{}, "-00"},
		"enabled zero":  {TracingConfig{Enabled: true, Ratio: 0}, "-00"},
		"enabled one":   {TracingConfig{Enabled: true, Ratio: 1}, "-01"},
		"disabled full": {TracingConfig{Enabled: false, Ratio: 1}, "-00"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newRunLoopHarness(t, withTracing(tc.cfg))
			h.consent(aliceID)
			h.text(aliceID, "hello")
			c := h.mustClaim()
			stored := h.storedTrace(c.JobID)
			if _, ok := parseRunContext(stored); !ok || !strings.HasSuffix(stored, tc.want) {
				t.Fatalf("stored context %q, want flags %s", stored, tc.want)
			}
		})
	}
}

// T4: the claim carries the attempt-scoped parent, never the root.
func TestRunLoop_ClaimTraceParentIsAttemptScoped(t *testing.T) {
	h := newRunLoopHarness(t, withTracing(TracingConfig{Enabled: true, Ratio: 1}))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	root, ok := parseRunContext(h.storedTrace(c.JobID))
	if !ok {
		t.Fatal("no stored context")
	}
	got, ok := parseRunContext(c.TraceParent)
	if !ok {
		t.Fatalf("claim trace_parent %q does not parse", c.TraceParent)
	}
	if got.traceID != root.traceID || got.sampled != root.sampled {
		t.Fatalf("claim context %q is not in the job's trace", c.TraceParent)
	}
	if got.spanID == root.spanID || got.spanID != attemptSpanID(root.traceID, root.spanID, 1) {
		t.Fatalf("claim span id %x: root %x", got.spanID, root.spanID)
	}
	if strings.Contains(string(mustJSON(t, c)), h.storedTrace(c.JobID)) {
		t.Fatal("the stored root context reached the wire")
	}
	// A later attempt: same trace id, a different span id.
	if root.attemptParent(2) == c.TraceParent || !strings.Contains(root.attemptParent(2), root.TraceID()) {
		t.Fatal("attempt 2 must stay in the trace with its own span id")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// T3/AC6: a job from before the migration runs unchanged with no field.
func TestRunLoop_ClaimWithoutStoredContext(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	h.clearTrace()
	c := h.mustClaim()
	if c.TraceParent != "" {
		t.Fatalf("trace_parent = %q for a job with no context", c.TraceParent)
	}
	if strings.Contains(string(mustJSON(t, c)), "trace_parent") {
		t.Fatal("empty trace_parent is on the wire")
	}
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	obs.wantObserved(t, [2]string{"missing", "no_trace_context"})
}

// T5: inbound trace metadata changes nothing.
func TestRunLoop_ForgedTraceHeadersIgnored(t *testing.T) {
	h := newRunLoopHarness(t)
	h.consent(aliceID)
	h.text(aliceID, "hello")
	forged := "00-" + strings.Repeat("a", 32) + "-" + strings.Repeat("b", 16) + "-01"
	req := httptest.NewRequest(http.MethodPost, RouteClaim, nil)
	req.Header.Set("Authorization", "Bearer "+h.pool)
	req.Header.Set("traceparent", forged)
	req.Header.Set("tracestate", "x=y")
	req.Header.Set("baggage", "k=v")
	w := httptest.NewRecorder()
	mux := http.NewServeMux()
	h.loop.Mount(mux)
	mux.ServeHTTP(w, req)
	h.loop.WaitDeliveries()
	var c claimResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &c) != nil {
		t.Fatalf("claim: %d", w.Code)
	}
	stored := h.storedTrace(c.JobID)
	if strings.Contains(stored, "aaaaaaaa") || strings.Contains(c.TraceParent, "aaaaaaaa") || strings.Contains(c.TraceParent, "bbbbbbbb") {
		t.Fatalf("forged context reached the job: stored %q, claim %q", stored, c.TraceParent)
	}
	// A forged header on a turn does not change the stored context either.
	treq := httptest.NewRequest(http.MethodPost, RouteTurn, strings.NewReader(`{"context_tokens":10}`))
	treq.Header.Set("Authorization", "Bearer "+c.Token)
	treq.Header.Set("traceparent", forged)
	mux.ServeHTTP(httptest.NewRecorder(), treq)
	if got := h.storedTrace(c.JobID); got != stored {
		t.Fatalf("stored context changed: %q -> %q", stored, got)
	}
}

// T6 and AC7: a replied run is complete; the delivery phase is observed for
// the reply row only.
func TestRunLoop_CompleteObservationAndDelivery(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	h.now = h.now.Add(2 * time.Second)
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	obs.wantObserved(t, [2]string{"complete", "none"})
	obs.wantUnanswered(t)
	if got := obs.of(PhaseDelivery); len(got) != 1 {
		t.Fatalf("delivery observations = %v, want one", got)
	}
}

func TestRunLoop_ObserveDelivery(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	l := h.loop
	created := l.now().Add(-3 * time.Second)
	l.observeDelivery(jobs.OutboxItem{Kind: jobs.OutboxReply, JobID: 1, CreatedAt: created}, jobs.OutboxSent)
	obs.want(t, PhaseDelivery, 3*time.Second)
	// Nothing for: an unknown creation time, a retry, a notice, a
	// conversation-level row.
	l.observeDelivery(jobs.OutboxItem{Kind: jobs.OutboxReply, JobID: 1}, jobs.OutboxSent)
	l.observeDelivery(jobs.OutboxItem{Kind: jobs.OutboxReply, JobID: 1, CreatedAt: created}, jobs.OutboxPending)
	l.observeDelivery(jobs.OutboxItem{Kind: jobs.OutboxRunFailed, JobID: 1, CreatedAt: created}, jobs.OutboxSent)
	l.observeDelivery(jobs.OutboxItem{Kind: jobs.OutboxReply, CreatedAt: created}, jobs.OutboxSent)
	obs.want(t, PhaseDelivery, 3*time.Second)
}

// T6: a run this replica did not claim is partial, with no phases.
func TestRunLoop_TimerMissingObservation(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	h.loop.timer.fenced(c.JobID)
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	obs.wantObserved(t, [2]string{"partial", "timer_missing"})
	for _, p := range []string{PhaseModel, PhaseTool, PhaseRun, PhaseTotal} {
		obs.want(t, p)
	}
}

func TestClassifyObservation(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	ctx := newRunContext(false)
	for name, tc := range map[string]struct {
		known             bool
		trace             string
		created, claimed  time.Time
		wantC, wantReason string
	}{
		"complete":     {true, ctx, now.Add(-time.Second), now, "complete", "none"},
		"no trace":     {true, "", now.Add(-time.Second), now, "missing", "no_trace_context"},
		"bad trace":    {true, "junk", now.Add(-time.Second), now, "missing", "no_trace_context"},
		"no timer":     {false, ctx, time.Time{}, time.Time{}, "partial", "timer_missing"},
		"zero created": {true, ctx, time.Time{}, now, "partial", "unknown_created_at"},
		"created late": {true, ctx, now.Add(time.Second), now, "partial", "unknown_created_at"},
	} {
		c, r := classify(tc.known, tc.trace, tc.created, tc.claimed)
		if c != tc.wantC || r != tc.wantReason {
			t.Fatalf("%s: %s/%s, want %s/%s", name, c, r, tc.wantC, tc.wantReason)
		}
	}
}

// T7: a worker-reported failure is one unanswered observation; a fenced
// request records none.
func TestRunLoop_FailedRunIsUnanswered(t *testing.T) {
	obs := &obsRecorder{}
	logs := captureLog(t)
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	stored := h.storedTrace(c.JobID)
	h.now = h.now.Add(4 * time.Second)
	if w := h.post(RouteReply, c.Token, replyRequest{FailReason: string(jobs.FailureProviderServer)}); w.Code != http.StatusOK {
		t.Fatalf("fail: %d %s", w.Code, w.Body)
	}
	obs.wantUnanswered(t, UnansweredFailed)
	obs.wantObserved(t, [2]string{"complete", "none"})
	// The same report again is stale: nothing more is recorded.
	if w := h.post(RouteReply, c.Token, replyRequest{FailReason: string(jobs.FailureProviderServer)}); w.Code == http.StatusOK {
		t.Fatalf("stale failure accepted: %d", w.Code)
	}
	obs.wantUnanswered(t, UnansweredFailed)
	obs.wantObserved(t, [2]string{"complete", "none"})
	recs := logRecords(t, logs(), "pa run failed")
	if len(recs) != 1 || recs[0]["trace_id"] != traceIDOf(stored) || recs[0]["reason"] != string(jobs.FailureProviderServer) {
		t.Fatalf("failure log = %v, want trace_id %s", recs, traceIDOf(stored))
	}
}

func TestRunLoop_CancelledRunIsUnanswered(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	if _, err := h.convoHarness.store.DB.Exec(`UPDATE pa_conversations SET closed_at_ms = 1 WHERE principal = $1`, aliceID); err != nil {
		t.Fatal(err)
	}
	if w := h.post(RouteTurn, c.Token, turnRequest{ContextTokens: 100}); w.Code != http.StatusConflict {
		t.Fatalf("turn: %d", w.Code)
	}
	obs.wantUnanswered(t, UnansweredCancelled)
	obs.wantObserved(t, [2]string{"complete", "none"})
	// A later request of the dead attempt is fenced, not another
	// terminal observation.
	if w := h.post(RouteTurn, c.Token, turnRequest{ContextTokens: 100}); w.Code == http.StatusOK {
		t.Fatalf("turn after cancel: %d", w.Code)
	}
	obs.wantUnanswered(t, UnansweredCancelled)
	obs.wantObserved(t, [2]string{"complete", "none"})
}

func TestRunLoop_FencedStepRecordsNothing(t *testing.T) {
	obs := &obsRecorder{}
	h := newRunLoopHarness(t, withObs(obs))
	h.tools = []string{"tg/get_messages"}
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	job := h.paJob(c.Token)
	// The lease runs out: the step is refused as stale.
	h.now = h.now.Add(time.Hour)
	if _, err := h.loop.AdmitToolCall(context.Background(), job, "tg", "get_messages"); err == nil {
		t.Fatal("admission after the lease succeeded")
	}
	obs.wantUnanswered(t)
	obs.wantObserved(t)
	if n := h.loop.timer.timed(); n != 0 {
		t.Fatalf("fenced run still timed: %d", n)
	}
}

// AC13: a lease that expires is recorded once, by the claim whose update
// expired it.
func TestRunLoop_LeaseExpiredRecordedOnce(t *testing.T) {
	obs := &obsRecorder{}
	logs := captureLog(t)
	h := newRunLoopHarness(t, withObs(obs))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	stored := h.storedTrace(c.JobID)
	h.now = h.now.Add(time.Hour)
	if _, code := h.claim(); code != http.StatusNoContent {
		t.Fatalf("claim after expiry: %d", code)
	}
	obs.wantUnanswered(t, UnansweredLeaseExpired)
	obs.wantObserved(t, [2]string{"complete", "none"})
	if _, code := h.claim(); code != http.StatusNoContent {
		t.Fatalf("second claim: %d", code)
	}
	obs.wantUnanswered(t, UnansweredLeaseExpired)
	recs := logRecords(t, logs(), "pa run failed")
	if len(recs) != 1 || recs[0]["trace_id"] != traceIDOf(stored) {
		t.Fatalf("lease expiry log = %v", recs)
	}
}

// AC22 (the #1524 agy P3 finding): pa run timing carries trace_id.
func TestRunLoop_RunTimingLogHasTraceID(t *testing.T) {
	logs := captureLog(t)
	h := newRunLoopHarness(t, withObs(&obsRecorder{}))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	stored := h.storedTrace(c.JobID)
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	recs := logRecords(t, logs(), "pa run timing")
	if len(recs) != 1 {
		t.Fatalf("pa run timing records = %v", recs)
	}
	if recs[0]["trace_id"] != traceIDOf(stored) || recs[0]["trace_id"] == "" {
		t.Fatalf("trace_id = %v, want %s", recs[0]["trace_id"], traceIDOf(stored))
	}
	// Correlation keys only: no principal, chat or text.
	all := logs()
	for _, banned := range []string{"hello", "principal", "chat_id"} {
		for _, r := range logRecords(t, all, "pa run timing") {
			for k, v := range r {
				if strings.Contains(k, banned) || (k != "msg" && strings.Contains(strings.ToLower(toString(v)), banned)) {
					t.Fatalf("pa run timing carries %s: %v", banned, r)
				}
			}
		}
	}
}

func toString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// T8/AC17: the new label sets are closed and match the constants.
func TestPARunObservationLabels(t *testing.T) {
	if !slices.Equal(slices.Sorted(slices.Values([]string{UnansweredFailed, UnansweredCancelled, UnansweredLeaseExpired})),
		slices.Sorted(slices.Values(metrics.PARunUnansweredOutcomes))) {
		t.Fatalf("unanswered outcomes %v", metrics.PARunUnansweredOutcomes)
	}
	valid := [][2]string{
		{ObsComplete, ObsReasonNone}, {ObsPartial, ObsReasonTimerMissing},
		{ObsPartial, ObsReasonUnknownCreatedAt}, {ObsMissing, ObsReasonNoTraceContext},
	}
	if len(valid) != len(metrics.PARunObservations) {
		t.Fatalf("observation pairs %v, metrics %v", valid, metrics.PARunObservations)
	}
	for _, p := range valid {
		if !slices.Contains(metrics.PARunObservations, p) {
			t.Fatalf("pair %v not in the metric", p)
		}
	}
}

// T8: through the real registry, the label values of every new or extended
// family stay inside their closed sets, and no id, attempt or tool name is a
// label.
func TestRunLoop_MetricLabelsStayClosed(t *testing.T) {
	reg := metrics.New()
	h := newRunLoopHarness(t, func(c *RunLoopConfig, _ *runLoopHarness) { c.Phases = reg; c.Metrics = reg })
	h.tools = []string{"tg/get_messages"}
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	if _, err := h.loop.AdmitToolCall(context.Background(), h.paJob(c.Token), "tg", "get_messages"); err != nil {
		t.Fatal(err)
	}
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	h.text(aliceID, "again")
	c = h.mustClaim()
	if w := h.post(RouteReply, c.Token, replyRequest{FailReason: string(jobs.FailureToolError)}); w.Code != http.StatusOK {
		t.Fatalf("fail: %d", w.Code)
	}
	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]map[string][]string{
		"mctl_pa_run_phase_seconds":      {"phase": metrics.PARunPhases},
		"mctl_pa_run_unanswered_seconds": {"outcome": metrics.PARunUnansweredOutcomes},
	}
	seen := 0
	for _, mf := range mfs {
		name := mf.GetName()
		switch name {
		case "mctl_pa_run_phase_seconds", "mctl_pa_run_unanswered_seconds":
			for _, m := range mf.GetMetric() {
				seen++
				for _, l := range m.GetLabel() {
					if !slices.Contains(allowed[name][l.GetName()], l.GetValue()) {
						t.Fatalf("%s label %s=%q outside the closed set", name, l.GetName(), l.GetValue())
					}
				}
			}
		case "mctl_pa_run_observations_total":
			for _, m := range mf.GetMetric() {
				seen++
				var pair [2]string
				for _, l := range m.GetLabel() {
					switch l.GetName() {
					case "completeness":
						pair[0] = l.GetValue()
					case "reason":
						pair[1] = l.GetValue()
					default:
						t.Fatalf("%s has label %s", name, l.GetName())
					}
				}
				if !slices.Contains(metrics.PARunObservations, pair) {
					t.Fatalf("%s pair %v outside the closed set", name, pair)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no PA run series gathered")
	}
}

// AC28 / T16: a claim released terminally before its token was handed out
// is one unanswered observation, classified from the boundaries this
// request holds; the queue phase is not observed; a non-terminal release
// records nothing.
func TestRunLoop_UnissuedReleaseIsUnanswered(t *testing.T) {
	t.Run("claim failure cancels", func(t *testing.T) {
		obs := &obsRecorder{}
		h := newRunLoopHarness(t, withObs(obs))
		h.consent(aliceID)
		h.text(aliceID, "hello")
		if _, err := h.convoHarness.store.DB.Exec(`UPDATE pa_fragments SET sealed = $1`, []byte("garbage-not-a-sealed-fragment")); err != nil {
			t.Fatal(err)
		}
		h.now = h.now.Add(time.Second)
		if _, code := h.claim(); code == http.StatusOK {
			t.Fatalf("claim succeeded on an unreadable conversation")
		}
		obs.wantUnanswered(t, UnansweredCancelled)
		obs.wantObserved(t, [2]string{"complete", "none"})
		obs.want(t, PhaseQueue)
		if n := h.loop.timer.timed(); n != 0 {
			t.Fatalf("timed runs = %d", n)
		}
	})
	t.Run("mint failure at the claim-failure cap", func(t *testing.T) {
		obs := &obsRecorder{}
		h := newRunLoopHarness(t, withObs(obs), withMinter(failingMinter{}))
		h.consent(aliceID)
		h.text(aliceID, "hello")
		if _, err := h.convoHarness.store.DB.Exec(`UPDATE pa_jobs SET claim_failures = $1`, jobs.MaxClaimFailures); err != nil {
			t.Fatal(err)
		}
		h.now = h.now.Add(time.Second)
		if _, code := h.claim(); code == http.StatusOK {
			t.Fatal("claim succeeded with a failing signer")
		}
		obs.wantUnanswered(t, UnansweredFailed)
		obs.wantObserved(t, [2]string{"complete", "none"})
		obs.want(t, PhaseQueue)
	})
	t.Run("non-terminal mint failure records nothing", func(t *testing.T) {
		obs := &obsRecorder{}
		h := newRunLoopHarness(t, withObs(obs), withMinter(failingMinter{}))
		h.consent(aliceID)
		h.text(aliceID, "hello")
		h.now = h.now.Add(time.Second)
		if _, code := h.claim(); code == http.StatusOK {
			t.Fatal("claim succeeded with a failing signer")
		}
		obs.wantUnanswered(t)
		obs.wantObserved(t)
		obs.want(t, PhaseQueue)
	})
}

// traceReadSpy counts PAJobTraceContext reads, the delivery span's only
// extra store read.
type traceReadSpy struct {
	*db.Store
	reads *atomic.Int64
}

func (s traceReadSpy) PAJobTraceContext(ctx context.Context, id int64) (string, error) {
	s.reads.Add(1)
	return s.Store.PAJobTraceContext(ctx, id)
}

// T14 (AC14): with tracing off nothing reads the stored context for a span;
// with it on, a reply delivery does.
func TestSpans_DeliveryReadOnlyWhenEnabled(t *testing.T) {
	for name, tc := range map[string]struct {
		tracer trace.Tracer
		want   int64
	}{
		"off": {nil, 0},
		"on":  {telemetry.NewProvider(tracetest.NewInMemoryExporter()).Tracer("t"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			var reads atomic.Int64
			opts := []rlOption{withStore(func(s *db.Store) RunLoopStore { return traceReadSpy{Store: s, reads: &reads} }),
				withTracing(TracingConfig{Enabled: true, Ratio: 1})}
			if tc.tracer != nil {
				opts = append(opts, func(c *RunLoopConfig, _ *runLoopHarness) { c.Tracer = tc.tracer })
			}
			h := newRunLoopHarness(t, opts...)
			h.consent(aliceID)
			h.text(aliceID, "hello")
			c := h.mustClaim()
			if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
				t.Fatalf("reply: %d", w.Code)
			}
			h.loop.WaitDeliveries()
			if got := reads.Load(); got != tc.want {
				t.Fatalf("PAJobTraceContext reads = %d, want %d", got, tc.want)
			}
		})
	}
}

// T15 (AC19, AC30): the status codes, stop labels, job state and settled
// amount of a fixed request sequence are identical with the tracer nil, with
// a recorder, and with a recorder that drops everything.
func TestSpans_ControlBehaviourUnchanged(t *testing.T) {
	run := func(t *testing.T, tracer trace.Tracer) []string {
		var opts []rlOption
		if tracer != nil {
			opts = append(opts, func(c *RunLoopConfig, _ *runLoopHarness) {
				c.Tracer = tracer
				c.Tracing = TracingConfig{Enabled: true, Ratio: 1}
			})
		}
		h := newRunLoopHarness(t, opts...)
		var out []string
		note := func(label string, w *httptest.ResponseRecorder) {
			out = append(out, label+" "+strconv.Itoa(w.Code)+" "+stopOf(w))
		}
		h.consent(aliceID)
		h.text(aliceID, "hello")
		c := h.mustClaim()
		note("turn", h.post(RouteTurn, c.Token, turnRequest{ContextTokens: 10}))
		note("bad turn", h.post(RouteTurn, c.Token, turnRequest{ContextTokens: -1}))
		note("reply", h.post(RouteReply, c.Token, replyRequest{Text: "hi"}))
		note("stale reply", h.post(RouteReply, c.Token, replyRequest{Text: "again"}))
		js, us := h.jobStatus(c.JobID)
		out = append(out, "job "+js+" usage "+us)
		h.text(aliceID, "second")
		c2 := h.mustClaim()
		note("fail", h.post(RouteReply, c2.Token, replyRequest{FailReason: string(jobs.FailureProviderServer)}))
		note("stale turn", h.post(RouteTurn, c2.Token, turnRequest{ContextTokens: 10}))
		js, us = h.jobStatus(c2.JobID)
		out = append(out, "job2 "+js+" usage "+us)
		var settled float64
		_ = h.convoHarness.store.DB.QueryRow(`SELECT COALESCE(SUM(cost_usd),0) FROM pa_usage`).Scan(&settled)
		return append(out, "settled "+strconv.FormatFloat(settled, 'f', 4, 64))
	}
	var base []string
	t.Run("nil tracer", func(t *testing.T) { base = run(t, nil) })
	exp := tracetest.NewInMemoryExporter()
	t.Run("recorder", func(t *testing.T) {
		if got := run(t, telemetry.NewProvider(exp).Tracer("t")); !slices.Equal(got, base) {
			t.Fatalf("with a recorder:\n%v\nwant\n%v", got, base)
		}
		if len(exp.GetSpans()) == 0 {
			t.Fatal("the recorder run recorded nothing")
		}
	})
	t.Run("noop tracer", func(t *testing.T) {
		if got := run(t, noop.NewTracerProvider().Tracer("t")); !slices.Equal(got, base) {
			t.Fatalf("with a no-op tracer:\n%v\nwant\n%v", got, base)
		}
	})
}

// blockingTraceReader blocks PAJobTraceContext until its context ends.
type blockingTraceReader struct {
	*db.Store
	deadline *atomic.Bool
}

func (s blockingTraceReader) PAJobTraceContext(ctx context.Context, _ int64) (string, error) {
	_, has := ctx.Deadline()
	<-ctx.Done()
	s.deadline.Store(has)
	return "", ctx.Err()
}

// P2 (#1584 review): pa.delivery's context read is bounded. A store that
// never answers costs a delivery at most deliveryTraceReadTimeout, and the
// reply is still sent.
func TestSpans_DeliveryTraceReadBounded(t *testing.T) {
	var deadline atomic.Bool
	h := newRunLoopHarness(t,
		withStore(func(s *db.Store) RunLoopStore { return blockingTraceReader{Store: s, deadline: &deadline} }),
		withTracing(TracingConfig{Enabled: true, Ratio: 1}),
		func(c *RunLoopConfig, _ *runLoopHarness) {
			c.Tracer = telemetry.NewProvider(tracetest.NewInMemoryExporter()).Tracer("t")
		})
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
			t.Errorf("reply: %d", w.Code)
		}
		h.loop.WaitDeliveries()
	}()
	select {
	case <-done:
	case <-time.After(10 * deliveryTraceReadTimeout):
		t.Fatal("delivery waited on the trace context read")
	}
	if !deadline.Load() {
		t.Fatal("the trace context read had no deadline")
	}
	if got := h.sentTo(aliceID); len(got) == 0 {
		t.Fatal("reply not delivered")
	}
}

// P2 (#1584 review, parentage): a lease that expires ends pa.attempt and
// pa.job exactly once, with the fixed ids the stored context implies:
// pa.job is the stored root with no parent, pa.attempt is attemptSpanID(1)
// under it. A second claim that finds nothing records no further span.
func TestSpans_LeaseExpiryParentage(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	h := newRunLoopHarness(t, withTracing(TracingConfig{Enabled: true, Ratio: 1}),
		func(c *RunLoopConfig, _ *runLoopHarness) { c.Tracer = telemetry.NewProvider(exp).Tracer("t") })
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	tc, ok := parseRunContext(h.storedTrace(c.JobID))
	if !ok || !tc.sampled {
		t.Fatal("no sampled stored context")
	}
	h.now = h.now.Add(time.Hour)
	for i := 0; i < 2; i++ {
		if _, code := h.claim(); code != http.StatusNoContent {
			t.Fatalf("claim after expiry: %d", code)
		}
	}
	var job, att []tracetest.SpanStub
	seen := map[trace.SpanID]bool{}
	for _, s := range exp.GetSpans() {
		if s.SpanContext.TraceID() != trace.TraceID(tc.traceID) {
			t.Fatalf("%s in another trace", s.Name)
		}
		if seen[s.SpanContext.SpanID()] {
			t.Fatalf("duplicate span id %s (%s)", s.SpanContext.SpanID(), s.Name)
		}
		seen[s.SpanContext.SpanID()] = true
		switch s.Name {
		case SpanJob:
			job = append(job, s)
		case SpanAttempt:
			att = append(att, s)
		}
	}
	if len(job) != 1 || job[0].SpanContext.SpanID() != trace.SpanID(tc.spanID) || job[0].Parent.IsValid() {
		t.Fatalf("pa.job = %+v", job)
	}
	want := attemptSpanID(tc.traceID, tc.spanID, 1)
	if len(att) != 1 || att[0].SpanContext.SpanID() != trace.SpanID(want) || att[0].Parent.SpanID() != trace.SpanID(tc.spanID) {
		t.Fatalf("pa.attempt = %+v", att)
	}
}

// retryFragments fails Alice's fragment loads as a store fault while down
// is set: the claim is released for retry (ReleaseRetry), not counted.
type retryFragments struct {
	*db.Store
	down *atomic.Bool
}

func (a retryFragments) LoadPAFragments(ctx context.Context, p int64, c string, now time.Time) ([]convo.SealedFragment, error) {
	if a.down.Load() {
		return nil, storeFault
	}
	return a.Store.LoadPAFragments(ctx, p, c, now)
}

// P2 (#1584 review, parentage): a retried job is one trace. Each attempt
// has its own fixed id attemptSpanID(n) under the stored root, the released
// attempt ends as released and the second as replied, pa.job is written
// once, and no two spans share an id.
func TestSpans_RetryAndFencedParentage(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	var down atomic.Bool
	down.Store(true)
	h := newRunLoopHarness(t, withTracing(TracingConfig{Enabled: true, Ratio: 1}),
		withStore(func(s *db.Store) RunLoopStore { return retryFragments{Store: s, down: &down} }),
		func(c *RunLoopConfig, _ *runLoopHarness) { c.Tracer = telemetry.NewProvider(exp).Tracer("t") })
	h.tools = []string{"tg/get_messages"}
	h.consent(aliceID)
	h.text(aliceID, "hello")
	if _, code := h.claim(); code != http.StatusServiceUnavailable {
		t.Fatalf("first claim: %d", code)
	}
	down.Store(false)
	h.now = h.now.Add(time.Hour)
	c := h.mustClaim()
	if c.Attempt < 2 {
		t.Fatalf("second claim is attempt %d", c.Attempt)
	}
	tc, ok := parseRunContext(h.storedTrace(c.JobID))
	if !ok || !tc.sampled {
		t.Fatal("no sampled stored context")
	}
	if w := h.post(RouteReply, c.Token, replyRequest{Text: "hi"}); w.Code != http.StatusOK {
		t.Fatalf("reply: %d", w.Code)
	}
	h.loop.WaitDeliveries()

	seen := map[trace.SpanID]string{}
	attempts := map[trace.SpanID]string{}
	jobs := 0
	for _, s := range exp.GetSpans() {
		if s.SpanContext.TraceID() != trace.TraceID(tc.traceID) {
			t.Fatalf("%s in another trace", s.Name)
		}
		if prev, dup := seen[s.SpanContext.SpanID()]; dup {
			t.Fatalf("%s and %s share span id %s", prev, s.Name, s.SpanContext.SpanID())
		}
		seen[s.SpanContext.SpanID()] = s.Name
		switch s.Name {
		case SpanJob:
			jobs++
			if s.SpanContext.SpanID() != trace.SpanID(tc.spanID) || s.Parent.IsValid() {
				t.Fatalf("pa.job id %s parent %s", s.SpanContext.SpanID(), s.Parent.SpanID())
			}
		case SpanAttempt:
			if s.Parent.SpanID() != trace.SpanID(tc.spanID) {
				t.Fatalf("pa.attempt parent %s, want the root", s.Parent.SpanID())
			}
			for _, kv := range s.Attributes {
				if kv.Key == AttrResult || kv.Key == AttrOutcome {
					attempts[s.SpanContext.SpanID()] = kv.Value.Emit()
				}
			}
		}
	}
	if jobs != 1 {
		t.Fatalf("pa.job spans = %d", jobs)
	}
	first, second := trace.SpanID(attemptSpanID(tc.traceID, tc.spanID, c.Attempt-1)), trace.SpanID(attemptSpanID(tc.traceID, tc.spanID, c.Attempt))
	if attempts[first] != ResultReleased || attempts[second] != "replied" || len(attempts) != 2 {
		t.Fatalf("attempts = %v, want %s released and %s replied", attempts, first, second)
	}
}

// P2 (#1584 review, parentage): a step refused as stale after the lease ran
// out is one pa.tool.dispatch span, fenced, under its own attempt.
func TestSpans_FencedStepParentage(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	h := newRunLoopHarness(t, withTracing(TracingConfig{Enabled: true, Ratio: 1}),
		func(c *RunLoopConfig, _ *runLoopHarness) { c.Tracer = telemetry.NewProvider(exp).Tracer("t") })
	h.tools = []string{"tg/get_messages"}
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	tc, ok := parseRunContext(h.storedTrace(c.JobID))
	if !ok || !tc.sampled {
		t.Fatal("no sampled stored context")
	}
	h.now = h.now.Add(time.Hour)
	if _, err := h.loop.AdmitToolCall(context.Background(), h.paJob(c.Token), "tg", "get_messages"); err == nil {
		t.Fatal("admission after the lease succeeded")
	}
	var tools []tracetest.SpanStub
	for _, s := range exp.GetSpans() {
		if s.Name == SpanTool {
			tools = append(tools, s)
		}
	}
	want := trace.SpanID(attemptSpanID(tc.traceID, tc.spanID, c.Attempt))
	if len(tools) != 1 || tools[0].Parent.SpanID() != want {
		t.Fatalf("tool spans = %+v, want one under %s", tools, want)
	}
	var res string
	for _, kv := range tools[0].Attributes {
		if kv.Key == AttrResult {
			res = kv.Value.Emit()
		}
	}
	if res != ResultFenced {
		t.Fatalf("fenced step result = %q", res)
	}
}
