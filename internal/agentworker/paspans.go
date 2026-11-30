package agentworker

// paspans.go emits the worker's PA trace spans. A span exists only for a job
// whose claim carried a sampled trace_parent (flag 01), and is parented under
// that job's own attempt span: the parent is put in the job's context in
// loop, so concurrent jobs never share one. Spans are retroactive (started
// and ended in observeStage) and carry only the closed result label. The
// worker never sends the trace context anywhere: no propagator is installed,
// and the requests it builds carry no trace header.

import (
	"context"
	"encoding/hex"
	"slices"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Span attribute key shared with the server (pa.AttrResult).
const paSpanResultKey = "mctl.pa.result"

var paSpanResults = []string{PAResultOK, PAResultError, PAResultTimeout, PAResultCancelled, PAResultDenied, PAResultApprovalPending}

// paSpanContext parses a claim's trace_parent into a remote span context. It
// returns false unless the value is valid and its flag is 01.
func paSpanContext(tp string) (trace.SpanContext, bool) {
	tid := paTraceID(tp)
	if tid == "" || tp[53:] != "01" {
		return trace.SpanContext{}, false
	}
	var t trace.TraceID
	var s trace.SpanID
	if _, err := hex.Decode(t[:], []byte(tid)); err != nil {
		return trace.SpanContext{}, false
	}
	if _, err := hex.Decode(s[:], []byte(tp[36:52])); err != nil {
		return trace.SpanContext{}, false
	}
	return trace.NewSpanContext(trace.SpanContextConfig{TraceID: t, SpanID: s, TraceFlags: trace.FlagsSampled, Remote: true}), true
}

// withPASpanParent puts the claim's attempt context in ctx, for this job
// only. Without a sampled trace_parent ctx is returned unchanged.
func (w *PAWorker) withPASpanParent(ctx context.Context, traceParent string) context.Context {
	if w.Tracer == nil {
		return ctx
	}
	sc, ok := paSpanContext(traceParent)
	if !ok {
		return ctx
	}
	return trace.ContextWithRemoteSpanContext(ctx, sc)
}

// spanStage records one finished stage as a span ending now. It never
// fails and never blocks.
func (w *PAWorker) spanStage(ctx context.Context, stage, result string, d time.Duration) {
	if w.Tracer == nil {
		return
	}
	defer func() { _ = recover() }()
	if !trace.SpanContextFromContext(ctx).IsSampled() {
		return
	}
	end := w.now()
	var kv []attribute.KeyValue
	if slices.Contains(paSpanResults, result) {
		kv = append(kv, attribute.String(paSpanResultKey, result))
	}
	_, sp := w.Tracer.Start(ctx, "pa.worker."+stage, trace.WithTimestamp(end.Add(-d)), trace.WithAttributes(kv...))
	if result != PAResultOK {
		sp.SetStatus(codes.Error, "")
	}
	sp.End(trace.WithTimestamp(end))
}
