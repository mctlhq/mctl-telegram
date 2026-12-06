package agentworker

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

type stageSample struct{ stage, result string }

type stageRecorder struct {
	mu  sync.Mutex
	got []stageSample
}

func (r *stageRecorder) ObservePAWorkerStage(stage, result string, _ time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, stageSample{stage, result})
}

const paTestTraceParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

// TestPAStageLabelsMatchMetrics: the worker's stage and result constants are
// the histogram's closed label sets.
func TestPAStageLabelsMatchMetrics(t *testing.T) {
	stages := []string{PAStageModelCall, PAStageToolCall, PAStageReplyPost}
	results := []string{PAResultOK, PAResultError, PAResultTimeout, PAResultCancelled, PAResultDenied, PAResultApprovalPending}
	if !slices.Equal(slices.Sorted(slices.Values(stages)), slices.Sorted(slices.Values(metrics.PAWorkerStages))) {
		t.Fatalf("stages %v, metrics %v", stages, metrics.PAWorkerStages)
	}
	if !slices.Equal(slices.Sorted(slices.Values(results)), slices.Sorted(slices.Values(metrics.PAWorkerResults))) {
		t.Fatalf("results %v, metrics %v", results, metrics.PAWorkerResults)
	}
}

func TestPATraceID(t *testing.T) {
	if got := paTraceID(paTestTraceParent); got != "0af7651916cd43dd8448eb211c80319c" {
		t.Fatalf("trace id = %q", got)
	}
	for _, bad := range []string{
		"", "x", strings.ToUpper(paTestTraceParent),
		"01-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
		"00-00000000000000000000000000000000-b7ad6b7169203331-01",
		"00-0af7651916cd43dd8448eb211c80319c-0000000000000000-01",
		"00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-03",
	} {
		if got := paTraceID(bad); got != "" {
			t.Fatalf("paTraceID(%q) = %q, want none", bad, got)
		}
	}
}

// TestPAWorker_StagesObservedAndTotalled: a run with one tool call observes
// two model calls, one tool call and one reply post, and its totals count
// exactly those.
func TestPAWorker_StagesObservedAndTotalled(t *testing.T) {
	f, srv := newPAFake(t)
	f.on(PARouteTool, toolOK(`{"dialogs":["Bob"]}`))
	m := &paScriptModel{f: f, results: []*ChatResult{
		toolCalls(10, 1, callOf("call_1", "tg__list_dialogs", `{"limit":5}`)),
		answer("You talk to Bob.", 10, 1),
	}}
	w := newTestPAWorker(srv, m)
	rec := &stageRecorder{}
	w.Stages = rec
	ctx, run := withPAStageRun(context.Background())
	if out, err := w.Run(ctx, paToolClaim(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	want := []stageSample{{PAStageModelCall, "ok"}, {PAStageToolCall, "ok"}, {PAStageModelCall, "ok"}, {PAStageReplyPost, "ok"}}
	if !slices.Equal(rec.got, want) {
		t.Fatalf("stages = %v, want %v", rec.got, want)
	}
	got := run.attrs(paTestTraceParent)
	for _, k := range []string{"trace_id", "model_ms", "model_calls", "tool_ms", "tool_calls"} {
		if !slices.Contains(got, any(k)) {
			t.Fatalf("log fields %v lack %s", got, k)
		}
	}
	if i := slices.Index(got, any("model_calls")); got[i+1] != 2 {
		t.Fatalf("model_calls = %v, want 2", got[i+1])
	}
}

// TestPAWorker_NoToolNoToolStage: a run with no tool leaves no tool sample
// and no tool field, and no trace id without a trace_parent.
func TestPAWorker_NoToolNoToolStage(t *testing.T) {
	f, srv := newPAFake(t)
	w := newTestPAWorker(srv, &paScriptModel{f: f})
	rec := &stageRecorder{}
	w.Stages = rec
	ctx, run := withPAStageRun(context.Background())
	if out, err := w.Run(ctx, paClaimFor(time.Now())); err != nil || out != PAReplied {
		t.Fatalf("run = %s, %v", out, err)
	}
	for _, s := range rec.got {
		if s.stage == PAStageToolCall {
			t.Fatalf("tool stage observed without a tool: %v", rec.got)
		}
	}
	for _, f := range run.attrs("") {
		if f == "tool_ms" || f == "tool_calls" || f == "trace_id" {
			t.Fatalf("field %v present without its stage", f)
		}
	}
}

// TestPAWorker_ToolDeniedResult: a refused tool call is a denied sample.
func TestPAWorker_ToolDeniedResult(t *testing.T) {
	f, srv := newPAFake(t)
	f.on(PARouteTool, paAnswer{http.StatusForbidden, map[string]string{"stop": "denied"}})
	m := &paScriptModel{f: f, results: []*ChatResult{
		toolCalls(10, 1, callOf("call_1", "tg__list_dialogs", `{"limit":5}`)),
	}}
	w := newTestPAWorker(srv, m)
	rec := &stageRecorder{}
	w.Stages = rec
	if out, _ := w.Run(context.Background(), paToolClaim(time.Now())); out != PAStopped {
		t.Fatalf("outcome = %s", out)
	}
	if !slices.Contains(rec.got, stageSample{PAStageToolCall, PAResultDenied}) {
		t.Fatalf("stages = %v", rec.got)
	}
}

// TestPAWorker_LoopLogsTraceID: the finished-job log carries the claim's
// trace id and the stage totals; a claim without trace_parent (an older
// server) logs no trace id and still completes.
func TestPAWorker_LoopLogsTraceID(t *testing.T) {
	for _, tc := range []struct {
		name, parent string
		wantTrace    bool
	}{{"with trace_parent", paTestTraceParent, true}, {"old server", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			f, srv := newPAFake(t)
			claim := paClaimFor(time.Now())
			claim.TraceParent = tc.parent
			f.on(PARouteClaim, paAnswer{200, claim}, paAnswer{204, nil})
			var buf syncBuffer
			old := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
			defer slog.SetDefault(old)
			w := newTestPAWorker(srv, &paScriptModel{f: f})
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- w.Loop(ctx) }()
			deadline := time.Now().Add(5 * time.Second)
			for !strings.Contains(buf.String(), "job finished") {
				if time.Now().After(deadline) {
					t.Fatalf("no finish log; events %v", f.log())
				}
				time.Sleep(5 * time.Millisecond)
			}
			cancel()
			<-done
			line := buf.String()
			if got := strings.Contains(line, "trace_id=0af7651916cd43dd8448eb211c80319c"); got != tc.wantTrace {
				t.Fatalf("trace_id present = %v, want %v: %s", got, tc.wantTrace, line)
			}
			if !strings.Contains(line, "model_calls=1") || strings.Contains(line, "tool_calls") {
				t.Fatalf("stage totals wrong: %s", line)
			}
			if strings.Contains(line, "traceparent") || strings.Contains(line, "b7ad6b7169203331") {
				t.Fatalf("span id leaked into the log: %s", line)
			}
		})
	}
}
