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
	entered := make(chan struct{}, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if running.Add(1) > 1 {
			overlapped.Store(1)
		}
		entered <- struct{}{}
		time.Sleep(100 * time.Millisecond)
		running.Add(-1)
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer srv.Close()
	c := newJWKSCache(srv.URL, srv.Client(), time.Now)
	done := make(chan error, 2)
	// The request's refetch goes first: the other order is throttled and
	// would never reach the server twice.
	go func() { done <- c.refreshThrottled(context.Background()) }()
	<-entered
	go func() { done <- c.refresh(context.Background()) }()
	for range 2 {
		<-done
	}
	if overlapped.Load() != 0 {
		t.Fatal("two JWKS fetches ran at once")
	}
}

// A caller that is already gone, while queued or mid-read, leaves no failed
// attempt behind.
func TestJWKSCanceledCallerIsNotAFailedRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer srv.Close()
	c := newJWKSCache(srv.URL, srv.Client(), time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.refresh(ctx); err != nil {
		t.Fatalf("refresh = %v", err)
	}
	if k, err := c.key(context.Background(), "unknown"); k != nil || err != nil {
		t.Fatalf("unknown kid after a canceled caller: %v, %v; want a read set without it", k, err)
	}
}
