package metrics

import (
	"fmt"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// The model label is bounded: a worker that reports a new model string on
// every settle cannot grow the series count past MaxUsageModelLabels + 2.
// Mutations: return model unconditionally from UsageModel; ignore mayClaim.
func TestUsageModel_Bounded(t *testing.T) {
	r := New()
	if got := r.UsageModel("", true); got != "unknown" {
		t.Fatalf("empty model = %q, want unknown", got)
	}
	for i := 0; i < MaxUsageModelLabels; i++ {
		m := fmt.Sprintf("model-%d", i)
		if got := r.UsageModel(m, true); got != m {
			t.Fatalf("model %d = %q, want itself", i, got)
		}
	}
	if got := r.UsageModel("one-too-many", true); got != "other" {
		t.Fatalf("model past the bound = %q, want other", got)
	}
	if got := r.UsageModel("model-3", false); got != "model-3" {
		t.Fatalf("known model after the bound = %q, want itself", got)
	}
	labels := map[string]bool{}
	for i := 0; i < 1000; i++ {
		labels[r.UsageModel(fmt.Sprintf("flood-%d", i), true)] = true
	}
	if len(labels) != 1 || !labels["other"] {
		t.Fatalf("flood produced labels %v, want only other", labels)
	}
	fresh := New()
	if got := fresh.UsageModel("unclaimed", false); got != "other" {
		t.Fatalf("mayClaim=false took a slot: %q", got)
	}
	if got := fresh.UsageModel("unclaimed", true); got != "unclaimed" {
		t.Fatalf("slot after a refused claim = %q, want unclaimed", got)
	}
	var nilReg *Registry
	if got := nilReg.UsageModel("x", true); got != "other" {
		t.Fatalf("nil registry = %q, want other", got)
	}
}

// PA settlement reports and the managed-runtime counters have separate slots:
// neither can push the other's models into "other", and each stays bounded.
// Mutation: label the PA settled tokens with UsageModel.
func TestUsageModel_PASettledHasItsOwnSlots(t *testing.T) {
	r := New()
	n := int64(1)
	for i := 0; i < 1000; i++ {
		r.ObservePASettled("floor", 0, "complete", fmt.Sprintf("pa-%d", i), &n, nil)
	}
	if got := r.UsageModel("managed-model", true); got != "managed-model" {
		t.Errorf("managed model after a PA flood = %q, want itself", got)
	}
	if got := r.paSettledModel("pa-0"); got != "pa-0" {
		t.Errorf("first PA model = %q, want itself", got)
	}
	if got := r.paSettledModel("pa-999"); got != "other" {
		t.Errorf("PA model past the bound = %q, want other", got)
	}
	if got := testutil.CollectAndCount(r.pa.settledTokens); got != MaxUsageModelLabels+1 {
		t.Errorf("settled token series = %d, want %d", got, MaxUsageModelLabels+1)
	}
	full := New()
	for i := 0; i < MaxUsageModelLabels; i++ {
		full.UsageModel(fmt.Sprintf("model-%d", i), true)
	}
	if got := full.paSettledModel("pa-model"); got != "pa-model" {
		t.Errorf("PA model after the managed slots filled = %q, want itself", got)
	}
	if got := full.paSettledModel(""); got != "unknown" {
		t.Errorf("empty PA model = %q, want unknown", got)
	}
}
