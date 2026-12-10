package agentworker

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

// TestSpanStage_Status: an approval_pending call is not a failure, as on the
// server (spans.go toolDone); every other result but ok is.
func TestSpanStage_Status(t *testing.T) {
	for result, want := range map[string]codes.Code{
		PAResultOK: codes.Unset, PAResultApprovalPending: codes.Unset,
		PAResultDenied: codes.Error, PAResultError: codes.Error, PAResultTimeout: codes.Error, PAResultCancelled: codes.Error,
	} {
		t.Run(result, func(t *testing.T) {
			exp := tracetest.NewInMemoryExporter()
			tp := telemetry.NewProvider(exp)
			t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
			w := &PAWorker{Tracer: tp.Tracer("test"), Now: time.Now}
			w.spanStage(w.withPASpanParent(context.Background(), paTestTraceParent), PAStageToolCall, result, time.Millisecond)
			got := exp.GetSpans()
			if len(got) != 1 || got[0].Status.Code != want {
				t.Fatalf("spans = %+v, want one with status %v", got, want)
			}
		})
	}
}
