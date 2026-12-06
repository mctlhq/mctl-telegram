package pa_test

// spans_test.go: the PA trace spans (Phase B of #1566) over the real run
// loop, connector dispatcher and agent worker. The recorder is an in-memory
// exporter behind the PA sampler and id generator.

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/mctlhq/mctl-telegram/internal/agentworker"
	"github.com/mctlhq/mctl-telegram/internal/pa"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

type spanRig struct {
	mu       sync.Mutex
	leaks    []string
	requests int
	e        *dispatchEnv
	exp      *tracetest.InMemoryExporter
	srv      *httptest.Server
	w        *agentworker.PAWorker
}

func newSpanRig(t *testing.T, ratio float64, m agentworker.PAModel) *spanRig {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp := telemetry.NewProvider(exp)
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	tr := tp.Tracer("test")
	e := newDispatchEnv(t, sqliteStore(t), pa.WithTracer(tr, ratio))
	e.h.WireAfterCommit()
	mux := http.NewServeMux()
	e.h.Loop().Mount(mux)
	e.d.Mount(mux)
	rig := &spanRig{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rig.inspect(req)
		mux.ServeHTTP(w, req)
	}))
	t.Cleanup(srv.Close)
	w := &agentworker.PAWorker{
		BaseURL: srv.URL, PoolToken: e.h.PoolToken(), HTTP: srv.Client(), Model: m, Tracer: tr,
		Prices: agentworker.Prices{InputUSDPerMTok: 1, OutputUSDPerMTok: 1}, Now: e.h.Now,
	}
	rig.e, rig.exp, rig.srv, rig.w = e, exp, srv, w
	return rig
}

// drain ends a test that stopped a worker loop: it closes the server, which
// waits for the handlers still running, and then waits for deliveries. A
// cancelled loop abandons its requests, so a handler may still be on its way
// to starting a delivery, and a WaitGroup may not be waited on while the
// first Add to it can still happen (#1638). The race report for that names
// misleading frames; the address is the WaitGroup's.
func (r *spanRig) drain() {
	r.srv.Close()
	r.e.h.Loop().WaitDeliveries()
}

// inspect records what a worker request to the server carries (AC20): no
// trace header, and no body naming a trace.
func (r *spanRig) inspect(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range []string{"Traceparent", "Tracestate", "Baggage"} {
		if req.Header.Get(h) != "" {
			r.leaks = append(r.leaks, req.Method+" "+req.URL.Path+" carries "+h)
		}
	}
	r.requests++
}

func toolCallResult() *agentworker.ChatResult {
	return &agentworker.ChatResult{
		Message:       agentworker.ChatMessage{Role: "assistant", ToolCalls: []agentworker.ToolCall{{ID: "c1", Name: "tg__list_dialogs", Arguments: "{}"}}},
		Usage:         agentworker.ChatUsage{PromptTokens: 10, CompletionTokens: 1},
		UsageReported: true,
	}
}

func answerResult(text string) *agentworker.ChatResult {
	return &agentworker.ChatResult{
		Message:       agentworker.ChatMessage{Role: "assistant", Content: text},
		Usage:         agentworker.ChatUsage{PromptTokens: 10, CompletionTokens: 1},
		UsageReported: true,
	}
}

func (r *spanRig) runOne(t *testing.T, text string) (job int64) {
	t.Helper()
	r.e.h.Text(alice, text)
	c, err := r.w.Claim(context.Background())
	if err != nil || c == nil {
		t.Fatalf("claim = %v, %v", c, err)
	}
	if out, err := r.w.Run(context.Background(), c); err != nil || out != agentworker.PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	return c.JobID
}

func byName(spans tracetest.SpanStubs) map[string][]tracetest.SpanStub {
	out := map[string][]tracetest.SpanStub{}
	for _, s := range spans {
		out[s.Name] = append(out[s.Name], s)
	}
	return out
}

// T11 (AC26, AC15): a run with a tool is one trace with the designed tree.
func TestSpans_RunWithToolTree(t *testing.T) {
	m := &toolLoopModel{results: []*agentworker.ChatResult{toolCallResult(), answerResult("Bob wrote to you.")}}
	r := newSpanRig(t, 1, m)
	r.e.h.Consent(alice)
	job := r.runOne(t, "who wrote to me?")
	r.e.h.Loop().WaitDeliveries()

	traceID, root, sampled, ok := r.e.h.StoredRunContext(job)
	if !ok || !sampled {
		t.Fatal("job has no sampled stored context")
	}
	spans := r.exp.GetSpans()
	uniqueSpanIDs(t, spans)
	names := byName(spans)
	for _, n := range []string{"pa.update", "pa.queue", "pa.attempt", "pa.turn", "pa.tool.dispatch", "pa.mcp.call", "pa.reply", "pa.job", "pa.delivery",
		"pa.worker.model_call", "pa.worker.tool_call", "pa.worker.reply_post"} {
		if len(names[n]) == 0 {
			t.Errorf("no %s span; got %v", n, spanNames(spans))
		}
	}
	for _, s := range spans {
		if s.SpanContext.TraceID() != traceID {
			t.Fatalf("%s is in trace %s, want %s", s.Name, s.SpanContext.TraceID(), hex.EncodeToString(traceID[:]))
		}
	}
	if len(names["pa.job"]) != 1 {
		t.Fatalf("pa.job spans = %d, want exactly one", len(names["pa.job"]))
	}
	jobSpan := names["pa.job"][0]
	if jobSpan.SpanContext.SpanID() != root || jobSpan.Parent.IsValid() {
		t.Fatalf("pa.job id %s parent %v, want root %x and no parent", jobSpan.SpanContext.SpanID(), jobSpan.Parent.SpanID(), root)
	}
	att := names["pa.attempt"]
	if len(att) != 1 || att[0].SpanContext.SpanID() != pa.AttemptSpanIDOf(traceID, root, 1) || att[0].Parent.SpanID() != root {
		t.Fatalf("pa.attempt = %+v", att)
	}
	attID := att[0].SpanContext.SpanID()
	for _, n := range []string{"pa.update", "pa.queue", "pa.delivery"} {
		if names[n][0].Parent.SpanID() != root {
			t.Errorf("%s parent = %s, want the job root", n, names[n][0].Parent.SpanID())
		}
	}
	for _, n := range []string{"pa.turn", "pa.tool.dispatch", "pa.reply", "pa.worker.model_call", "pa.worker.tool_call", "pa.worker.reply_post"} {
		for _, s := range names[n] {
			if s.Parent.SpanID() != attID {
				t.Errorf("%s parent = %s, want the attempt", n, s.Parent.SpanID())
			}
		}
	}
	if got, want := len(names["pa.turn"]), 2; got != want {
		t.Errorf("pa.turn spans = %d, want %d", got, want)
	}
	if mc := names["pa.mcp.call"]; len(mc) != 1 || mc[0].Parent.SpanID() != names["pa.tool.dispatch"][0].SpanContext.SpanID() {
		t.Errorf("pa.mcp.call is not under pa.tool.dispatch: %+v", mc)
	}
	assertRedacted(t, spans, "who wrote to me?", "Bob wrote to you.", "acct-alice")
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.requests == 0 || len(r.leaks) != 0 {
		t.Fatalf("worker requests = %d, trace headers sent: %v", r.requests, r.leaks)
	}
}

func spanNames(spans tracetest.SpanStubs) []string {
	var out []string
	for _, s := range spans {
		out = append(out, s.Name)
	}
	return out
}

// T13 (AC16): every attribute key is in the allowlist, every string value
// is a closed label, no span has an event or a status description, and no
// fixture text or id appears anywhere.
func assertRedacted(t *testing.T, spans tracetest.SpanStubs, secrets ...string) {
	t.Helper()
	keys := pa.RunAttrKeys()
	keys = append(keys, "mctl.pa.result")
	for _, s := range spans {
		if len(s.Events) != 0 || s.Status.Description != "" {
			t.Errorf("%s has events %v or a status description %q", s.Name, s.Events, s.Status.Description)
		}
		for _, kv := range s.Attributes {
			if !slices.Contains(keys, string(kv.Key)) {
				t.Errorf("%s carries key %s outside the allowlist", s.Name, kv.Key)
			}
			v := kv.Value.Emit()
			for _, secret := range secrets {
				if strings.Contains(v, secret) {
					t.Errorf("%s attribute %s leaks %q", s.Name, kv.Key, secret)
				}
			}
			if kv.Value.Type().String() == "STRING" && len(v) > 24 {
				t.Errorf("%s attribute %s = %q is not a closed label", s.Name, kv.Key, v)
			}
		}
		for _, id := range []string{"555", "556"} {
			for _, kv := range s.Attributes {
				if string(kv.Key) != "mctl.pa.job_id" && strings.Contains(kv.Value.Emit(), id) && kv.Value.Type().String() == "STRING" {
					t.Errorf("%s attribute %s carries a principal id", s.Name, kv.Key)
				}
			}
		}
	}
}

// T11: a run with no tool, and a job whose context is unsampled or absent.
func TestSpans_NoToolAndUnsampled(t *testing.T) {
	t.Run("no tool", func(t *testing.T) {
		r := newSpanRig(t, 1, &toolLoopModel{results: []*agentworker.ChatResult{answerResult("hi")}})
		r.e.h.Consent(alice)
		r.runOne(t, "hello")
		r.e.h.Loop().WaitDeliveries()
		names := byName(r.exp.GetSpans())
		if len(names["pa.job"]) != 1 || len(names["pa.tool.dispatch"]) != 0 || len(names["pa.mcp.call"]) != 0 || len(names["pa.turn"]) != 1 {
			t.Fatalf("spans = %v", spanNames(r.exp.GetSpans()))
		}
	})
	t.Run("flag 00 records nothing", func(t *testing.T) {
		r := newSpanRig(t, 0, &toolLoopModel{results: []*agentworker.ChatResult{answerResult("hi")}})
		r.e.h.Consent(alice)
		job := r.runOne(t, "hello")
		r.e.h.Loop().WaitDeliveries()
		if _, _, sampled, ok := r.e.h.StoredRunContext(job); !ok || sampled {
			t.Fatalf("stored context ok=%v sampled=%v, want a stored unsampled one", ok, sampled)
		}
		if got := r.exp.GetSpans(); len(got) != 0 {
			t.Fatalf("recorded %v for an unsampled job", spanNames(got))
		}
	})
	t.Run("empty context records nothing", func(t *testing.T) {
		r := newSpanRig(t, 1, &toolLoopModel{results: []*agentworker.ChatResult{answerResult("hi")}})
		r.e.h.Consent(alice)
		r.e.h.Text(alice, "hello")
		r.e.h.ClearTraceContexts()
		c, err := r.w.Claim(context.Background())
		if err != nil || c == nil || c.TraceParent != "" {
			t.Fatalf("claim = %+v, %v", c, err)
		}
		if out, err := r.w.Run(context.Background(), c); err != nil || out != agentworker.PAReplied {
			t.Fatalf("run = %s, %v", out, err)
		}
		r.e.h.Loop().WaitDeliveries()
		// The update was queued with a context before the test emptied it;
		// from the claim on the job has none, so nothing else is recorded.
		for _, s := range r.exp.GetSpans() {
			if s.Name != "pa.update" {
				t.Fatalf("recorded %v for a pre-migration job", spanNames(r.exp.GetSpans()))
			}
		}
	})
}

// T11: a failed run ends pa.attempt and pa.job once, as failed.
func TestSpans_FailedRun(t *testing.T) {
	r := newSpanRig(t, 1, &failingPAModel{})
	r.e.h.Consent(alice)
	r.e.h.Text(alice, "hello")
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); _ = r.w.Loop(ctx) }()
	deadline := time.Now().Add(20 * time.Second)
	for len(byName(r.exp.GetSpans())["pa.job"]) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wg.Wait()
	r.drain()
	names := byName(r.exp.GetSpans())
	if len(names["pa.job"]) != 1 || len(names["pa.attempt"]) != 1 {
		t.Fatalf("spans = %v", spanNames(r.exp.GetSpans()))
	}
	for _, s := range []tracetest.SpanStub{names["pa.job"][0], names["pa.attempt"][0]} {
		if s.Status.Code.String() != "Error" {
			t.Errorf("%s status = %v, want Error", s.Name, s.Status)
		}
		found := false
		for _, kv := range s.Attributes {
			if kv.Key == "mctl.pa.outcome" && kv.Value.Emit() == "failed" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s has no outcome=failed: %v", s.Name, s.Attributes)
		}
	}
	assertRedacted(t, r.exp.GetSpans(), "hello")
}

type failingPAModel struct{}

func (failingPAModel) ChatPA(context.Context, []agentworker.ChatMessage, []agentworker.PAModelTool) (*agentworker.ChatResult, error) {
	return nil, &agentworker.ProviderError{Status: http.StatusBadRequest}
}

// T12 (AC21): two jobs run at once through one worker; no worker span
// carries the other job's trace id or an empty parent.
func TestSpans_ConcurrentWorkerIsolation(t *testing.T) {
	m := &toolLoopModel{results: []*agentworker.ChatResult{answerResult("ok")}}
	r := newSpanRig(t, 1, m)
	r.w.Concurrency = 2
	r.e.h.Consent(alice)
	r.e.h.Consent(bob)
	r.e.h.Text(alice, "hello from the first")
	r.e.h.Text(bob, "hello from the second")
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); _ = r.w.Loop(ctx) }()
	deadline := time.Now().Add(20 * time.Second)
	for r.e.h.Count(`SELECT COUNT(*) FROM pa_jobs WHERE status = 'done'`) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wg.Wait()
	r.drain()
	spans := r.exp.GetSpans()
	jobs := byName(spans)["pa.job"]
	if len(jobs) != 2 || jobs[0].SpanContext.TraceID() == jobs[1].SpanContext.TraceID() {
		t.Fatalf("pa.job spans = %d (want two distinct traces)", len(jobs))
	}
	attempts := map[[16]byte]map[[8]byte]bool{}
	for _, a := range byName(spans)["pa.attempt"] {
		tid := a.SpanContext.TraceID()
		if attempts[tid] == nil {
			attempts[tid] = map[[8]byte]bool{}
		}
		attempts[tid][a.SpanContext.SpanID()] = true
	}
	workers := 0
	for _, s := range spans {
		if !strings.HasPrefix(s.Name, "pa.worker.") {
			continue
		}
		workers++
		if !s.Parent.IsValid() || !attempts[s.SpanContext.TraceID()][s.Parent.SpanID()] {
			t.Errorf("%s (trace %s) has parent %s outside its own job's attempt", s.Name, s.SpanContext.TraceID(), s.Parent.SpanID())
		}
	}
	if workers < 4 {
		t.Fatalf("worker spans = %d, want a model_call and reply_post per job", workers)
	}
}

func attrOf(s tracetest.SpanStub, key string) string {
	for _, kv := range s.Attributes {
		if string(kv.Key) == key {
			return kv.Value.Emit()
		}
	}
	return ""
}

// uniqueSpanIDs fails when two spans of one trace share a span id.
func uniqueSpanIDs(t *testing.T, spans tracetest.SpanStubs) {
	t.Helper()
	seen := map[[24]byte]string{}
	for _, s := range spans {
		var k [24]byte
		tid, sid := s.SpanContext.TraceID(), s.SpanContext.SpanID()
		copy(k[:16], tid[:])
		copy(k[16:], sid[:])
		if prev, ok := seen[k]; ok {
			t.Fatalf("%s and %s share span id %s", prev, s.Name, sid)
		}
		seen[k] = s.Name
	}
}

// P3 (#1584 review): pa.tool.dispatch ends with what the call did, not with
// the post-call liveness check. A failed or tool-error call is an errored
// dispatch span with that result; two calls in one run are two sibling
// dispatch spans with distinct ids, each with its own pa.mcp.call.
func TestSpans_ToolDispatchResultIsTheCall(t *testing.T) {
	// A call that fails outright (sent, outcome unknown) stops the run, so
	// that case makes one call; the others make two.
	for name, tc := range map[string]struct {
		set   func(*fakeMCP)
		want  string
		calls int
	}{
		"ok":         {func(*fakeMCP) {}, pa.ResultOK, 2},
		"call error": {func(f *fakeMCP) { f.callErr = errors.New("injected") }, pa.ResultError, 1},
		"tool error": {func(f *fakeMCP) { f.out = []byte(`{"isError":true,"content":[]}`) }, pa.ResultError, 2},
	} {
		t.Run(name, func(t *testing.T) {
			m := &toolLoopModel{results: []*agentworker.ChatResult{toolCallResult(), toolCallResult(), answerResult("done")}}
			r := newSpanRig(t, 1, m)
			r.e.h.Consent(alice)
			r.e.tg.mu.Lock()
			tc.set(r.e.tg)
			r.e.tg.mu.Unlock()
			r.e.h.Text(alice, "who wrote to me?")
			c, err := r.w.Claim(context.Background())
			if err != nil || c == nil {
				t.Fatalf("claim = %v, %v", c, err)
			}
			_, _ = r.w.Run(context.Background(), c)
			r.e.h.Loop().WaitDeliveries()
			spans := r.exp.GetSpans()
			uniqueSpanIDs(t, spans)
			names := byName(spans)
			disp, calls := names[pa.SpanTool], names[pa.SpanMCPCall]
			if len(disp) != tc.calls || len(calls) != tc.calls {
				t.Fatalf("dispatch spans = %d, mcp spans = %d, want %d each", len(disp), len(calls), tc.calls)
			}
			parents := map[[8]byte]bool{}
			for _, d := range disp {
				if got := attrOf(d, pa.AttrResult); got != tc.want {
					t.Errorf("dispatch result = %q, want %q", got, tc.want)
				}
				if errored := d.Status.Code == codes.Error; errored != (tc.want != pa.ResultOK) {
					t.Errorf("dispatch status = %v for result %q", d.Status.Code, tc.want)
				}
				parents[d.SpanContext.SpanID()] = true
			}
			for _, c := range calls {
				if !parents[c.Parent.SpanID()] {
					t.Errorf("pa.mcp.call parent %s is not a dispatch span", c.Parent.SpanID())
				}
				delete(parents, c.Parent.SpanID())
			}
		})
	}
}

// ctxModel reports whether a model call's context carries any span: the
// worker keeps the PA parent out of the job's context (#1584 review, P1).
type ctxModel struct {
	*toolLoopModel
	sawSpan atomic.Bool
}

func (m *ctxModel) ChatPA(ctx context.Context, msgs []agentworker.ChatMessage, tools []agentworker.PAModelTool) (*agentworker.ChatResult, error) {
	if trace.SpanContextFromContext(ctx).IsValid() || trace.SpanFromContext(ctx).IsRecording() {
		m.sawSpan.Store(true)
	}
	return m.toolLoopModel.ChatPA(ctx, msgs, tools)
}

// P1 (#1584 review): with recording enabled on both sides, no span,
// recording or not, is in the context the worker hands its model and tool
// calls, nor in the one the server's connector calls the MCP server with, so nothing there (an audit label,
// an HTTP client's instrumentation) can write to or propagate a PA span;
// the worker's own spans are still parented under the attempt.
func TestSpans_WorkerJobContextCarriesNoSpan(t *testing.T) {
	m := &ctxModel{toolLoopModel: &toolLoopModel{results: []*agentworker.ChatResult{toolCallResult(), answerResult("ok")}}}
	r := newSpanRig(t, 1, m)
	r.e.h.Consent(alice)
	r.runOne(t, "hello")
	if m.sawSpan.Load() {
		t.Fatal("the model call's context carries a span")
	}
	if r.e.tg.spanSeen.Load() {
		t.Fatal("the connector's downstream call context carries a span")
	}
	if len(r.e.tg.calls) == 0 {
		t.Fatal("no downstream call was made")
	}
	if len(byName(r.exp.GetSpans())["pa.worker.model_call"]) == 0 {
		t.Fatal("no worker span recorded")
	}
}
