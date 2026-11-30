package telemetry

import (
	"context"
	crand "crypto/rand"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type idHintKey struct{}

// idHint asks for fixed ids for exactly one span: the span started from the
// context WithIDs returned, whose parent is parent. A span started from a
// context derived from that span (its child) has a different parent, so it
// never inherits the ids.
type idHint struct {
	traceID trace.TraceID
	spanID  trace.SpanID
	parent  trace.SpanID // the parent's span id when WithIDs ran; zero for a root
	sampled bool
}

// WithIDs asks the next span started from the returned context, and only
// that span, to use the given ids, and to be sampled only when sampled is
// true. The hint is bound to the parent span in ctx (none for a root): a
// child of the hinted span sees a different parent and gets random ids. A
// hint is the only way a span without a parent is ever recorded.
func WithIDs(ctx context.Context, traceID [16]byte, spanID [8]byte, sampled bool) context.Context {
	return context.WithValue(ctx, idHintKey{}, idHint{
		traceID: traceID, spanID: spanID, sampled: sampled,
		parent: trace.SpanContextFromContext(ctx).SpanID(),
	})
}

// hintFor returns the hint in ctx when it was made for a span whose parent
// is the span in ctx now.
func hintFor(ctx context.Context) (idHint, bool) {
	h, ok := ctx.Value(idHintKey{}).(idHint)
	if !ok || h.parent != trace.SpanContextFromContext(ctx).SpanID() {
		return idHint{}, false
	}
	return h, true
}

type trustedKey struct{}

// TrustedParent returns a context whose parent is the remote span context
// sc, marked as a PA parent built from trusted state (a stored run context
// or a claim's trace_parent). paSampler records a child only under such a
// parent: a span context that reached ctx any other way is not followed.
// Build it on a fresh context (context.Background()), never on a request
// context, so a parent cannot leak into non-PA code.
func TrustedParent(ctx context.Context, sc trace.SpanContext) context.Context {
	ctx = trace.ContextWithRemoteSpanContext(ctx, sc)
	return context.WithValue(ctx, trustedKey{}, sc.TraceID())
}

func trusted(ctx context.Context, parent trace.SpanContext) bool {
	t, ok := ctx.Value(trustedKey{}).(trace.TraceID)
	return ok && t.IsValid() && t == parent.TraceID()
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
	if h, ok := hintFor(ctx); ok && h.traceID.IsValid() && h.spanID.IsValid() {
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
	if h, ok := hintFor(ctx); ok && h.traceID == traceID && h.spanID.IsValid() {
		return h.spanID
	}
	return randomSpanID()
}

// paSampler records:
//   - a child of a sampled parent that TrustedParent put in the context, or
//     of a span this provider recorded under one (the mark is inherited);
//   - a clean root (no parent at all) that carries a sampled hint.
//
// Everything else is dropped: a span with no PA parent and no hint, a
// child of any parent that did not come through TrustedParent, and a hint
// made for another parent.
type paSampler struct{}

var _ sdktrace.Sampler = paSampler{}

func (paSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	psc := trace.SpanContextFromContext(p.ParentContext)
	if psc.IsValid() {
		if psc.IsSampled() && trusted(p.ParentContext, psc) {
			return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample, Tracestate: psc.TraceState()}
		}
		return sdktrace.SamplingResult{Decision: sdktrace.Drop, Tracestate: psc.TraceState()}
	}
	if h, ok := hintFor(p.ParentContext); ok && h.sampled && h.parent == (trace.SpanID{}) {
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
	}
	return sdktrace.SamplingResult{Decision: sdktrace.Drop}
}

func (paSampler) Description() string { return "pa-stored-context" }
