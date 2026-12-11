// Package adapter holds what both SDK bindings share: the options and the
// response bound (step 9b).
package adapter

import (
	"context"
	"encoding/json"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/core"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// ProtocolVersion is the one pinned MCP protocol version.
const ProtocolVersion = "2025-11-25"

// Options are the per-SDK transport settings.
type Options struct {
	// RelaxHostProtection turns the SDK's DNS rebinding protection down so
	// that the fixture hosts are accepted (S1a-T2 second configuration).
	RelaxHostProtection bool
	Hosts               []string
}

// Built is an SDK-neutral tool result.
type Built struct {
	Text       string
	Structured map[string]any // nil for a tool-level error
	IsError    bool
}

// Finish converts a core result to a Built and applies the response bound:
// measure marshals the SDK's own result type and returns the byte length of
// the JSON-RPC result member.
func Finish(ctx context.Context, c *core.Core, res core.Result, measure func(Built) (int, error)) Built {
	tc := telemetry.FromContext(ctx)
	fail := func(r core.Result) Built {
		return Built{Text: core.ErrorText(r.Outcome, r.Tool, r.CorrelationID), IsError: true}
	}
	if res.Outcome != core.OK {
		return fail(res)
	}
	text, err := json.Marshal(res.Data)
	if err != nil {
		res.Outcome = core.Internal
		tc.SetOutcome(string(core.Internal))
		return fail(res)
	}
	b := Built{Text: string(text), Structured: res.Data}
	n, err := measure(b)
	if err != nil {
		res.Outcome = core.Internal
		tc.SetOutcome(string(core.Internal))
		return fail(res)
	}
	if n > c.Rev.Limits.MaxResponseBytes {
		return fail(c.TooLarge(ctx, res))
	}
	count := int64(0)
	if items, ok := res.Data["items"].([]any); ok {
		count = int64(len(items))
	}
	tc.SetSize(int64(n), count)
	return b
}
