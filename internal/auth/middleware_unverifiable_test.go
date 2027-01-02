package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type errProvider struct{ err error }

func (p errProvider) Authenticate(*http.Request) (*Identity, error) { return nil, p.err }

func TestMiddleware_UnverifiableIsRetryable503(t *testing.T) {
	unverifiable := errProvider{fmt.Errorf("check worker token revocation: %w", ErrUnverifiable)}
	html := func(w http.ResponseWriter, _ *http.Request, status int, _ string) {
		t.Error("the sign-in page must not be rendered for an unverifiable credential")
		w.WriteHeader(status)
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("request let through") })
	for name, tc := range map[string]struct {
		h      http.Handler
		accept string
	}{
		"api":     {Middleware(unverifiable, true, nil, ResourceMetadata{})(next), ""},
		"mcp":     {MCPMiddleware(unverifiable, true, nil, ResourceMetadata{})(next), "application/json"},
		"browser": {MiddlewareWithHTML(unverifiable, true, nil, ResourceMetadata{}, html)(next), "text/html"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept", tc.accept)
		w := httptest.NewRecorder()
		tc.h.ServeHTTP(w, r)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != RetryAfterUnverifiable ||
			w.Header().Get("WWW-Authenticate") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v", name, w.Code, w.Header())
		}
	}
}
