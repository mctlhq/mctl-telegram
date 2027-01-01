package authn

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// A key another read brought in is served even when the latest attempt failed.
func TestJWKSKeyFoundDespiteLaterFailure(t *testing.T) {
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer srv.Close()
	now := time.Now()
	var c *jwksCache
	// The clock is read inside refreshThrottled, after the first lookup of
	// kid has missed: the moment to let the other reads happen. c.mu is held
	// there, so the hook writes the fields directly.
	c = newJWKSCache(srv.URL, srv.Client(), func() time.Time {
		// Read 1 is key's staleness check, read 2 the throttle check.
		if reads.Add(1) == 2 {
			c.set = jose.JSONWebKeySet{Keys: []jose.JSONWebKey{testPublicKey(t, "rotated")}}
			c.lastAttempt, c.lastFailed = now, true
		}
		return now
	})
	c.loaded, c.fetchedAt, c.lastAttempt = true, now, now
	k, err := c.key(context.Background(), "rotated")
	if err != nil || k == nil {
		t.Fatalf("key = %v, %v", k, err)
	}
}

func testPublicKey(t *testing.T, kid string) jose.JSONWebKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return jose.JSONWebKey{Key: &k.PublicKey, KeyID: kid}
}
