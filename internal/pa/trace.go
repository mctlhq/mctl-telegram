package pa

// trace.go is the server-generated correlation context of a PA run: a W3C
// traceparent made when the job is queued, stored on the job row, and
// carried to the worker only as an attempt-scoped child. It is a
// correlation key for logs and spans, never an authority: no inbound
// traceparent, tracestate or baggage is read anywhere in the PA, and the
// run-loop handlers take the context only from the job row the verified
// pa-job token names.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	mrand "math/rand/v2"
)

// traceParentLen is len("00-" + 32 hex + "-" + 16 hex + "-" + 2 hex).
const traceParentLen = 55

// TracingConfig says whether new jobs may be sampled (PA_TRACING_ENABLED,
// PA_TRACE_SAMPLE_RATIO). The zero value samples nothing.
type TracingConfig struct {
	Enabled bool
	// Ratio is the share of jobs sampled, in [0,1].
	Ratio float64
	// Draw returns a number in [0,1). Optional; defaults to math/rand/v2.
	Draw func() float64
}

// sampled makes the per-job sampling decision. It is never a constant: it
// is false whenever tracing is disabled.
func (t TracingConfig) sampled() bool {
	if !t.Enabled || !(t.Ratio > 0) {
		return false
	}
	if t.Ratio >= 1 {
		return true
	}
	draw := t.Draw
	if draw == nil {
		draw = mrand.Float64
	}
	return draw() < t.Ratio
}

// traceCtx is a parsed traceparent.
type traceCtx struct {
	traceID [16]byte
	spanID  [8]byte
	sampled bool
}

func zero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

func (c traceCtx) format(span [8]byte) string {
	flags := "00"
	if c.sampled {
		flags = "01"
	}
	return "00-" + hex.EncodeToString(c.traceID[:]) + "-" + hex.EncodeToString(span[:]) + "-" + flags
}

// TraceID is the 32-character lower-case hex trace id.
func (c traceCtx) TraceID() string { return hex.EncodeToString(c.traceID[:]) }

// newRunContext returns a fresh traceparent whose ids come from
// crypto/rand and are never all-zero. sampled sets the flag.
func newRunContext(sampled bool) string {
	var c traceCtx
	c.sampled = sampled
	for zero(c.traceID[:]) {
		_, _ = rand.Read(c.traceID[:])
	}
	for zero(c.spanID[:]) {
		_, _ = rand.Read(c.spanID[:])
	}
	return c.format(c.spanID)
}

func lowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// parseRunContext parses exactly 55 characters: version 00, lower-case
// hex, non-zero trace and span ids, flags 00 or 01. It never panics.
func parseRunContext(s string) (traceCtx, bool) {
	var c traceCtx
	if len(s) != traceParentLen || s[:3] != "00-" || s[35] != '-' || s[52] != '-' {
		return c, false
	}
	tid, sid, flags := s[3:35], s[36:52], s[53:]
	if !lowerHex(tid) || !lowerHex(sid) || !lowerHex(flags) {
		return c, false
	}
	switch flags {
	case "00":
	case "01":
		c.sampled = true
	default:
		return traceCtx{}, false
	}
	_, _ = hex.Decode(c.traceID[:], []byte(tid))
	_, _ = hex.Decode(c.spanID[:], []byte(sid))
	if zero(c.traceID[:]) || zero(c.spanID[:]) {
		return traceCtx{}, false
	}
	return c, true
}

// attemptSpanID derives the span id of one attempt: the first 8 bytes of
// SHA-256(traceID || rootSpanID || uint32be(attempt)), never all-zero. Every
// process derives the same id for the same attempt.
func attemptSpanID(traceID [16]byte, rootSpanID [8]byte, attempt int) [8]byte {
	h := sha256.New()
	h.Write(traceID[:])
	h.Write(rootSpanID[:])
	var a [4]byte
	binary.BigEndian.PutUint32(a[:], uint32(attempt))
	h.Write(a[:])
	var out [8]byte
	copy(out[:], h.Sum(nil))
	if zero(out[:]) {
		out[7] = 1
	}
	return out
}

// attemptParent is the attempt-scoped traceparent handed to the worker:
// the job's trace id and flags, with the attempt's own span id. The stored
// root context never leaves the server.
func (c traceCtx) attemptParent(attempt int) string {
	return c.format(attemptSpanID(c.traceID, c.spanID, attempt))
}

// traceIDOf returns the trace id of a stored context, or "" when it is
// empty or unparsable.
func traceIDOf(stored string) string {
	c, ok := parseRunContext(stored)
	if !ok {
		return ""
	}
	return c.TraceID()
}
