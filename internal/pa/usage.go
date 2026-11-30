package pa

// usage.go validates the worker's optional usage telemetry (#1446) and
// records it after a finish committed. It is observational: the settled
// amount, the reservation, the windows and every guard are decided without
// it, and a report that fails validation is dropped, never a refusal.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"regexp"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

const (
	maxUsageModelBytes = 128
	maxUsageAttempts   = 1000
	maxUsageTokens     = int64(1) << 40
)

var usagePriceSource = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// usageWire is the worker's usage object. Token counts are pointers: null
// or absent is "not reported".
type usageWire struct {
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

func printableASCII(s string, maxLen int) bool {
	if len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func validTokens(n *int64) bool {
	return n == nil || (*n >= 0 && *n <= maxUsageTokens)
}

// validUsage reports whether a decoded report stays inside the closed
// vocabularies and bounds.
func validUsage(u usageWire) bool {
	switch u.ReturnedModelClass {
	case "same", "different", "absent":
	default:
		return false
	}
	switch u.Coverage {
	case jobs.UsageCoverageComplete, jobs.UsageCoveragePartial, jobs.UsageCoverageMissing:
	default:
		return false
	}
	switch u.CostBasis {
	case jobs.CostBasisEstimated, jobs.CostBasisSubscription, jobs.CostBasisUnknown:
	default: // including the reserved "actual": nothing measures a billed amount yet
		return false
	}
	return printableASCII(u.Model, maxUsageModelBytes) && usagePriceSource.MatchString(u.PriceSource) &&
		u.Attempts >= 0 && u.Attempts <= maxUsageAttempts &&
		u.ReportedCalls >= 0 && u.ReportedCalls <= u.Attempts &&
		validTokens(u.InputTokens) && validTokens(u.OutputTokens)
}

// parseUsage decodes and validates the raw usage object. An absent object
// is nil without a log line; a malformed or invalid one is dropped with a
// warning (it carries nothing of the object, which is untrusted text).
func (l *RunLoop) parseUsage(jobID int64, raw json.RawMessage) *jobs.UsageReport {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var u usageWire
	if err := json.Unmarshal(raw, &u); err != nil || !validUsage(u) {
		slog.Warn("pa usage report dropped", "job_id", jobID)
		return nil
	}
	return &jobs.UsageReport{
		Model: u.Model, ReturnedModelClass: u.ReturnedModelClass,
		Attempts: u.Attempts, ReportedCalls: u.ReportedCalls,
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		Coverage: u.Coverage, CostBasis: u.CostBasis, PriceSource: u.PriceSource,
	}
}

// observeSettled records the committed settlement once: the settled amount
// by basis, and the usage report by coverage. It runs only after a
// successful FinishPAJob, so a duplicate or stale reply (which fails the
// finish) counts nothing.
func (l *RunLoop) observeSettled(jobID int64, res jobs.FinishResult, u *jobs.UsageReport) {
	coverage, model := jobs.UsageCoverageNone, ""
	var in, out *int64
	if u != nil {
		coverage, model, in, out = u.Coverage, u.Model, u.InputTokens, u.OutputTokens
	}
	slog.Info("pa run settled", "job_id", jobID, "settle_basis", res.Basis, "usage_coverage", coverage)
	if l.usageObs != nil {
		l.usageObs.ObservePASettled(res.Basis, res.SettledUSD, coverage, model, in, out)
	}
}
