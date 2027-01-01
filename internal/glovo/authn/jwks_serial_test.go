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

// A caller that leaves midway, by cancel or deadline, returns at once; the
// read goes on and what it records is the endpoint's own answer, success or
// failure.
func TestJWKSLeavingCallerDoesNotDecideTheOutcome(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		for _, shared := range []bool{false, true} {
			entered, release := make(chan struct{}, 2), make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				entered <- struct{}{}
				<-release
				w.WriteHeader(status)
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
			ok := status == http.StatusOK
			if c.Loaded() != ok || c.lastFailed == ok || c.lastAttempt.IsZero() {
				t.Errorf("status %d: loaded %v, failed %v", status, c.Loaded(), c.lastFailed)
			}
			srv.Close()
		}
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
