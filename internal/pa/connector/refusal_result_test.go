package connector

import (
	"maps"
	"slices"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/agentworker"
)

// TestCardRefusalOutputs_IsAClosedList pins which reasons the model is
// told about (#1521). A reason added to it lets a run go on after a
// refusal: change this list only with that decision.
func TestCardRefusalOutputs_IsAClosedList(t *testing.T) {
	want := []string{ReasonBadRequest, ReasonDeviceNotListed, ReasonDevicesUnreadable, ReasonQueryNotAllowed, ReasonValueNotAllowed}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(cardRefusalOutputs)); !slices.Equal(got, want) {
		t.Fatalf("reasons the model is told: %v, want %v", got, want)
	}
	if MaxRefusalOutputBytes != agentworker.PAMaxRefusalBytes {
		t.Fatalf("bound %d, the worker's %d", MaxRefusalOutputBytes, agentworker.PAMaxRefusalBytes)
	}
	for reason, s := range cardRefusalOutputs {
		if s == "" || len(s) > MaxRefusalOutputBytes {
			t.Errorf("%s: sentence of %d bytes", reason, len(s))
		}
	}
}
