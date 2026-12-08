package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestPublicLimits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		facts PlatformFacts
		want  []string
	}{
		{
			name: "configured",
			facts: PlatformFacts{
				AllowSend: true, RateLimitPerUser: 47,
				PeerSendCap: 13, PeerCleanupCap: 17, PeerWindow: 90 * time.Second,
				MediaMaxBytes: 234567, MediaUploadBytes: 345678, BulkMediaBytes: 456789,
			},
			want: []string{
				"MCP requests</th><td>47 requests per minute",
				"Send and other chat writes</th><td>13 actions per identity per chat",
				"Cleanup</th><td>17 cleanup calls per identity per chat",
				"Hosted download</th><td>234567 bytes per file",
				"Hosted upload</th><td>345678 bytes per file",
				"456789 bytes of raw media and up to",
			},
		},
		{
			name:  "disabled and uncapped",
			facts: PlatformFacts{MediaUploadBytes: -1, BulkMediaBytes: 456789},
			want: []string{
				"MCP requests</th><td>Disabled by configuration",
				"Hosted download</th><td>no cap</td>",
				"Hosted upload</th><td>no cap</td>",
				"Sending is disabled by configuration",
				"456789 bytes of raw media and up to",
				"Local Bridge download</th><td>20 MiB per file",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := chi.NewRouter()
			MountPublic(mux, PublicDeps{
				PublicBaseURL: publicTestBase,
				Platform:      tc.facts,
			})
			rec := get(t, mux, "/limits")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /limits = %d, want 200", rec.Code)
			}
			for _, want := range tc.want {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("GET /limits missing %q", want)
				}
			}
			if !sitemapPaths(t, readSitemap(t, mux))["/limits"] {
				t.Error("/limits missing from sitemap")
			}
			if !strings.Contains(get(t, mux, "/security").Body.String(), `href="/limits"`) {
				t.Error("/security footer is missing the link to /limits")
			}
		})
	}
}
