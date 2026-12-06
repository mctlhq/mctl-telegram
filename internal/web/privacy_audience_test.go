package web

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The counters designed in docs/design/connect-audience-counters.md must not
// ship ahead of this disclosure, and the disclosure must keep the limits the
// implementation is held to.
func TestPrivacyDisclosesAudienceStatistics(t *testing.T) {
	w := httptest.NewRecorder()
	Privacy("https://tg.mctl.ai", true).ServeHTTP(w, httptest.NewRequest("GET", "/privacy", nil))
	body := w.Body.String()
	for _, must := range []string{
		`id="audience-statistics"`,
		"aggregate request statistics from Cloudflare",
		"distinct IP addresses",
		"monthly counts of completed sign-ins",
		"country and language are not combined",
		"Global Privacy Control",
		"deleted after 25 months",
		"might be able to infer",
	} {
		if !strings.Contains(body, must) {
			t.Errorf("privacy page missing %q", must)
		}
	}
}
