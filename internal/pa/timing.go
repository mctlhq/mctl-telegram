package pa

// timing.go measures where a run's time goes: waiting for a worker, in the
// model, in tools. It only observes: it decides nothing, and a run it
// cannot see end to end is not reported at all.
//
// The run loop sees every boundary. A turn admission opens a model phase,
// a tool admission closes it and opens a tool phase, the recorded tool
// result closes that, and the reply closes the run. The state is in this
// replica's memory, so a run whose requests reach several replicas is
// observed by none of them: a phase is reported only when this replica saw
// both of its ends, never from one end and a guess.

import (
	"log/slog"
	"sync"
	"time"
)

// Run phases, the closed label set of the phase histogram
// (metrics.PARunPhases).
const (
	// PhaseQueue is from the job's creation to its claim.
	PhaseQueue = "queue"
	// PhaseModel is the time between a turn admission and the tool
	// admission or reply that follows it, summed over the run.
	PhaseModel = "model"
	// PhaseTool is the time between a tool admission and its recorded
	// result, summed over the run. Not reported for a run with no tool.
	PhaseTool = "tool"
	// PhaseRun is from the claim to the reply.
	PhaseRun = "run"
	// PhaseTotal is from the job's creation to the reply.
	PhaseTotal = "total"
	// PhaseDelivery is from the reply outbox row's creation to its
	// terminal send outcome (outbox.go). Not reported for a row whose
	// creation time is unknown.
	PhaseDelivery = "delivery"
)

// RunPhases is every phase label.
func RunPhases() []string {
	return []string{PhaseQueue, PhaseModel, PhaseTool, PhaseRun, PhaseTotal, PhaseDelivery}
}

// PhaseObserver records one phase duration (*metrics.Registry).
type PhaseObserver interface {
	ObservePARunPhase(phase string, d time.Duration)
}

// Unanswered outcomes, the closed label set of
// mctl_pa_run_unanswered_seconds (metrics.PARunUnansweredOutcomes).
const (
	UnansweredFailed       = "failed"
	UnansweredCancelled    = "cancelled"
	UnansweredLeaseExpired = "lease_expired"
)

// Completeness and reason, the closed label sets of
// mctl_pa_run_observations_total (metrics.PARunObservations).
const (
	ObsComplete = "complete"
	ObsPartial  = "partial"
	ObsMissing  = "missing"

	ObsReasonNone             = "none"
	ObsReasonTimerMissing     = "timer_missing"
	ObsReasonUnknownCreatedAt = "unknown_created_at"
	ObsReasonNoTraceContext   = "no_trace_context"
)

// RunObserver records the outcome of runs that ended without a reply and
// how completely each terminal run was observed (*metrics.Registry). A
// PhaseObserver that also implements it receives both.
type RunObserver interface {
	ObservePARunUnanswered(outcome string, d time.Duration)
	CountPARunObservation(completeness, reason string)
}

// timingKeep bounds how long an unfinished run's timing is kept. A run
// cannot outlive its lease, so anything older was stopped elsewhere.
const timingKeep = time.Hour

type timingPhase int

const (
	timingIdle timingPhase = iota
	timingModel
	timingTool
)

type runTiming struct {
	created, claimed, mark time.Time
	trace                  string // the job's stored traceparent
	phase                  timingPhase
	model, tool            time.Duration
	turns, tools           int
}

// close ends the open phase at now.
func (r *runTiming) close(now time.Time) {
	switch r.phase {
	case timingModel:
		r.model += now.Sub(r.mark)
	case timingTool:
		r.tool += now.Sub(r.mark)
	}
	r.phase = timingIdle
}

// runTimer times the runs this replica claimed.
type runTimer struct {
	obs PhaseObserver
	run RunObserver
	now func() time.Time

	mu   sync.Mutex
	runs map[int64]*runTiming // by job id
}

func newRunTimer(obs PhaseObserver, now func() time.Time) *runTimer {
	if obs == nil {
		return nil
	}
	t := &runTimer{obs: obs, now: now, runs: map[int64]*runTiming{}}
	t.run, _ = obs.(RunObserver)
	return t
}

// claimed starts timing job, created at created, and reports its wait.
func (t *runTimer) claimed(job int64, created time.Time, trace string) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	for id, r := range t.runs {
		if now.Sub(r.claimed) > timingKeep {
			delete(t.runs, id)
		}
	}
	t.runs[job] = &runTiming{created: created, claimed: now, trace: trace}
	t.mu.Unlock()
	if !created.IsZero() && !now.Before(created) {
		t.obs.ObservePARunPhase(PhaseQueue, now.Sub(created))
	}
}

// turn opens a model phase.
func (t *runTimer) turn(job int64) {
	t.step(job, timingModel)
}

// toolStart closes the model phase and opens a tool phase.
func (t *runTimer) toolStart(job int64) {
	t.step(job, timingTool)
}

// toolEnd closes the tool phase.
func (t *runTimer) toolEnd(job int64) {
	t.step(job, timingIdle)
}

func (t *runTimer) step(job int64, next timingPhase) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.runs[job]
	if !ok {
		return
	}
	r.close(now)
	r.phase, r.mark = next, now
	switch next {
	case timingModel:
		r.turns++
	case timingTool:
		r.tools++
	}
}

// classify says how completely a terminal run was observed. known is
// whether this replica holds the run's timing, trace the job's stored
// traceparent, created and claimed the boundaries of the wait.
func classify(known bool, trace string, created, claimed time.Time) (completeness, reason string) {
	switch {
	case traceIDOf(trace) == "":
		return ObsMissing, ObsReasonNoTraceContext
	case !known:
		return ObsPartial, ObsReasonTimerMissing
	case created.IsZero() || created.After(claimed):
		return ObsPartial, ObsReasonUnknownCreatedAt
	}
	return ObsComplete, ObsReasonNone
}

// count records one terminal observation.
func (t *runTimer) count(known bool, trace string, created, claimed time.Time) {
	if t.run != nil {
		c, r := classify(known, trace, created, claimed)
		t.run.CountPARunObservation(c, r)
	}
}

// replied reports the finished run. trace is the stored traceparent of the
// job row the reply finished. A job this replica never claimed has no
// timing here: it reports no phase, only a partial observation. Call it
// only after the conditional finish affected the row.
func (t *runTimer) replied(job int64, trace string) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	r, ok := t.runs[job]
	delete(t.runs, job)
	if ok {
		r.close(now)
	}
	t.mu.Unlock()
	if !ok {
		t.count(false, trace, time.Time{}, time.Time{})
		return
	}
	t.count(true, trace, r.created, r.claimed)
	run := now.Sub(r.claimed)
	t.obs.ObservePARunPhase(PhaseModel, r.model)
	if r.tools > 0 {
		t.obs.ObservePARunPhase(PhaseTool, r.tool)
	}
	t.obs.ObservePARunPhase(PhaseRun, run)
	// No principal and no text: ids and durations only. The wait and the
	// total are logged only when the creation time is usable, as in the
	// histogram: a zero or later creation time is unknown, not zero.
	attrs := []any{"job_id", job, "turns", r.turns, "tool_calls", r.tools,
		"model_ms", r.model.Milliseconds(), "tool_ms", r.tool.Milliseconds(), "run_ms", run.Milliseconds()}
	if id := traceIDOf(trace); id != "" {
		attrs = append(attrs, "trace_id", id)
	}
	if !r.created.IsZero() && !r.claimed.Before(r.created) {
		total := now.Sub(r.created)
		t.obs.ObservePARunPhase(PhaseTotal, total)
		attrs = append(attrs, "queue_ms", r.claimed.Sub(r.created).Milliseconds(), "total_ms", total.Milliseconds())
	}
	slog.Info("pa run timing", attrs...)
}

// ended records a run that reached a terminal state without a reply
// (outcome is an Unanswered* value). Call it only after the conditional
// terminal update affected the row. row points at the job row's stored
// traceparent (possibly empty) when the caller read the row, nil when it
// did not: the one kept at claim is used then.
func (t *runTimer) ended(job int64, outcome string, row *string) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	r, ok := t.runs[job]
	delete(t.runs, job)
	t.mu.Unlock()
	var trace string
	switch {
	case row != nil:
		trace = *row
	case ok:
		trace = r.trace
	}
	if !ok {
		if row == nil && t.run != nil {
			// Neither this replica's timing nor the row: the context is
			// unknown, which is not the same as absent.
			t.run.CountPARunObservation(ObsPartial, ObsReasonTimerMissing)
			return
		}
		t.count(false, trace, time.Time{}, time.Time{})
		return
	}
	t.count(true, trace, r.created, r.claimed)
	if t.run != nil {
		t.run.ObservePARunUnanswered(outcome, now.Sub(r.claimed))
	}
}

// endedUnissued records a run whose claim this request committed and then
// released, terminally, before the token was handed out (outcome is an
// Unanswered* value). The boundaries are held locally, so the observation
// is classified from them, never as timer_missing, and the duration runs
// from the claim to now. No queue phase is observed: the claim was never
// handed out. Call it only after the conditional release affected the row.
func (t *runTimer) endedUnissued(job int64, outcome, trace string, created, claimedAt time.Time) {
	if t == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	delete(t.runs, job)
	t.mu.Unlock()
	t.count(true, trace, created, claimedAt)
	if t.run != nil {
		t.run.ObservePARunUnanswered(outcome, now.Sub(claimedAt))
	}
}

// fenced forgets a run this request lost to another attempt or replica
// (or that is not terminal): it records no observation.
func (t *runTimer) fenced(job int64) {
	if t == nil {
		return
	}
	t.mu.Lock()
	delete(t.runs, job)
	t.mu.Unlock()
}

// traceID is the trace id kept at claim for job, "" when unknown.
func (t *runTimer) traceID(job int64) string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.runs[job]; ok {
		return traceIDOf(r.trace)
	}
	return ""
}

// timed reports how many runs are being timed (tests).
func (t *runTimer) timed() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.runs)
}
