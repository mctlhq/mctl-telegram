// Package mcpgo binds a core pipeline to mcp-go v1.7.0.
package mcpgo

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/adapter"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/core"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// New returns a stateless Streamable HTTP handler with JSON responses for c.
// mcp-go's WithRecovery is deliberately not used: it puts the panic text in
// the error.
func New(c *core.Core, tel *telemetry.Telemetry, opt adapter.Options) http.Handler {
	srv := server.NewMCPServer("mcpdecl-"+c.Rev.Endpoint, "0",
		server.WithLogger(tel.SDKLogger()),
		server.WithToolCapabilities(false),
	)
	for _, t := range c.Rev.Tools {
		id := t.ID
		srv.AddTool(mcp.Tool{
			Name:            id,
			Description:     t.Description,
			RawInputSchema:  json.RawMessage(t.InputRaw),
			RawOutputSchema: json.RawMessage(t.OutputRaw),
		}, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handle(ctx, c, id, req), nil
		})
	}
	opts := []server.StreamableHTTPOption{
		server.WithStateLess(true),
		server.WithStreamableHTTPLogger(tel.SDKLogger()),
	}
	if opt.RelaxHostProtection {
		opts = append(opts, server.WithAllowedHosts(opt.Hosts...))
	}
	return server.NewStreamableHTTPServer(srv, opts...)
}

func toResult(b adapter.Built) *mcp.CallToolResult {
	r := &mcp.CallToolResult{Content: []mcp.Content{mcp.TextContent{Type: "text", Text: b.Text}}, IsError: b.IsError}
	if b.Structured != nil {
		r.StructuredContent = b.Structured
	}
	return r
}

func handle(ctx context.Context, c *core.Core, id string, req mcp.CallToolRequest) *mcp.CallToolResult {
	var args map[string]any
	switch raw := req.GetRawArguments().(type) {
	case nil:
	case json.RawMessage:
		if len(raw) > 0 {
			v, err := canon.DecodeJSON(raw)
			m, ok := v.(map[string]any)
			if err != nil || !ok {
				args = map[string]any{"\x00invalid": true} // fails input validation
			} else {
				args = m
			}
		}
	case map[string]any:
		args = raw
	default:
		args = map[string]any{"\x00invalid": true}
	}
	res := c.Call(ctx, id, args)
	b := adapter.Finish(ctx, c, res, func(b adapter.Built) (int, error) {
		out, err := json.Marshal(toResult(b))
		return len(out), err
	})
	return toResult(b)
}
