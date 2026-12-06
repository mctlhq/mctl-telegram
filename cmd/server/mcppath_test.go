package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/config"
)

func recordPath(t *testing.T, h func(http.Handler) http.Handler, target string) (int, string) {
	t.Helper()
	var seen string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	h(next).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, target, nil))
	return rec.Code, seen
}

func TestCanonicalMCPPathStripsInvisibleSuffix(t *testing.T) {
	wrap := func(next http.Handler) http.Handler { return canonicalMCPPath("/mcp", next) }
	for _, tc := range []struct {
		name, target, want string
	}{
		// the exact request line from the 2026-11-28 report
		{"chatgpt entity markers", "/mcp%EE%80%80DIL0%EE%80%81%EE%80%80DIL1%EE%80%81", "/mcp"},
		{"metadata alias", "/.well-known/oauth-protected-resource/mcp%EE%80%80DIL0%EE%80%81", "/.well-known/oauth-protected-resource/mcp"},
		{"zero width space", "/mcp%E2%80%8B", "/mcp"},
		{"byte order mark", "/mcp%EF%BB%BF", "/mcp"},
		{"lone private use", "/mcp%EE%80%82", "/mcp"},
		{"no-break space", "/mcp%C2%A0", "/mcp"},
		{"marker then newline", "/mcp%EE%80%80DIL0%EE%80%81%0A", "/mcp"},
		{"clean path untouched", "/mcp", "/mcp"},
		{"plain suffix untouched", "/mcpx", "/mcpx"},
		{"sub path untouched", "/mcp/x", "/mcp/x"},
		{"ascii space alone untouched", "/mcp%20", "/mcp "},
		{"bare label untouched", "/mcpDIL0", "/mcpDIL0"},
		{"label after marker pair untouched", "/mcp%EE%80%80DIL0%EE%80%81x", "/mcp\ue000DIL0\ue001x"},
		{"unclosed marker untouched", "/mcp%EE%80%80DIL0", "/mcp\ue000DIL0"},
		{"close without open untouched", "/mcp%EE%80%81", "/mcp\ue001"},
		{"nested marker untouched", "/mcp%EE%80%80%EE%80%80%EE%80%81", "/mcp\ue000\ue000\ue001"},
		{"label too long untouched", "/mcp%EE%80%80ABCDEFGHIJKLMNOPQ%EE%80%81", "/mcp\ue000ABCDEFGHIJKLMNOPQ\ue001"},
		{"other prefix untouched", "/oauth/token%E2%80%8B", "/oauth/token\u200b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := recordPath(t, wrap, tc.target); got != tc.want {
				t.Fatalf("path = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCanonicalMCPPathDisabledForRootMCPPath(t *testing.T) {
	wrap := func(next http.Handler) http.Handler { return canonicalMCPPath("/", next) }
	if _, got := recordPath(t, wrap, "/%E2%80%8B"); got != "/\u200b" {
		t.Fatalf("path = %q, want untouched", got)
	}
}

// The workspace listener allowlists exact escaped paths, so the rewrite must
// run before it and leave no stale RawPath behind.
func TestCanonicalMCPPathPassesWorkspaceAllowlist(t *testing.T) {
	cfg := &config.Config{ToolFilter: config.TelegramWorkspaceReadOnly, MCPPath: "/mcp"}
	wrap := func(next http.Handler) http.Handler { return canonicalMCPPath(cfg.MCPPath, serverRoutes(cfg, next)) }
	code, got := recordPath(t, wrap, "/mcp%EE%80%80DIL0%EE%80%81")
	if code != http.StatusNoContent || got != "/mcp" {
		t.Fatalf("code=%d path=%q, want 204 /mcp", code, got)
	}
	if code, _ := recordPath(t, wrap, "/mcpx"); code != http.StatusNotFound {
		t.Fatalf("/mcpx code=%d, want 404", code)
	}
}
