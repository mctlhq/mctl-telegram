package localjwt

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth"
)

func wantUnverifiable(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, ErrRevocationUnverifiable) || !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("%s: err = %v, want ErrRevocationUnverifiable", name, err)
	}
}

// Every "could not read" answer of the cache carries the sentinel.
func TestRevocationCache_UnreadableIsUnverifiable(t *testing.T) {
	ctx := context.Background()
	cold := NewRevocationCache(newBrokenLocaljwtStore(t, "unverifiable-cold"), 0)
	_, err := cold.IsRevoked(ctx, "j", 1, time.Now())
	wantUnverifiable(t, "cold start", err)
	_, _, err = cold.lookup("j", true, 1, time.Now())
	wantUnverifiable(t, "never populated", err)

	store := newTestLocaljwtStore(t)
	cache := NewRevocationCache(store, 0)
	base := time.Now()
	cache.now = func() time.Time { return base }
	if err := cache.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	cache.now = func() time.Time { return base.Add(MaxRevocationSnapshotAge + time.Second) }
	_, err = cache.IsBlanketRevoked(ctx, 1, base)
	wantUnverifiable(t, "past the bound", err)
}

// A failed user-row read is unverifiable; an expired or revoked token is not.
func TestProvider_OnlyAFailedReadIsUnverifiable(t *testing.T) {
	good := newTestLocaljwtStore(t)
	iss, err := NewIssuer(testSecret, testIssuer)
	if err != nil {
		t.Fatal(err)
	}
	authenticate := func(p *Provider, c Claims, ttl time.Duration) error {
		t.Helper()
		tok, err := iss.Mint(c, ttl)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		_, err = p.Authenticate(r)
		return err
	}
	claims := Claims{Subject: "tg:7", TelegramID: 7, Jti: "jti-u"}

	broken, err := NewProvider(newBrokenLocaljwtStore(t, "unverifiable-users"), ProviderConfig{Secret: testSecret, ExpectedIssuer: testIssuer})
	if err != nil {
		t.Fatal(err)
	}
	if err := authenticate(broken, claims, time.Hour); !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("ensure user on a broken store: %v", err)
	}
	noID := claims
	noID.TelegramID = 0
	if err := authenticate(broken, noID, time.Hour); err == nil || errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("a token with no telegram id must be a decided refusal, got %v", err)
	}

	cache := NewRevocationCache(good, 0)
	p, err := NewProvider(good, ProviderConfig{Secret: testSecret, ExpectedIssuer: testIssuer, RevocationCache: cache})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := good.DB.Exec(`INSERT INTO worker_token_revocations (jti, telegram_id, revoked_at) VALUES ('jti-u', 7, CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if err := authenticate(p, claims, time.Hour); err == nil || errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("revoked token: %v", err)
	}
	if err := authenticate(p, claims, -time.Hour); err == nil || errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("expired token: %v", err)
	}
}
