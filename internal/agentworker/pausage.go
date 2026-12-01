package agentworker

// pausage.go is the usage telemetry of a PA run on the worker (#1446): the
// model that was configured and the one the provider says answered, the
// tokens it reported, the attempts made, and a list-price estimate with its
// basis. It only observes. It is a second, independent accumulator beside
// the run loop's own cost: nothing here feeds cost_usd, the cost-limit
// check, the tool cap or any other decision, and a figure that is not
// known is left out, never recorded as zero.

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

// Attempt outcomes, returned-model classes, usage presence, coverage and
// cost bases: the closed label sets of the PA usage metrics
// (metrics.PAWorker* and metrics.PAUsageCoverages; a test keeps them
// equal).
const (
	PAAttemptOK          = "ok"
	PAAttemptError       = "error"
	PAAttemptTimeout     = "timeout"
	PAAttemptCancelled   = "cancelled"
	PAAttemptRateLimited = "rate_limited"
	PAAttemptServerError = "server_error"

	PAReturnedSame      = "same"
	PAReturnedDifferent = "different"
	PAReturnedAbsent    = "absent"

	PAUsageReported   = "reported"
	PAUsageUnreported = "unreported"

	PATokenInput     = "input"
	PATokenOutput    = "output"
	PATokenCached    = "cached"
	PATokenReasoning = "reasoning"

	PACoverageComplete = "complete"
	PACoveragePartial  = "partial"
	PACoverageMissing  = "missing"

	PACostEstimated    = "estimated"
	PACostSubscription = "subscription"
	PACostUnknown      = "unknown"
	// PACostActual is reserved for a measured billed amount. No source for
	// one exists, so nothing emits it.
)

// PAUsageObserver records usage telemetry as metrics (*metrics.Registry).
// model is the configured model; the observer bounds it as a label.
type PAUsageObserver interface {
	ObservePAWorkerAttempt(model, returned, outcome, usage string)
	AddPAWorkerTokens(model, kind string, n int64)
	AddPAWorkerEstimatedCost(model, basis string, usd float64)
	CountPAWorkerRunUsage(coverage, outcome string)
}

var _ PAUsageObserver = (*metrics.Registry)(nil)

// paAttemptOutcome maps a provider attempt's error to an outcome label.
func paAttemptOutcome(err error) string {
	var pe *ProviderError
	switch {
	case err == nil:
		return PAAttemptOK
	case errors.As(err, &pe):
		switch {
		case pe.Status == http.StatusTooManyRequests:
			return PAAttemptRateLimited
		case pe.Status >= 500 && pe.Status <= 599:
			return PAAttemptServerError
		}
		return PAAttemptError
	case errors.Is(err, context.DeadlineExceeded):
		return PAAttemptTimeout
	case errors.Is(err, context.Canceled):
		return PAAttemptCancelled
	}
	return PAAttemptError
}

// paUsageRun holds the per-run usage totals of one job. There is one per
// job, in the job's context, so concurrent jobs never share one.
type paUsageRun struct {
	mu                        sync.Mutex
	attempts, reported        int
	input, output             int64
	cached, reasoning         int64
	cachedAll, reasoningAll   bool // every reported call supplied it
	cachedSeen, reasoningSeen bool
	estCost                   float64
	returned                  string // last sanitized returned model
	same, different           bool
}

type paUsageRunKey struct{}

func withPAUsageRun(ctx context.Context) (context.Context, *paUsageRun) {
	if r, _ := ctx.Value(paUsageRunKey{}).(*paUsageRun); r != nil {
		return ctx, r
	}
	r := &paUsageRun{cachedAll: true, reasoningAll: true}
	return context.WithValue(ctx, paUsageRunKey{}, r), r
}

// modelLabel is the configured model as the telemetry names it.
func (w *PAWorker) modelLabel() string { return paSafeModel(w.ModelName) }

// returnedClass classifies the provider's model against the configured one.
// It is absent when there is nothing to compare: the provider named no model,
// or none is configured.
func (w *PAWorker) returnedClass(returned string) string {
	switch {
	case returned == "" || w.ModelName == "":
		return PAReturnedAbsent
	case returned == w.ModelName:
		return PAReturnedSame
	}
	return PAReturnedDifferent
}

// observeAttempt records one finished provider attempt, successful or not,
// in the metrics and in the run's totals when the context carries one. It
// changes nothing the run loop decides on.
func (w *PAWorker) observeAttempt(ctx context.Context, res *ChatResult, err error) {
	outcome := paAttemptOutcome(err)
	class := PAReturnedAbsent
	reported := false
	var u ChatUsage
	returned := ""
	if err == nil && res != nil {
		returned = res.ReturnedModel
		class = w.returnedClass(returned)
		u = res.Usage
		// A negative count is not a usable report: unknown, never zero.
		reported = res.UsageReported && u.PromptTokens >= 0 && u.CompletionTokens >= 0
	}
	presence := PAUsageUnreported
	if reported {
		presence = PAUsageReported
	}
	model := w.modelLabel()
	basis := PACostEstimated
	if w.Prices.Basis == PricingBasisSubscription {
		basis = PACostSubscription
	}
	cost := 0.0
	if reported {
		cost = w.Prices.Cost(u)
	}
	if w.Usage != nil {
		w.Usage.ObservePAWorkerAttempt(model, class, outcome, presence)
		if reported {
			w.Usage.AddPAWorkerTokens(model, PATokenInput, int64(u.PromptTokens))
			w.Usage.AddPAWorkerTokens(model, PATokenOutput, int64(u.CompletionTokens))
			if n, ok := u.CachedTokens(); ok {
				w.Usage.AddPAWorkerTokens(model, PATokenCached, int64(n))
			}
			if n, ok := u.ReasoningTokens(); ok {
				w.Usage.AddPAWorkerTokens(model, PATokenReasoning, int64(n))
			}
			w.Usage.AddPAWorkerEstimatedCost(model, basis, cost)
		}
	}
	r, _ := ctx.Value(paUsageRunKey{}).(*paUsageRun)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts++
	if returned != "" {
		r.returned = returned
	}
	switch class {
	case PAReturnedSame:
		r.same = true
	case PAReturnedDifferent:
		r.different = true
	}
	if !reported {
		return
	}
	r.reported++
	r.input += int64(u.PromptTokens)
	r.output += int64(u.CompletionTokens)
	r.estCost += cost
	if n, ok := u.CachedTokens(); ok {
		r.cached += int64(n)
		r.cachedSeen = true
	} else {
		r.cachedAll = false
	}
	if n, ok := u.ReasoningTokens(); ok {
		r.reasoning += int64(n)
		r.reasoningSeen = true
	} else {
		r.reasoningAll = false
	}
}

// coverage says how many of the run's provider attempts reported usage:
// complete (all), missing (none) or partial. "" when no attempt was made.
func (r *paUsageRun) coverage() string {
	switch {
	case r == nil || r.attempts == 0:
		return ""
	case r.reported == r.attempts:
		return PACoverageComplete
	case r.reported == 0:
		return PACoverageMissing
	}
	return PACoveragePartial
}

// returnedClass is the run's returned-model class: different when any
// answer named another model, same when some answer named the configured
// one, absent when no answer's model was compared (no answer carried one, or
// no model is configured).
func (r *paUsageRun) returnedClass() string {
	switch {
	case r.different:
		return PAReturnedDifferent
	case r.same:
		return PAReturnedSame
	}
	return PAReturnedAbsent
}

// costBasis labels the run's cost figure. Unknown when no attempt reported
// usage: there is no figure to label.
func (r *paUsageRun) costBasis(p Prices, coverage string) string {
	switch {
	case coverage == "" || coverage == PACoverageMissing:
		return PACostUnknown
	case p.Basis == PricingBasisSubscription:
		return PACostSubscription
	}
	return PACostEstimated
}

// finish counts the run once by coverage and outcome. A run with no
// provider attempt has no usage to cover and counts nothing.
func (w *PAWorker) finishUsage(ctx context.Context, out PAOutcome) {
	r, _ := ctx.Value(paUsageRunKey{}).(*paUsageRun)
	if r == nil || w.Usage == nil {
		return
	}
	r.mu.Lock()
	cov := r.coverage()
	r.mu.Unlock()
	if cov != "" {
		w.Usage.CountPAWorkerRunUsage(cov, string(out))
	}
}

// attrs are the log fields of a finished job's usage. Totals that are not
// fully known are left out.
func (r *paUsageRun) attrs(w *PAWorker) []any {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cov := r.coverage()
	if cov == "" {
		return nil
	}
	out := []any{"attempts", r.attempts, "usage_coverage", cov}
	if m := w.modelLabel(); m != "" {
		out = append(out, "model", m)
	}
	if r.returned != "" {
		out = append(out, "returned_model", r.returned)
	}
	if cov == PACoverageComplete {
		out = append(out, "input_tokens", r.input, "output_tokens", r.output)
		if r.cachedAll && r.cachedSeen {
			out = append(out, "cached_tokens", r.cached)
		}
		if r.reasoningAll && r.reasoningSeen {
			out = append(out, "reasoning_tokens", r.reasoning)
		}
		out = append(out, "est_cost_usd", r.estCost)
	}
	return append(out, "cost_basis", r.costBasis(w.Prices, cov), "price_source", w.Prices.source())
}

// paUsageBody is the optional usage object of a successful reply.
type paUsageBody struct {
	Model              string `json:"model"`
	ReturnedModelClass string `json:"returned_model_class"`
	Attempts           int    `json:"attempts"`
	ReportedCalls      int    `json:"reported_calls"`
	InputTokens        *int64 `json:"input_tokens"`
	OutputTokens       *int64 `json:"output_tokens"`
	Coverage           string `json:"coverage"`
	CostBasis          string `json:"cost_basis"`
	PriceSource        string `json:"price_source"`
}

// body builds the usage object for the reply, or nil when the run made no
// provider attempt. Token totals are sent only when every attempt reported
// them (null otherwise).
func (r *paUsageRun) body(w *PAWorker) *paUsageBody {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cov := r.coverage()
	if cov == "" {
		return nil
	}
	b := &paUsageBody{
		Model: w.modelLabel(), ReturnedModelClass: r.returnedClass(),
		Attempts: r.attempts, ReportedCalls: r.reported,
		Coverage: cov, CostBasis: r.costBasis(w.Prices, cov), PriceSource: w.Prices.source(),
	}
	if cov == PACoverageComplete {
		in, out := r.input, r.output
		b.InputTokens, b.OutputTokens = &in, &out
	}
	return b
}
