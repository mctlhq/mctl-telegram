package sharedhmac

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth"
)

func TestAuthenticate_BrokenStoreIsUnverifiable(t *testing.T) {
	store := newTestStore(t)
	secret := []byte("test-secret-32bytes-aaaaaaaaaaaaa")
	p, err := New(store, Config{Secret: secret, ExpectedIssuer: "https://api.mctl.ai"})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := IssueTestToken(secret, "https://api.mctl.ai", "dana", nil, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	if _, err := p.Authenticate(req); !errors.Is(err, auth.ErrUnverifiable) {
		t.Fatalf("err = %v", err)
	}
}
