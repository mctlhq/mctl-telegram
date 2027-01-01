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
// request's shared read runs to its end without holding the caller.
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
			// The caller leaves at once; the read it started goes on.
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("departed caller = %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("departed caller is still waiting")
			}
			close(release)
			// Taking the lock waits for that read to end.
			if err := c.lock(context.Background()); err != nil {
				t.Fatal(err)
			}
			c.unlock()
			if !c.Loaded() {
				t.Error("the shared read was cut short")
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

// Waiting for another read ends with the caller's deadline.
func TestJWKSWaitingObeysDeadline(t *testing.T) {
	c := newJWKSCache("http://unused.invalid", nil, time.Now)
	if err := c.lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(context.Context) error{"refresh": c.refresh, "throttled": c.refreshThrottled} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		done := make(chan error, 1)
		go func() { done <- f(ctx) }()
		select {
		case err := <-done:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s = %v", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s still waits after its deadline", name)
		}
		cancel()
	}
}

// A Refresh cut short by its caller's deadline observed nothing about the
// endpoint, so it records nothing either.
func TestJWKSRefreshDeadlineIsNotRecorded(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	c := newJWKSCache(srv.URL, srv.Client(), time.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.refresh(ctx); err == nil {
		t.Fatal("refresh succeeded past its deadline")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastFailed || !c.lastAttempt.IsZero() {
		t.Fatal("recorded as a failed attempt")
	}
}
