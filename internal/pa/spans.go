package pa

// spans.go emits the PA trace spans (Phase B of #1566). Every span is
// retroactive: started and ended in one call with explicit timestamps, so no
// span object outlives a request and nothing here waits on export. Every
// parent comes from trusted state: the job row the verified pa-job token
// names, the row a conditional terminal update returned, or the state this
// process kept at claim. A request header is never read. Nothing here
// returns an error or changes a PA decision; a tracing failure is swallowed.
//
// Attributes are set only through runAttrs, a closed allowlist with typed
// setters. No message text, id of a person or chat, token, model name, token
// count, cost or error string is ever set, and RecordError is never called.

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

// Span names.
const (
	SpanJob      = "pa.job"
	SpanUpdate   = "pa.update"
	SpanQueue    = "pa.queue"
	SpanAttempt  = "pa.attempt"
	SpanTurn     = "pa.turn"
	SpanTool     = "pa.tool.dispatch"
	SpanMCPCall  = "pa.mcp.call"
	SpanReply    = "pa.reply"
	SpanDelivery = "pa.delivery"
)

// Attribute keys: the whole allowlist.
const (
	AttrJobID         = "mctl.pa.job_id"
	AttrAttempt       = "mctl.pa.attempt"
	AttrOutcome       = "mctl.pa.outcome"
	AttrFailureReason = "mctl.pa.failure_reason"
	AttrResult        = "mctl.pa.result"
	AttrPhase         = "mctl.pa.phase"
	AttrToolServer    = "mctl.pa.tool.server"
	AttrToolName      = "mctl.pa.tool.name"
	AttrStreaming     = "mctl.pa.streaming"
	AttrObservation   = "mctl.pa.observation"
)

// RunAttrKeys is the closed set of attribute keys a PA span may carry.
func RunAttrKeys() []string {
	return []string{AttrJobID, AttrAttempt, AttrOutcome, AttrFailureReason, AttrResult, AttrPhase,
		AttrToolServer, AttrToolName, AttrStreaming, AttrObservation}
}

// Span outcomes (closed).
var spanOutcomes = []string{"replied", "failed", "cancelled", "lease_expired"}

// Span results (closed): the per-span sets, plus the worker's PAResult*
// values, which share the key.
const (
	ResultAdmitted        = "admitted"
	ResultRefused         = "refused"
	ResultFenced          = "fenced"
	ResultAccepted        = "accepted"
	ResultOK              = "ok"
	ResultDenied          = "denied"
	ResultError           = "error"
	ResultTimeout         = "timeout"
	ResultApprovalPending = "approval_pending"
	ResultReleased        = "released"
	ResultSent            = "sent"
	ResultNotSent         = "not_sent"
)

var spanResults = []string{ResultAdmitted, ResultRefused, ResultFenced, ResultAccepted, ResultOK, ResultDenied,
	ResultError, ResultTimeout, ResultApprovalPending, ResultReleased, ResultSent, ResultNotSent}

// runAttrs builds the attributes of one span. A closed-set setter drops a
// value outside its set; there is no free-form string setter.
type runAttrs struct{ kv []attribute.KeyValue }

func (a *runAttrs) jobID(id int64) *runAttrs {
	if id > 0 {
		a.kv = append(a.kv, attribute.Int64(AttrJobID, id))
	}
	return a
}

func (a *runAttrs) attempt(n int) *runAttrs {
	if n > 0 {
		a.kv = append(a.kv, attribute.Int(AttrAttempt, n))
	}
	return a
}

func (a *runAttrs) closed(key, v string, set []string) *runAttrs {
	if slices.Contains(set, v) {
		a.kv = append(a.kv, attribute.String(key, v))
	}
	return a
}

func (a *runAttrs) outcome(v string) *runAttrs { return a.closed(AttrOutcome, v, spanOutcomes) }
func (a *runAttrs) result(v string) *runAttrs  { return a.closed(AttrResult, v, spanResults) }
func (a *runAttrs) phase(v string) *runAttrs   { return a.closed(AttrPhase, v, RunPhases()) }

func (a *runAttrs) failureReason(r jobs.FailureReason) *runAttrs {
	if r.Valid() {
		a.kv = append(a.kv, attribute.String(AttrFailureReason, string(r)))
	}
	return a
}

func (a *runAttrs) observation(partial bool) *runAttrs {
	v := ObsComplete
	if partial {
		v = ObsPartial
	}
	a.kv = append(a.kv, attribute.String(AttrObservation, v))
	return a
}

// tool sets the server and tool of a "server/tool" name the catalog pin
// admits (known); anything else is "other".
func (a *runAttrs) tool(name string, known bool) *runAttrs {
	server, tool := "other", "other"
	if known {
		if s, t, ok := strings.Cut(name, "/"); ok {
			server, tool = s, t
		}
	}
	a.kv = append(a.kv, attribute.String(AttrToolServer, server), attribute.String(AttrToolName, tool))
	return a
}

type spanKind int

const (
	kindJob         spanKind = iota // root: the stored root span id
	kindAttempt                     // attemptSpanID, under the job
	kindUnderJob                    // child of pa.job
	kindUnderAttept                 // child of pa.attempt
	kindUnderTool                   // child of a pa.tool.dispatch span
)

// spanRun is what this process kept at claim for one job.
type spanRun struct {
	tc               traceCtx
	attempt          int
	created, claimed time.Time
	toolStart        time.Time
	toolName         string
	toolKnown        bool
	toolSpan         [8]byte // span id pre-assigned to the open pa.tool.dispatch
}

// runSpans builds every PA span. A nil *runSpans records nothing.
type runSpans struct {
	tr   trace.Tracer
	mu   sync.Mutex
	runs map[int64]*spanRun
}

func newRunSpans(tr trace.Tracer) *runSpans {
	if tr == nil {
		return nil
	}
	return &runSpans{tr: tr, runs: map[int64]*spanRun{}}
}

func (s *runSpans) enabled() bool { return s != nil }

// emit records one finished span. It never fails and never blocks.
func (s *runSpans) emit(tc traceCtx, kind spanKind, attempt int, name string, start, end time.Time, a *runAttrs, errored bool) {
	s.emitWith(tc, kind, attempt, name, start, end, a, errored, [8]byte{}, [8]byte{})
}

// emitWith is emit with an explicit parent span id (kindUnderTool) and an
// optional own span id.
func (s *runSpans) emitWith(tc traceCtx, kind spanKind, attempt int, name string, start, end time.Time, a *runAttrs, errored bool, parent, self [8]byte) {
	if s == nil || !tc.sampled {
		return
	}
	defer func() { _ = recover() }()
	// Every parent is built here, on a fresh context, from the stored run
	// context: the sampler follows only such a parent.
	remote := func(span [8]byte) context.Context {
		return telemetry.TrustedParent(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: tc.traceID, SpanID: span, TraceFlags: trace.FlagsSampled, Remote: true,
		}))
	}
	var ctx context.Context
	switch kind {
	case kindJob:
		ctx = telemetry.WithIDs(context.Background(), tc.traceID, tc.spanID, true)
	case kindAttempt:
		ctx = telemetry.WithIDs(remote(tc.spanID), tc.traceID, attemptSpanID(tc.traceID, tc.spanID, attempt), true)
	case kindUnderAttept:
		ctx = remote(attemptSpanID(tc.traceID, tc.spanID, attempt))
		if !zero(self[:]) {
			ctx = telemetry.WithIDs(ctx, tc.traceID, self, true)
		}
	case kindUnderTool:
		if zero(parent[:]) {
			return
		}
		ctx = remote(parent)
	default:
		ctx = remote(tc.spanID)
	}
	if start.IsZero() || end.Before(start) {
		start = end
	}
	var kv []attribute.KeyValue
	if a != nil {
		kv = a.kv
	}
	_, sp := s.tr.Start(ctx, name, trace.WithTimestamp(start), trace.WithAttributes(kv...))
	if errored {
		sp.SetStatus(codes.Error, "")
	}
	sp.End(trace.WithTimestamp(end))
}

// resolve returns the context of job: the row's when stored is usable, else
// the one kept at claim. ok is false for no usable context or flag 00.
func (s *runSpans) resolve(job int64, stored string) (traceCtx, *spanRun, bool) {
	if s == nil {
		return traceCtx{}, nil, false
	}
	var run *spanRun
	s.mu.Lock()
	if r, ok := s.runs[job]; ok {
		c := *r
		run = &c
	}
	s.mu.Unlock()
	if tc, ok := parseRunContext(stored); ok {
		return tc, run, tc.sampled
	}
	if run != nil {
		return run.tc, run, run.tc.sampled
	}
	return traceCtx{}, nil, false
}

func (s *runSpans) forget(job int64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	delete(s.runs, job)
	s.mu.Unlock()
}

// claimed keeps the claim of a handed-out token and records pa.queue.
func (s *runSpans) claimed(job int64, stored string, attempt int, created, at time.Time) {
	if s == nil {
		return
	}
	tc, ok := parseRunContext(stored)
	if !ok || !tc.sampled {
		return
	}
	s.mu.Lock()
	for id, r := range s.runs {
		if at.Sub(r.claimed) > timingKeep {
			delete(s.runs, id)
		}
	}
	s.runs[job] = &spanRun{tc: tc, attempt: attempt, created: created, claimed: at}
	s.mu.Unlock()
	start := created
	if start.IsZero() || start.After(at) {
		start = at
	}
	s.emit(tc, kindUnderJob, attempt, SpanQueue, start, at, new(runAttrs).jobID(job).attempt(attempt).observation(created.IsZero() || created.After(at)), false)
}

// step records one request-scoped child of the attempt.
func (s *runSpans) step(job int64, stored string, attempt int, name string, start, end time.Time, a *runAttrs, errored bool) {
	tc, _, ok := s.resolve(job, stored)
	if !ok {
		return
	}
	s.emit(tc, kindUnderAttept, attempt, name, start, end, a.jobID(job).attempt(attempt), errored)
}

// toolSpanOf returns the span id pre-assigned to job's open tool dispatch.
func (s *runSpans) toolSpanOf(job int64) [8]byte {
	if s == nil {
		return [8]byte{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.runs[job]; ok && !r.toolStart.IsZero() {
		return r.toolSpan
	}
	return [8]byte{}
}

// stepResult maps the error of a refused step to a closed result.
func stepResult(err error) string {
	switch {
	case err == nil:
		return ResultAdmitted
	case isStale(err):
		return ResultFenced
	}
	return ResultRefused
}

func isStale(err error) bool {
	return errors.Is(err, jobs.ErrNotFound) || errors.Is(err, jobs.ErrStale)
}

// finish records the end of an attempt and, when terminal, of the job. The
// caller owns it: only the call whose conditional update affected the row.
// created and claimedAt are used when this process holds no claim state.
func (s *runSpans) finish(job int64, stored string, attempt int, created, claimedAt, end time.Time, terminal bool, outcome string, reason jobs.FailureReason) {
	tc, run, ok := s.resolve(job, stored)
	if !ok {
		s.forget(job)
		return
	}
	if attempt == 0 && run != nil {
		attempt = run.attempt
	}
	partial := true
	start := end
	if run != nil && run.attempt == attempt && !run.claimed.IsZero() {
		start, partial = run.claimed, false
		if created.IsZero() {
			created = run.created
		}
	} else if !claimedAt.IsZero() {
		start, partial = claimedAt, false
	}
	s.forget(job)
	aa := new(runAttrs).jobID(job).attempt(attempt).observation(partial)
	if terminal {
		aa.outcome(outcome).failureReason(reason)
	} else {
		aa.result(ResultReleased)
	}
	if attempt > 0 {
		s.emit(tc, kindAttempt, attempt, SpanAttempt, start, end, aa, terminal && outcome != "replied")
	}
	if !terminal {
		return
	}
	jstart := created
	jpartial := created.IsZero() || created.After(end)
	if jpartial {
		jstart = end
	}
	s.emit(tc, kindJob, 0, SpanJob, jstart, end,
		new(runAttrs).jobID(job).outcome(outcome).failureReason(reason).observation(jpartial), outcome != "replied")
}

// tool state: set at admission, closed at the recorded result.
func (s *runSpans) toolAdmitted(job int64, name string, known bool, at time.Time) {
	if s == nil {
		return
	}
	var id [8]byte
	for zero(id[:]) {
		_, _ = rand.Read(id[:])
	}
	s.mu.Lock()
	if r, ok := s.runs[job]; ok {
		r.toolStart, r.toolName, r.toolKnown, r.toolSpan = at, name, known, id
	}
	s.mu.Unlock()
}

func (s *runSpans) toolDone(job int64, stored string, attempt int, result string, end time.Time) {
	if s == nil {
		return
	}
	var start time.Time
	var name string
	var known bool
	var self [8]byte
	s.mu.Lock()
	if r, ok := s.runs[job]; ok {
		start, name, known, self = r.toolStart, r.toolName, r.toolKnown, r.toolSpan
		r.toolStart = time.Time{}
	}
	s.mu.Unlock()
	if start.IsZero() {
		return
	}
	tc, _, ok := s.resolve(job, stored)
	if !ok {
		return
	}
	a := new(runAttrs).jobID(job).attempt(attempt).result(result).tool(name, known)
	errored := result != ResultOK && result != ResultApprovalPending
	s.emitWith(tc, kindUnderAttept, attempt, SpanTool, start, end, a, errored, [8]byte{}, self)
}

// RecordMCPCall records the connector's downstream call of an admitted tool
// call (pa.mcp.call). result is one of ok, error, timeout.
func (l *RunLoop) RecordMCPCall(job PAJob, name, result string, start, end time.Time) {
	if l.spans == nil || !job.ref.Valid() {
		return
	}
	known := l.readTools[name] || l.approveTools[name]
	tc, _, ok := l.spans.resolve(job.ref.JobID, "")
	if !ok {
		return
	}
	a := new(runAttrs).jobID(job.ref.JobID).attempt(job.ref.Attempt).result(result).tool(name, known)
	l.spans.emitWith(tc, kindUnderTool, job.ref.Attempt, SpanMCPCall, start, end, a, result != ResultOK,
		l.spans.toolSpanOf(job.ref.JobID), [8]byte{})
}

// RecordToolOutcome closes the pa.tool.dispatch span of an admitted call
// with what became of it: ok, error, timeout, fenced, refused, denied or
// approval_pending. A span already closed (fenced by StillRunning) is left
// as it is.
func (l *RunLoop) RecordToolOutcome(job PAJob, result string) {
	if l.spans == nil || !job.ref.Valid() {
		return
	}
	l.spans.toolDone(job.ref.JobID, "", job.ref.Attempt, result, l.now())
}

// toolKnown reports whether name is a tool the catalog pin admits.
func (l *RunLoop) toolKnown(name string) bool { return l.readTools[name] || l.approveTools[name] }

// deliveryTraceReadTimeout bounds the pa.delivery context read.
const deliveryTraceReadTimeout = 250 * time.Millisecond

// traceContextReader is the optional store read behind pa.delivery.
type traceContextReader interface {
	PAJobTraceContext(ctx context.Context, jobID int64) (string, error)
}

// spanDelivery records pa.delivery for a job's reply row, at the point the
// delivery phase is observed. It reads the stored context only when tracing
// is on.
func (l *RunLoop) spanDelivery(ctx context.Context, it jobs.OutboxItem, status jobs.OutboxStatus) {
	if l.spans == nil || it.Kind != jobs.OutboxReply || it.JobID <= 0 || it.CreatedAt.IsZero() {
		return
	}
	result := ResultNotSent
	switch status {
	case jobs.OutboxSent:
		result = ResultSent
	case jobs.OutboxFailed, jobs.OutboxDropped, jobs.OutboxUnknown:
	default:
		return
	}
	r, ok := l.store.(traceContextReader)
	if !ok {
		return
	}
	// Bounded: this read runs on the delivery path, and a slow store must
	// not hold a delivery up for a span.
	rctx, cancel := context.WithTimeout(ctx, deliveryTraceReadTimeout)
	stored, err := r.PAJobTraceContext(rctx, it.JobID)
	cancel()
	if err != nil {
		return
	}
	tc, ok := parseRunContext(stored)
	if !ok {
		return
	}
	l.spans.emit(tc, kindUnderJob, 0, SpanDelivery, it.CreatedAt, l.now(),
		new(runAttrs).jobID(it.JobID).result(result), result != ResultSent)
}

// spanUpdate records pa.update for the run an update queued, after the
// update committed.
func (l *RunLoop) spanUpdate(ctx context.Context) {
	if l.spans == nil {
		return
	}
	s, ok := ctx.Value(postCommitKey{}).(*postCommitSlot)
	if !ok || s == nil || s.runTrace == "" {
		return
	}
	tc, ok := parseRunContext(s.runTrace)
	if !ok {
		return
	}
	l.spans.emit(tc, kindUnderJob, 0, SpanUpdate, s.started, time.Now(), new(runAttrs).result(ResultAccepted), false)
}

// spanFinish is runSpans.finish with the loop's clock.
func (l *RunLoop) spanFinish(job int64, stored string, attempt int, created, claimedAt time.Time, terminal bool, outcome string, reason jobs.FailureReason) {
	if l.spans == nil {
		return
	}
	l.spans.finish(job, stored, attempt, created, claimedAt, l.now(), terminal, outcome, reason)
}

// spanRelease records a release before the token was handed out.
func (l *RunLoop) spanRelease(ref jobs.Ref, stored string, claim *unissued, terminal bool, outcome string, reason jobs.FailureReason) {
	if l.spans == nil {
		return
	}
	var created, at time.Time
	if claim != nil {
		created, at = claim.created, claim.at
	}
	l.spans.finish(ref.JobID, stored, ref.Attempt, created, at, l.now(), terminal, outcome, reason)
}
