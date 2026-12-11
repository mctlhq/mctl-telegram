package agentworker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

const paUsageTestModel = "test-org/Model-A"

type usageRecorder struct {
	mu       sync.Mutex
	attempts []string
	tokens   map[string]int64
	cost     map[string]float64
	runs     []string
}

func newUsageRecorder() *usageRecorder {
	return &usageRecorder{tokens: map[string]int64{}, cost: map[string]float64{}}
}

func (r *usageRecorder) ObservePAWorkerAttempt(model, returned, outcome, usage string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts = append(r.attempts, strings.Join([]string{model, returned, outcome, usage}, "/"))
}

func (r *usageRecorder) AddPAWorkerTokens(_, kind string, n int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens[kind] += n
}

func (r *usageRecorder) AddPAWorkerEstimatedCost(_, basis string, usd float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cost[basis] += usd
}

func (r *usageRecorder) CountPAWorkerRunUsage(coverage, outcome string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs = append(r.runs, coverage+"/"+outcome)
}

func withModel(r *ChatResult, returned string) *ChatResult {
	r.ReturnedModel = returned
	return r
}

func attrMap(a []any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(a); i += 2 {
		m[a[i].(string)] = a[i+1]
	}
	return m
}

func newUsageWorker(srv *httptest.Server, m PAModel) (*PAWorker, *usageRecorder) {
	w := newTestPAWorker(srv, m)
	w.ModelName = paUsageTestModel
	rec := newUsageRecorder()
	w.Usage = rec
	return w, rec
}

func replyUsage(t *testing.T, f *paFake) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) == 0 {
		t.Fatal("no reply")
	}
	u, _ := f.replies[len(f.replies)-1]["usage"].(map[string]any)
	return u
}

// TestPAUsageLabelsMatchMetrics: the worker's constants are the closed
// label sets of the usage metrics.
func TestPAUsageLabelsMatchMetrics(t *testing.T) {
	same := func(name string, got, want []string) {
		t.Helper()
		if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
			t.Fatalf("%s: %v, metrics %v", name, got, want)
		}
	}
	same("outcomes", []string{PAAttemptOK, PAAttemptError, PAAttemptTimeout, PAAttemptCancelled, PAAttemptRateLimited, PAAttemptServerError}, metrics.PAWorkerAttemptOutcomes)
	same("returned", []string{PAReturnedSame, PAReturnedDifferent, PAReturnedAbsent}, metrics.PAWorkerReturnedClasses)
	same("usage", []string{PAUsageReported, PAUsageUnreported}, metrics.PAWorkerUsagePresence)
	same("kinds", []string{PATokenInput, PATokenOutput, PATokenCached, PATokenReasoning}, metrics.PAWorkerTokenKinds)
	same("coverage", []string{PACoverageComplete, PACoveragePartial, PACoverageMissing}, metrics.PAUsageCoverages)
	same("cost basis", []string{PACostEstimated, PACostSubscription, PACostUnknown}, metrics.PAWorkerCostBases)
	same("run outcomes", []string{string(PAReplied), string(PAStopped), string(PAAbandoned)}, metrics.PAWorkerRunOutcomes)
}

// T1: one call with usage and the configured model.
func TestPAUsage_NormalUsage(t *testing.T) {
	f, srv := newPAFake(t)
	r := withModel(answer("Hi Alice.", 1000, 500), paUsageTestModel)
	w, rec := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{r}})
	ctx, _ := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	if want := []string{paUsageTestModel + "/same/ok/reported"}; !slices.Equal(rec.attempts, want) {
		t.Fatalf("attempts = %v", rec.attempts)
	}
	u := replyUsage(t, f)
	if u["coverage"] != "complete" || u["cost_basis"] != "estimated" || u["price_source"] != "env" ||
		u["returned_model_class"] != "same" || u["input_tokens"] != float64(1000) || u["output_tokens"] != float64(500) ||
		u["attempts"] != float64(1) || u["reported_calls"] != float64(1) || u["model"] != paUsageTestModel {
		t.Fatalf("usage = %v", u)
	}
	if got := f.replies[0]["cost_usd"]; got != w.Prices.Cost(r.Usage) {
		t.Fatalf("cost_usd = %v", got)
	}
}

// T2: missing usage is unknown, never zero.
func TestPAUsage_MissingUsage(t *testing.T) {
	f, srv := newPAFake(t)
	r := withModel(answer("Hi.", 0, 0), paUsageTestModel)
	w, rec := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{r}})
	ctx, run := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	if v, ok := f.replies[0]["cost_usd"]; ok && v != nil {
		t.Fatalf("cost_usd = %v, want none", v)
	}
	u := replyUsage(t, f)
	if u["coverage"] != "missing" || u["cost_basis"] != "unknown" || u["input_tokens"] != nil || u["output_tokens"] != nil {
		t.Fatalf("usage = %v", u)
	}
	if len(rec.tokens) != 0 || len(rec.cost) != 0 {
		t.Fatalf("tokens %v, cost %v recorded for unreported usage", rec.tokens, rec.cost)
	}
	a := attrMap(run.attrs(w))
	for _, k := range []string{"input_tokens", "output_tokens", "est_cost_usd", "cached_tokens", "reasoning_tokens"} {
		if _, ok := a[k]; ok {
			t.Fatalf("log field %s present for missing usage: %v", k, a)
		}
	}
	if a["usage_coverage"] != "missing" || a["cost_basis"] != "unknown" {
		t.Fatalf("attrs = %v", a)
	}
	if !strings.HasSuffix(rec.attempts[0], "/ok/unreported") {
		t.Fatalf("attempts = %v", rec.attempts)
	}
}

// T3: a different or absent returned model.
func TestPAUsage_ReturnedModelClass(t *testing.T) {
	for _, tc := range []struct{ returned, class string }{
		{"test-org/Model-A-2026", "different"},
		{"", "absent"},
		{paUsageTestModel, "same"},
	} {
		t.Run(tc.class, func(t *testing.T) {
			f, srv := newPAFake(t)
			w, _ := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{withModel(answer("Hi.", 10, 5), tc.returned)}})
			ctx, run := withPAUsageRun(context.Background())
			if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
				t.Fatalf("run = %s, %v", out, err)
			}
			if u := replyUsage(t, f); u["returned_model_class"] != tc.class {
				t.Fatalf("usage = %v", u)
			}
			a := attrMap(run.attrs(w))
			if tc.returned == "" {
				if _, ok := a["returned_model"]; ok {
					t.Fatalf("returned_model present when absent: %v", a)
				}
			} else if a["returned_model"] != tc.returned {
				t.Fatalf("attrs = %v", a)
			}
		})
	}
}

// With no configured model nothing is compared: a returned model is classed
// absent, and is still logged.
func TestPAUsage_NoConfiguredModelIsAbsent(t *testing.T) {
	const returned = "test-org/Model-A-2026"
	f, srv := newPAFake(t)
	w, rec := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{withModel(answer("Hi.", 10, 5), returned)}})
	w.ModelName = ""
	ctx, run := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	if want := []string{"/absent/ok/reported"}; !slices.Equal(rec.attempts, want) {
		t.Errorf("attempts = %v, want %v", rec.attempts, want)
	}
	if u := replyUsage(t, f); u["returned_model_class"] != "absent" {
		t.Errorf("usage = %v", u)
	}
	if a := attrMap(run.attrs(w)); a["returned_model"] != returned {
		t.Errorf("attrs = %v", a)
	}
}

// T4: a retried 5xx attempt leaves coverage partial and cost_usd as before.
func TestPAUsage_RetryIsPartialAndCostUnchanged(t *testing.T) {
	f, srv := newPAFake(t)
	r := withModel(answer("Hi.", 1000, 500), paUsageTestModel)
	m := &paScriptModel{f: f, results: []*ChatResult{r}, errs: []error{&ProviderError{Status: 503, RetryAfter: time.Millisecond}}}
	w, rec := newUsageWorker(srv, m)
	ctx, run := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	u := replyUsage(t, f)
	if u["attempts"] != float64(2) || u["reported_calls"] != float64(1) || u["coverage"] != "partial" || u["input_tokens"] != nil {
		t.Fatalf("usage = %v", u)
	}
	if got := f.replies[0]["cost_usd"]; got != w.Prices.Cost(r.Usage) {
		t.Fatalf("cost_usd = %v, want the unchanged single-call figure", got)
	}
	if want := []string{paUsageTestModel + "/absent/server_error/unreported", paUsageTestModel + "/same/ok/reported"}; !slices.Equal(rec.attempts, want) {
		t.Fatalf("attempts = %v", rec.attempts)
	}
	a := attrMap(run.attrs(w))
	if _, ok := a["est_cost_usd"]; ok {
		t.Fatalf("total logged though not fully known: %v", a)
	}
}

// T4: a deadline is a timeout attempt, and the run ends abandoned.
func TestPAUsage_TimeoutOutcome(t *testing.T) {
	if got := paAttemptOutcome(fmt.Errorf("chat request: %w", context.DeadlineExceeded)); got != PAAttemptTimeout {
		t.Fatalf("outcome = %s", got)
	}
	if got := paAttemptOutcome(context.Canceled); got != PAAttemptCancelled {
		t.Fatalf("outcome = %s", got)
	}
	if got := paAttemptOutcome(&ProviderError{Status: 429}); got != PAAttemptRateLimited {
		t.Fatalf("outcome = %s", got)
	}
	if got := paAttemptOutcome(&ProviderError{Status: 400}); got != PAAttemptError {
		t.Fatalf("outcome = %s", got)
	}
	f, srv := newPAFake(t)
	w, rec := newUsageWorker(srv, &paScriptModel{f: f, errs: []error{context.DeadlineExceeded}})
	ctx, run := withPAUsageRun(context.Background())
	out, err := w.Run(ctx, paClaimFor(time.Now()))
	if err == nil || out != PAAbandoned {
		t.Fatalf("run = %s, %v", out, err)
	}
	w.finishUsage(ctx, out)
	if !slices.Equal(rec.runs, []string{"missing/abandoned"}) {
		t.Fatalf("runs = %v", rec.runs)
	}
	if a := attrMap(run.attrs(w)); a["usage_coverage"] != "missing" || a["attempts"] != 1 {
		t.Fatalf("attrs = %v", a)
	}
}

// T5: a detail total is logged only when every reported call supplied it.
func TestPAUsage_PartialDetails(t *testing.T) {
	cached, reasoning := 40, 7
	first := withModel(toolCalls(100, 10, callOf("call_1", "tg__list_dialogs", `{}`)), paUsageTestModel)
	first.Usage.PromptTokensDetails = &PromptTokensDetails{CachedTokens: &cached}
	first.Usage.CompletionTokensDetails = &CompletionTokensDetails{ReasoningTokens: &reasoning}
	second := withModel(answer("Hi.", 200, 20), paUsageTestModel)
	second.Usage.CompletionTokensDetails = &CompletionTokensDetails{ReasoningTokens: &reasoning}
	f, srv := newPAFake(t)
	f.on(PARouteTool, toolOK(`{"dialogs":["Bob"]}`))
	w, rec := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{first, second}})
	ctx, run := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paToolClaim(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	a := attrMap(run.attrs(w))
	if _, ok := a["cached_tokens"]; ok {
		t.Fatalf("cached total logged though one call lacked it: %v", a)
	}
	// T6: totals sum across rounds and attempts agree with model calls.
	if a["reasoning_tokens"] != int64(14) || a["input_tokens"] != int64(300) || a["output_tokens"] != int64(30) || a["attempts"] != 2 {
		t.Fatalf("attrs = %v", a)
	}
	if rec.tokens[PATokenCached] != 40 || rec.tokens[PATokenReasoning] != 14 || rec.tokens[PATokenInput] != 300 {
		t.Fatalf("tokens = %v", rec.tokens)
	}
}

// T7: subscription labels the basis and leaves cost_usd alone.
func TestPAUsage_SubscriptionBasis(t *testing.T) {
	run := func(basis string) (map[string]any, any) {
		f, srv := newPAFake(t)
		w, _ := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{withModel(answer("Hi.", 1000, 500), paUsageTestModel)}})
		w.Prices.Basis = basis
		ctx, _ := withPAUsageRun(context.Background())
		if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
			t.Fatalf("run = %s, %v", out, err)
		}
		return replyUsage(t, f), f.replies[0]["cost_usd"]
	}
	tokenU, tokenCost := run(PricingBasisToken)
	subU, subCost := run(PricingBasisSubscription)
	if tokenU["cost_basis"] != "estimated" || subU["cost_basis"] != "subscription" {
		t.Fatalf("bases %v / %v", tokenU["cost_basis"], subU["cost_basis"])
	}
	if tokenCost != subCost || tokenCost == nil {
		t.Fatalf("cost_usd %v vs %v", tokenCost, subCost)
	}
}

// The run's cost_usd is identical with and without the telemetry.
func TestPAUsage_CostUSDUnchangedByTelemetry(t *testing.T) {
	cost := func(telemetry bool) any {
		f, srv := newPAFake(t)
		w := newTestPAWorker(srv, &paScriptModel{f: f, results: []*ChatResult{answer("Hi.", 1234, 567)}})
		if telemetry {
			w.Usage = newUsageRecorder()
		}
		if out, err := w.Run(context.Background(), paClaimFor(time.Now())); err != nil || out != PAReplied {
			t.Fatalf("run = %s, %v", out, err)
		}
		return f.replies[0]["cost_usd"]
	}
	if a, b := cost(true), cost(false); a != b || a == nil {
		t.Fatalf("cost_usd %v vs %v", a, b)
	}
}

// T10 (client side): an old-style server that decodes only text and cost
// accepts the new body, and the fail_reason body is unchanged.
func TestPAUsage_BodyShapes(t *testing.T) {
	f, srv := newPAFake(t)
	w, _ := newUsageWorker(srv, &paScriptModel{f: f})
	ctx, _ := withPAUsageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	var raw []byte
	raw, _ = json.Marshal(f.replies[0])
	var old struct {
		Text    string   `json:"text"`
		CostUSD *float64 `json:"cost_usd"`
	}
	if err := json.Unmarshal(raw, &old); err != nil || old.Text == "" {
		t.Fatalf("old server decode: %v %+v", err, old)
	}
	f2, srv2 := newPAFake(t)
	w2 := newTestPAWorker(srv2, &paScriptModel{f: f2})
	w2.reportAbandoned(context.Background(), "job-token", "provider_server")
	if len(f2.replies) != 1 || len(f2.replies[0]) != 1 || f2.replies[0]["fail_reason"] != "provider_server" {
		t.Fatalf("fail body = %v", f2.replies)
	}
}

// T11: no prompt, answer or identifier reaches the usage fields or body.
func TestPAUsage_NoContentInTelemetry(t *testing.T) {
	f, srv := newPAFake(t)
	w, _ := newUsageWorker(srv, &paScriptModel{f: f, results: []*ChatResult{withModel(answer("Secret answer for Alice.", 10, 5), paUsageTestModel)}})
	ctx, run := withPAUsageRun(context.Background())
	c := paClaimFor(time.Now())
	c.Fragments[0].Text = "Secret question from Bob"
	if out, err := w.Run(ctx, c); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	u, _ := json.Marshal(replyUsage(t, f))
	all := fmt.Sprint(run.attrs(w)) + string(u)
	for _, s := range []string{"Secret", "Alice", "Bob", "job-token", "pool-token"} {
		if strings.Contains(all, s) {
			t.Fatalf("telemetry contains %q: %s", s, all)
		}
	}
}

// T13: a flood of distinct model strings keeps the series bounded.
func TestPAUsage_MetricBounds(t *testing.T) {
	reg := metrics.New()
	for i := 0; i < 100; i++ {
		reg.ObservePAWorkerAttempt(fmt.Sprintf("model-%d", i), PAReturnedDifferent, PAAttemptOK, PAUsageReported)
		reg.AddPAWorkerTokens(fmt.Sprintf("model-%d", i), PATokenInput, 1)
	}
	reg.ObservePAWorkerAttempt("m", "not-a-class", PAAttemptOK, PAUsageReported)
	reg.AddPAWorkerEstimatedCost("m", "actual", 1)
	reg.AddPAWorkerTokens("m", "bogus", 1)
	reg.CountPAWorkerRunUsage("weird", "replied")
	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		switch mf.GetName() {
		case "mctl_pa_worker_model_attempts_total", "mctl_pa_worker_tokens_total":
			if n := len(mf.GetMetric()); n > metrics.MaxUsageModelLabels+2 {
				t.Fatalf("%s has %d series", mf.GetName(), n)
			}
		case "mctl_pa_worker_estimated_cost_usd_total", "mctl_pa_worker_run_usage_total":
			if len(mf.GetMetric()) != 0 {
				t.Fatalf("%s accepted a label outside its closed set", mf.GetName())
			}
		}
	}
}

// Concurrent jobs never share totals.
func TestPAUsage_ConcurrentRunsDoNotShare(t *testing.T) {
	_, srv := newPAFake(t)
	w, _ := newUsageWorker(srv, &paScriptModel{})
	var wg sync.WaitGroup
	runs := make([]*paUsageRun, 8)
	for i := range runs {
		_, runs[i] = withPAUsageRun(context.Background())
		wg.Add(1)
		go func(r *paUsageRun, n int) {
			defer wg.Done()
			ctx := context.WithValue(context.Background(), paUsageRunKey{}, r)
			for j := 0; j < n; j++ {
				w.observeAttempt(ctx, answer("x", 1, 1), nil)
			}
		}(runs[i], i+1)
	}
	wg.Wait()
	for i, r := range runs {
		if r.attempts != i+1 || r.input != int64(i+1) {
			t.Fatalf("run %d: attempts %d input %d", i, r.attempts, r.input)
		}
	}
}

// Client: model and usage details decode on both paths; absent and negative
// fields are unknown.
func TestOpenAIClient_ReturnedModelAndUsageDetails(t *testing.T) {
	body := `{"model":"provider/Alias-1","choices":[{"message":{"role":"assistant","content":"ok"}}],` +
		`"usage":{"prompt_tokens":10,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":4},"completion_tokens_details":{"reasoning_tokens":-1}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
	res, err := c.ChatPA(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.ReturnedModel != "provider/Alias-1" {
		t.Fatalf("returned model %q", res.ReturnedModel)
	}
	if n, ok := res.Usage.CachedTokens(); !ok || n != 4 {
		t.Fatalf("cached = %d, %v", n, ok)
	}
	if _, ok := res.Usage.ReasoningTokens(); ok {
		t.Fatal("negative reasoning count must be unknown")
	}
	if cost := (Prices{InputUSDPerMTok: 1, OutputUSDPerMTok: 1}).Cost(res.Usage); cost != 15.0/1e6 {
		t.Fatalf("cost = %v: details must not change the estimate", cost)
	}

	sse := `data: {"model":"provider/Alias-1","choices":[{"delta":{"content":"ok"}}]}` + "\n\n" +
		`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}` + "\n\n" + "data: [DONE]\n\n"
	sc := streamServer(t, 200, sse, nil)
	sres, err := sc.chatStream(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sres.ReturnedModel != "provider/Alias-1" {
		t.Fatalf("streamed model %q", sres.ReturnedModel)
	}
	if _, ok := sres.Usage.CachedTokens(); ok {
		t.Fatal("absent cached count must be unknown")
	}
}

func TestPASafeModel(t *testing.T) {
	long := strings.Repeat("a", paMaxModelBytes+1)
	for in, want := range map[string]string{
		"ok/Model-1": "ok/Model-1", "": "", long: "", "bad\nmodel": "", "café": "",
		strings.Repeat("a", paMaxModelBytes): strings.Repeat("a", paMaxModelBytes),
	} {
		if got := paSafeModel(in); got != want {
			t.Fatalf("paSafeModel(%q) = %q, want %q", in, got, want)
		}
	}
}
