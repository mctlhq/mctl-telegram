package telemetry

import (
	"context"
	crand "crypto/rand"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type idHintKey struct{}

type idHint struct {
	traceID trace.TraceID
	spanID  trace.SpanID
	sampled bool
}

// WithIDs asks the next span started from the returned context to use the
// given ids, and to be sampled only when sampled is true. A hint is the only
// way a span without a parent is ever recorded.
func WithIDs(ctx context.Context, traceID [16]byte, spanID [8]byte, sampled bool) context.Context {
	return context.WithValue(ctx, idHintKey{}, idHint{traceID: traceID, spanID: spanID, sampled: sampled})
}

func hintOf(ctx context.Context) (idHint, bool) {
	h, ok := ctx.Value(idHintKey{}).(idHint)
	return h, ok
}

type paIDGenerator struct{}

var _ sdktrace.IDGenerator = paIDGenerator{}

func randomSpanID() trace.SpanID {
	var s trace.SpanID
	for {
		_, _ = crand.Read(s[:])
		if s.IsValid() {
			return s
		}
	}
}

func (paIDGenerator) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	if h, ok := hintOf(ctx); ok && h.traceID.IsValid() && h.spanID.IsValid() {
		return h.traceID, h.spanID
	}
	var t trace.TraceID
	for {
		_, _ = crand.Read(t[:])
		if t.IsValid() {
			break
		}
	}
	return t, randomSpanID()
}

func (paIDGenerator) NewSpanID(ctx context.Context, traceID trace.TraceID) trace.SpanID {
	if h, ok := hintOf(ctx); ok && h.traceID == traceID && h.spanID.IsValid() {
		return h.spanID
	}
	return randomSpanID()
}

// paSampler records a child of a sampled parent and a hinted sampled root.
// Everything else, including any span with no PA parent and no hint, is
// dropped.
type paSampler struct{}

var _ sdktrace.Sampler = paSampler{}

func (paSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	ts := trace.SpanContextFromContext(p.ParentContext).TraceState()
	if psc := trace.SpanContextFromContext(p.ParentContext); psc.IsValid() {
		if psc.IsSampled() {
			return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample, Tracestate: ts}
		}
		return sdktrace.SamplingResult{Decision: sdktrace.Drop, Tracestate: ts}
	}
	if h, ok := hintOf(p.ParentContext); ok && h.sampled {
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
	}
	return sdktrace.SamplingResult{Decision: sdktrace.Drop}
}

func (paSampler) Description() string { return "pa-stored-context" }
