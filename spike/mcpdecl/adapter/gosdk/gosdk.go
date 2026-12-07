// Package gosdk binds a core pipeline to the official go-sdk v1.9.0.
package gosdk

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/adapter"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/core"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// New returns a stateless, JSON-response Streamable HTTP handler for c.
func New(c *core.Core, tel *telemetry.Telemetry, opt adapter.Options) http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: "mcpdecl-" + c.Rev.Endpoint, Version: "0"}, &mcp.ServerOptions{
		Logger:                    tel.SDKLogger(),
		SupportedProtocolVersions: []string{adapter.ProtocolVersion},
	})
	for _, t := range c.Rev.Tools {
		id := t.ID
		srv.AddTool(&mcp.Tool{
			Name:         id,
			Description:  t.Description,
			InputSchema:  json.RawMessage(t.InputRaw),
			OutputSchema: json.RawMessage(t.OutputRaw),
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handle(ctx, c, id, req), nil
		})
	}
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		Logger:                     tel.SDKLogger(),
		DisableLocalhostProtection: opt.RelaxHostProtection,
	})
}

func toResult(b adapter.Built) *mcp.CallToolResult {
	r := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: b.Text}}, IsError: b.IsError}
	if b.Structured != nil {
		r.StructuredContent = b.Structured
	}
	return r
}

func handle(ctx context.Context, c *core.Core, id string, req *mcp.CallToolRequest) *mcp.CallToolResult {
	var args map[string]any
	if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
		v, err := canon.DecodeJSON(req.Params.Arguments)
		m, ok := v.(map[string]any)
		if err != nil || !ok {
			args = map[string]any{"\x00invalid": true} // fails input validation
		} else {
			args = m
		}
	}
	res := c.Call(ctx, id, args)
	b := adapter.Finish(ctx, c, res, func(b adapter.Built) (int, error) {
		out, err := json.Marshal(toResult(b))
		return len(out), err
	})
	return toResult(b)
}
