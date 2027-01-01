package authn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// The startup and readiness Refresh takes the same lock as a request's
// refetch: two fetches never overlap, so a slower success cannot overwrite
// what a later failure recorded.
func TestJWKSRefreshesNeverOverlap(t *testing.T) {
	var running, overlapped atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if running.Add(1) > 1 {
			overlapped.Store(1)
		}
		time.Sleep(50 * time.Millisecond)
		running.Add(-1)
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer srv.Close()
	c := newJWKSCache(srv.URL, srv.Client(), time.Now)
	done := make(chan error, 2)
	go func() { done <- c.refresh(context.Background()) }()
	go func() { done <- c.refreshThrottled(context.Background()) }()
	for range 2 {
		<-done
	}
	if overlapped.Load() != 0 {
		t.Fatal("two JWKS fetches ran at once")
	}
}
