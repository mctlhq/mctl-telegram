package authn

import (
	"context"
	"errors"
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

// A canceled caller sends nothing and leaves no failed attempt behind.
func TestJWKSCanceledCallerSendsNothing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer srv.Close()
	c := newJWKSCache(srv.URL, srv.Client(), time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, f := range map[string]func(context.Context) error{"refresh": c.refresh, "throttled": c.refreshThrottled} {
		if err := f(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d requests for a caller that had gone", n)
	}
	if k, err := c.key(context.Background(), "unknown"); k != nil || err != nil {
		t.Fatalf("unknown kid afterwards: %v, %v; want a read set without it", k, err)
	}
}

// Cancellation midway: Refresh returns at once and records nothing; a
// request's shared read runs to its end.
func TestJWKSCancelMidRead(t *testing.T) {
	for _, shared := range []bool{false, true} {
		entered, release := make(chan struct{}, 2), make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			entered <- struct{}{}
			<-release
			_, _ = w.Write([]byte(`{"keys":[]}`))
		}))
		c := newJWKSCache(srv.URL, srv.Client(), time.Now)
		f := c.refresh
		if shared {
			f = c.refreshThrottled
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- f(ctx) }()
		<-entered
		cancel()
		if shared {
			select {
			case err := <-done:
				t.Fatalf("shared read cut short: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			close(release)
			if err := <-done; err != nil || !c.Loaded() {
				t.Errorf("shared read = %v, loaded %v", err, c.Loaded())
			}
		} else {
			select {
			case err := <-done:
				if err == nil {
					t.Error("canceled Refresh succeeded")
				}
			case <-time.After(2 * time.Second):
				t.Error("canceled Refresh did not return")
			}
			c.mu.Lock()
			if c.lastFailed || !c.lastAttempt.IsZero() {
				t.Error("canceled Refresh was recorded as an attempt")
			}
			c.mu.Unlock()
			close(release)
		}
		srv.Close()
	}
}
