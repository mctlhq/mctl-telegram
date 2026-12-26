package oauth

import (
	"errors"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
)

// The document names Cloudflare's shared callback, and it is refused all the
// same while the document's other callback is accepted.
func TestCIMDClientCannotUseSharedTenantCallback(t *testing.T) {
	const own = "https://portal.example.com/servers-callback"
	const shared = "https://oauth-callbacks.cloudflareaccess.com/cdn-cgi/access/outbound-oauth-callback"
	s := &Server{}
	doc := cimd.Document{ClientID: "https://portal.example.com/oauth/client.json", RedirectURIs: []string{own, shared}}

	if err := s.validateCIMDRedirect(doc, own); err != nil {
		t.Errorf("the document's own callback was refused: %v", err)
	}
	if err := s.validateCIMDRedirect(doc, shared); !errors.Is(err, errCIMDRefused) {
		t.Errorf("shared callback: err = %v, want errCIMDRefused", err)
	}
}

func TestIsSharedTenantCallback(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://OAuth-Callbacks.CloudflareAccess.com./cdn-cgi/access/x": true,
		"https://oauth-callbacks\u3002cloudflareaccess.com/cb":           true,
		"https://oauth-callbacks%E3%80%82cloudflareaccess.com/cb":        true,
		"https://oauth-callbacks\uff0ecloudflareaccess\uff61com/cb":      true,
		"https://\uff4fauth-callbacks.cloudflareaccess.com/cb":           true,
		"https://oauth-callbacks.cloudflareaccess.com../cb":              true,
		"https://oauth-callbacks.cloud\u00adflareaccess.com/cb":          true,
		"https://b\u00fccher.example/callback":                           false,
		"https://my_app.example.com/callback":                            false,
		"https://oauth-callbacks.cloudflareaccess.com:443/other":         true,
		"https://oauth-callbacks.cloudflareaccess.com.example.org/cb":    false,
		"http://127.0.0.1:1234/callback":                                 false,
	} {
		if got := isSharedTenantCallback(uri); got != want {
			t.Errorf("isSharedTenantCallback(%q) = %v, want %v", uri, got, want)
		}
	}
}
