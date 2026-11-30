package agentworker

// pastages.go times the stages of a PA run on the worker: each model call,
// tool call and reply post. It only observes. A stage that did not happen
// leaves no sample and no log field; a duration is never recorded as zero
// for a stage that did not run. The trace id in the log line comes from the
// claim's attempt-scoped trace_parent, which is used for correlation only
// and is never sent anywhere.

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Stages and results, the closed label sets of mctl_pa_worker_stage_seconds
// (metrics.PAWorkerStages and metrics.PAWorkerResults; a test keeps them
// equal).
const (
	PAStageModelCall = "model_call"
	PAStageToolCall  = "tool_call"
	PAStageReplyPost = "reply_post"

	PAResultOK              = "ok"
	PAResultError           = "error"
	PAResultTimeout         = "timeout"
	PAResultCancelled       = "cancelled"
	PAResultDenied          = "denied"
	PAResultApprovalPending = "approval_pending"
)

// PAStageObserver records one stage duration (*metrics.Registry).
type PAStageObserver interface {
	ObservePAWorkerStage(stage, result string, d time.Duration)
}

// paStageResult maps an error to a result label.
func paStageResult(err error) string {
	switch {
	case err == nil:
		return PAResultOK
	case errors.Is(err, context.DeadlineExceeded):
		return PAResultTimeout
	case errors.Is(err, context.Canceled):
		return PAResultCancelled
	}
	return PAResultError
}

// paStageRun holds the per-run totals of one job. There is one per job, in
// the job's context, so concurrent jobs never share one.
type paStageRun struct {
	mu                    sync.Mutex
	modelCalls, toolCalls int
	model, tool           time.Duration
}

type paStageRunKey struct{}

func withPAStageRun(ctx context.Context) (context.Context, *paStageRun) {
	r := &paStageRun{}
	return context.WithValue(ctx, paStageRunKey{}, r), r
}

// observeStage records one finished stage in the histogram and in the
// run's totals, when the context carries one.
func (w *PAWorker) observeStage(ctx context.Context, stage, result string, d time.Duration) {
	if w.Stages != nil {
		w.Stages.ObservePAWorkerStage(stage, result, d)
	}
	w.spanStage(ctx, stage, result, d)
	r, _ := ctx.Value(paStageRunKey{}).(*paStageRun)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch stage {
	case PAStageModelCall:
		r.modelCalls++
		r.model += d
	case PAStageToolCall:
		r.toolCalls++
		r.tool += d
	}
}

// attrs are the log fields of a finished job: its trace id when the claim
// carried a valid one, and the totals of the stages that happened.
func (r *paStageRun) attrs(traceParent string) []any {
	var out []any
	if id := paTraceID(traceParent); id != "" {
		out = append(out, "trace_id", id)
	}
	if r == nil {
		return out
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.modelCalls > 0 {
		out = append(out, "model_ms", r.model.Milliseconds(), "model_calls", r.modelCalls)
	}
	if r.toolCalls > 0 {
		out = append(out, "tool_ms", r.tool.Milliseconds(), "tool_calls", r.toolCalls)
	}
	return out
}

// paTraceID returns the trace id of a W3C traceparent (version 00,
// lower-case hex, non-zero ids, flags 00 or 01), or "" for anything else.
func paTraceID(tp string) string {
	if len(tp) != 55 || tp[:3] != "00-" || tp[35] != '-' || tp[52] != '-' {
		return ""
	}
	tid, sid, flags := tp[3:35], tp[36:52], tp[53:]
	if (flags != "00" && flags != "01") || !paLowerHex(tid) || !paLowerHex(sid) || paAllZero(tid) || paAllZero(sid) {
		return ""
	}
	return tid
}

func paLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func paAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}
