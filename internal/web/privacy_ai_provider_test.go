package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa/convo"
)

// privacyItem returns the one list item of /privacy that starts with the
// given recipient, so a name in another item cannot satisfy a check.
func privacyItem(t *testing.T, start string) string {
	t.Helper()
	w := httptest.NewRecorder()
	Privacy("https://tg.mctl.ai", true).ServeHTTP(w, httptest.NewRequest("GET", "/privacy", nil))
	var found []string
	for _, item := range strings.Split(w.Body.String(), "<li>")[1:] {
		item, _, _ = strings.Cut(item, "</li>")
		if strings.HasPrefix(item, start) {
			found = append(found, item)
		}
	}
	if len(found) != 1 {
		t.Fatalf("privacy page has %d items starting with %q, want 1", len(found), start)
	}
	return found[0]
}

// TestPrivacyNamesTheCommunicationAgentRecipients: the managed runtime's
// consent (ADR 0008) says "configured third-party AI provider", so /privacy
// is the place that names it: Nebius, through Cloudflare AI Gateway. An own
// worker sends the same data to its own provider.
func TestPrivacyNamesTheCommunicationAgentRecipients(t *testing.T) {
	item := privacyItem(t, "<strong>Nebius</strong> (AI model, through Cloudflare AI Gateway)")
	for _, must := range []string{"Communication Agent", "managed runtime", "DeepSeek", "your own worker", "Anthropic (Claude) by default"} {
		if !strings.Contains(item, must) {
			t.Errorf("the Communication Agent entry lacks %q", must)
		}
	}
}

// TestPrivacyNamesThePARecipients: the personal assistant's consent text
// points at /privacy for the provider in use, so the page names the current
// consent version, that provider and every provider the consent names.
func TestPrivacyNamesThePARecipients(t *testing.T) {
	item := privacyItem(t, "<strong>Anthropic</strong> (AI model, through Cloudflare AI Gateway)")
	for _, must := range []string{"personal assistant", convo.ConsentVersion, "in use now is Anthropic", "Nebius", "24 hours"} {
		if !strings.Contains(item, must) {
			t.Errorf("the personal assistant entry lacks %q", must)
		}
	}
	for _, provider := range []string{"Anthropic", "Nebius"} {
		if !strings.Contains(convo.ConsentText, provider) {
			t.Errorf("/privacy names %s, the consent text does not", provider)
		}
	}
}
