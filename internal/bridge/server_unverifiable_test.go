package bridge_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/bridge"
)

type unverifiableProvider struct{}

func (unverifiableProvider) Authenticate(*http.Request) (*auth.Identity, error) {
	return nil, auth.ErrUnverifiable
}

// A daemon reads 401 as a refused credential: an unverifiable one is 503.
func TestBridgeHandler_UnverifiableIs503(t *testing.T) {
	h := bridge.NewBridgeHandler(bridge.NewHub(), unverifiableProvider{}, nil, context.Background())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bridge", nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}
