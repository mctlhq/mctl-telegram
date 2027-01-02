package mcp

import (
	"context"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
)

// A catalogue-only credential (toolprofile.CatalogueOnly, minted by
// internal/oauth for an MCP portal's admin registration) may list the tools
// and do nothing else. Listing ignores the scope filter; every tools/call is
// refused, including tools that require no scope, and so is resources/read.

// catalogueOnly reports whether id is a catalogue-only credential.
func catalogueOnly(id *auth.Identity) bool {
	return id != nil && id.Profile == toolprofile.CatalogueOnly
}

const catalogueDeniedMessage = "this connection can only list the tool catalogue; it cannot call tools"

// catalogueTools is the list a catalogue-only caller is shown: every tool
// except the ones that exist only inside a profile.
func catalogueTools(tools []mcplib.Tool) []mcplib.Tool {
	out := make([]mcplib.Tool, 0, len(tools))
	for _, t := range tools {
		if !toolprofile.ProfileOnly(t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// catalogueCallGuard is the tools/call half: mcp-go runs the list filter on
// tools/call too, so a tool the catalogue lists would otherwise be callable.
// It runs inside recordToolCall, so the refusal is recorded.
func (s *Server) catalogueCallGuard(next mcpserver.ToolHandlerFunc) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		if catalogueOnly(auth.From(ctx)) {
			hintReason(ctx, ReasonProfileDenied)
			return mcplib.NewToolResultError(catalogueDeniedMessage), nil
		}
		return next(ctx, req)
	}
}
