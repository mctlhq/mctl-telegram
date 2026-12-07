// Package core is the transport-neutral part of the call pipeline: input
// validation, concurrency with callTimeout, the resolver and output
// validation (steps 6 to 9 of the contract, before the response bound).
package core

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// Outcome is a typed outcome. The set is closed; unauthorized, forbidden,
// upstream_error and egress_denied are reserved and never produced in S1a.
type Outcome string

const (
	OK               Outcome = "ok"
	InvalidInput     Outcome = "invalid_input"
	NotFound         Outcome = "not_found"
	QuotaExceeded    Outcome = "quota_exceeded"
	Timeout          Outcome = "timeout"
	ResponseTooLarge Outcome = "response_too_large"
	SchemaViolation  Outcome = "schema_violation"
	Internal         Outcome = "internal"
)

// Result is the outcome of one call; Data is set only for OK.
type Result struct {
	Outcome       Outcome
	Data          map[string]any
	Tool          string
	CorrelationID string
}

// ErrorText is the single text item of a tool-level error result.
func ErrorText(o Outcome, tool, correlationID string) string {
	m := map[string]string{"error": string(o)}
	if tool != "" {
		m["tool"] = tool
	}
	m["correlationId"] = correlationID
	b, _ := json.Marshal(m) // map keys are sorted; values are S1a-controlled
	return string(b)
}

// Core is one endpoint's call pipeline, bound to one verified revision.
type Core struct {
	Rev      *definition.Revision
	Resolver resolver.Resolver
	sem      chan struct{}
}

// New binds a pipeline to rev.
func New(rev *definition.Revision, res resolver.Resolver) *Core {
	return &Core{Rev: rev, Resolver: res, sem: make(chan struct{}, rev.Limits.MaxConcurrentCalls)}
}

// Call runs steps 6 to 9 for a tool the SDK has already accepted.
func (c *Core) Call(ctx context.Context, toolID string, args map[string]any) Result {
	tc := telemetry.FromContext(ctx)
	res := Result{CorrelationID: tc.CorrelationID}
	tool, ok := c.Rev.Tool(toolID)
	if !ok {
		res.Outcome = InvalidInput
		tc.SetOutcome(string(res.Outcome))
		return res
	}
	tc.SetTool(tool.ID)
	res.Tool = tool.ID
	finish := func(o Outcome) Result {
		res.Outcome = o
		res.Data = nil
		tc.SetOutcome(string(o))
		return res
	}

	// Step 6: input validation, zero resolver calls on failure.
	if args == nil {
		args = map[string]any{}
	}
	if tool.Input.Validate(args) != nil {
		return finish(InvalidInput)
	}

	// Step 7: non-blocking concurrency slot and the call timeout.
	select {
	case c.sem <- struct{}{}:
	default:
		return finish(QuotaExceeded)
	}
	cctx, cancel := context.WithTimeout(ctx, c.Rev.Limits.CallTimeout)
	defer cancel()

	// Step 8: resolver, in its own goroutine so a stuck resolver cannot
	// outlive callTimeout from the caller's point of view. The slot is held
	// until the resolver really returns. A panic is recovered here and its
	// value is discarded, never formatted.
	type reply struct {
		data     map[string]any
		err      error
		panicked bool
	}
	ch := make(chan reply, 1)
	go func() {
		defer func() { <-c.sem }()
		defer func() {
			if recover() != nil {
				ch <- reply{panicked: true}
			}
		}()
		d, err := c.Resolver.Resolve(cctx, c.Rev, tool, args)
		ch <- reply{data: d, err: err}
	}()
	var r reply
	select {
	case r = <-ch:
	case <-cctx.Done():
		return finish(Timeout)
	}
	switch {
	case r.panicked:
		return finish(Internal)
	case errors.Is(r.err, resolver.ErrNotFound):
		return finish(NotFound)
	case errors.Is(r.err, resolver.ErrInvalidInput):
		return finish(InvalidInput)
	case errors.Is(r.err, context.DeadlineExceeded):
		return finish(Timeout)
	case r.err != nil:
		return finish(Internal)
	}

	// Step 9a: output validation, no data on failure.
	if tool.Output.Validate(r.data) != nil {
		return finish(SchemaViolation)
	}
	res.Outcome = OK
	res.Data = r.data
	tc.SetOutcome(string(OK))
	if items, ok := r.data["items"].([]any); ok {
		tc.SetSize(0, int64(len(items)))
	}
	return res
}

// TooLarge is step 9b: the adapter measured the SDK-marshalled result and it
// exceeded maxResponseBytes.
func (c *Core) TooLarge(ctx context.Context, res Result) Result {
	tc := telemetry.FromContext(ctx)
	tc.SetOutcome(string(ResponseTooLarge))
	res.Outcome = ResponseTooLarge
	res.Data = nil
	return res
}
