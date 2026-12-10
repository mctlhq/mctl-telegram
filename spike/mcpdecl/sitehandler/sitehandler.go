// Package sitehandler is option A of mctlhq/.github#450, kept only to be
// measured: a hand-written handler for catalog A on its own route, written
// directly against mcp-go v1.7.0 with no definition, loader, digests or
// pipeline. It carries none of the contract's controls unless coded here.
package sitehandler

import (
	"context"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type project struct {
	name, title, summary string
	links                []string
}

var projects = []project{
	{"alpha", "Alpha (catalog A)", "Synthetic project alpha as catalog A describes it.", []string{"https://catalog-a.example.test/projects/alpha"}},
	{"beta", "Beta (catalog A)", "", []string{}},
}

// Hooks let tests observe or break the hand-written handler.
type Hooks struct {
	BeforeResolve func()
}

// New returns the stateless Streamable HTTP handler for the site route.
func New(h Hooks) http.Handler {
	srv := server.NewMCPServer("site-catalog-a", "0", server.WithToolCapabilities(false))
	srv.AddTool(mcp.NewTool("catalog_list_projects",
		mcp.WithDescription("List public projects with their evidence links."),
		mcp.WithString("cursor", mcp.MaxLength(128)),
	), func(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if h.BeforeResolve != nil {
			h.BeforeResolve()
		}
		items := make([]any, 0, len(projects))
		for _, p := range projects {
			items = append(items, map[string]any{"name": p.name, "title": p.title, "links": p.links})
		}
		return mcp.NewToolResultStructured(map[string]any{"items": items}, "projects"), nil
	})
	srv.AddTool(mcp.NewTool("catalog_get_project",
		mcp.WithDescription("Get one public project by its name."),
		mcp.WithString("name", mcp.Required(), mcp.Pattern("^[a-z0-9-]{1,64}$")),
	), func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if h.BeforeResolve != nil {
			h.BeforeResolve()
		}
		name, err := req.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError("invalid_input"), nil
		}
		for _, p := range projects {
			if p.name == name {
				return mcp.NewToolResultStructured(map[string]any{
					"name": p.name, "title": p.title, "summary": p.summary, "links": p.links,
				}, p.title), nil
			}
		}
		return mcp.NewToolResultError("not_found"), nil
	})
	return server.NewStreamableHTTPServer(srv, server.WithStateLess(true))
}
