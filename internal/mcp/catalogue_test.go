package mcp

import (
	"context"
	"slices"
	"sort"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/mcpui"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
)

func catalogueIdentity() *auth.Identity {
	return &auth.Identity{UserID: 1, Scopes: []string{"catalogue"}, Profile: toolprofile.CatalogueOnly}
}

// A catalogue-only credential is listed every tool but the profile-only
// ones, whatever its scopes.
func TestCatalogue_ToolsListIsTheWholeCatalogue(t *testing.T) {
	srv := fullSurfaceServer(&Server{})
	var want []string
	for name := range srv.ListTools() {
		if !toolprofile.ProfileOnly(name) {
			want = append(want, name)
		}
	}
	sort.Strings(want)
	got := listedToolNames(t, auth.With(context.Background(), catalogueIdentity()), srv)
	if !slices.Equal(got, want) {
		t.Fatalf("listed\n  %v\nwant\n  %v", got, want)
	}
}

// Every tools/call is refused, the tools that require no scope included.
func TestCatalogue_EveryToolCallIsRefused(t *testing.T) {
	srv := fullSurfaceServer(&Server{Store: newToolsTestStore(t)})
	ctx := auth.With(context.Background(), catalogueIdentity())
	noScope := 0
	for name := range srv.ListTools() {
		env := callRPC(t, ctx, srv, string(mcplib.MethodToolsCall), map[string]any{"name": name, "arguments": map[string]any{}})
		if toolprofile.ProfileOnly(name) {
			if env.Error == nil {
				t.Errorf("%s: profile-only tool was not rejected", name)
			}
			continue
		}
		if scopes, ok := toolScopes[name]; ok && len(scopes) == 0 {
			noScope++
		}
		res := callToolAs(t, srv, catalogueIdentity(), name, map[string]any{})
		if !res.IsError || res.text() != catalogueDeniedMessage {
			t.Errorf("%s: isError=%v text=%q, want the catalogue refusal", name, res.IsError, res.text())
		}
	}
	if noScope == 0 {
		t.Fatal("no tool without a scope requirement was exercised")
	}
}

func TestCatalogue_ResourceReadIsRefused(t *testing.T) {
	srv := fullSurfaceServer(&Server{})
	for _, uri := range []string{mcpui.ResourceURI, mcpui.DashboardResourceURI, mcpui.WorkspaceResourceURI, mcpui.AudienceResourceURI} {
		env := callRPC(t, auth.With(context.Background(), catalogueIdentity()), srv, string(mcplib.MethodResourcesRead), map[string]any{"uri": uri})
		if env.Error == nil {
			t.Errorf("resources/read %s answered a catalogue credential", uri)
		}
	}
}

// A portal's catalogue sync is not a user connecting.
func TestCatalogue_NoFirstCallRecorded(t *testing.T) {
	rec := &countingFirstCall{}
	s := &Server{FirstCall: rec}
	s.recordFirstCall(auth.With(context.Background(), catalogueIdentity()))
	if rec.n != 0 {
		t.Fatalf("catalogue identity recorded %d first calls", rec.n)
	}
	s.recordFirstCall(auth.With(context.Background(), &auth.Identity{UserID: 1}))
	if rec.n != 1 {
		t.Fatalf("ordinary identity recorded %d first calls, want 1", rec.n)
	}
}

type countingFirstCall struct{ n int }

func (c *countingFirstCall) Called(context.Context, int64, string) { c.n++ }
