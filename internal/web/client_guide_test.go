package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestClientGuides(t *testing.T) {
	mux := newPublicMux(t, false)
	paths := sitemapPaths(t, readSitemap(t, mux))
	for _, tc := range []struct{ path, client, entry string }{
		{"/docs/chatgpt", "ChatGPT", "https://chatgpt.com/plugins"},
		{"/docs/claude", "Claude", "https://claude.ai/new"},
	} {
		t.Run(tc.client, func(t *testing.T) {
			if !paths[tc.path] {
				t.Fatal("guide missing from sitemap")
			}
			for _, parent := range []string{"/", "/docs"} {
				if !strings.Contains(get(t, mux, parent).Body.String(), `href="`+tc.path+`"`) {
					t.Errorf("no link from %s", parent)
				}
			}
			rec := get(t, mux, tc.path)
			if rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") == "" {
				t.Fatalf("response %d without expected security headers", rec.Code)
			}
			for _, want := range []string{"Connect Telegram to " + tc.client, `rel="canonical" href="` + publicTestBase + tc.path + `"`, tc.entry, `data-url="` + publicTestBase + `/mcp"`, "list_dialogs", "/assets/landing.", "Enable message access"} {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("missing %s", want)
				}
			}
		})
	}
}
