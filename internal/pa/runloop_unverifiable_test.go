package pa

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/agentworker"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
)

// useCache points the run loop's pool and job verifiers at cache.
func (h *runLoopHarness) useCache(cache *localjwt.RevocationCache) {
	h.t.Helper()
	pool, err := localjwt.NewPoolProvider(localjwt.PoolProviderConfig{Secret: runLoopSecret, ExpectedIssuer: runLoopIssuer, RevocationCache: cache, Names: []string{"main"}})
	if err != nil {
		h.t.Fatal(err)
	}
	ver, err := localjwt.NewPAJobVerifier(runLoopSecret, runLoopIssuer, cache)
	if err != nil {
		h.t.Fatal(err)
	}
	h.loop.pool, h.loop.verifier = pool, ver
}

// TestPARunLoop_UnreadableRevocationsAreRetryable: with the denylist
// unreadable every pool and job-token route answers 503, never 401 (the
// worker exits on a 401), while a bad token is still a 401.
func TestPARunLoop_UnreadableRevocationsAreRetryable(t *testing.T) {
	h := newRunLoopHarness(t)
	h.consent(aliceID)
	h.text(aliceID, "hello")
	jobToken := h.mustClaim().Token
	h.loop.WaitDeliveries()
	// Loaded from nothing: a cold start against a store that cannot be read.
	cache := localjwt.NewRevocationCache(h.convoHarness.store, time.Minute)
	if _, err := h.convoHarness.store.DB.Exec(`ALTER TABLE worker_token_revocations RENAME TO revocations_gone`); err != nil {
		t.Fatal(err)
	}
	h.useCache(cache)

	for route, token := range map[string]string{RouteClaim: h.pool, RouteTurn: jobToken, RouteReply: jobToken, RouteDraft: jobToken} {
		w := h.post(route, token, nil)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
			t.Errorf("%s: status %d, Retry-After %q; want a retryable 503", route, w.Code, w.Header().Get("Retry-After"))
		}
		if w := h.post(route, "not-a-token", nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s with a bad token: %d, want 401", route, w.Code)
		}
	}

	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("Authorization", "Bearer "+jobToken)
	if _, err := h.loop.Authenticate(r); !errors.Is(err, ErrNoJob) || !errors.Is(err, auth.ErrUnverifiable) {
		t.Errorf("Authenticate = %v, want ErrNoJob wrapping ErrUnverifiable", err)
	}
	if _, refusal, err := h.loop.AuthenticateAttributed(r); !errors.Is(err, auth.ErrUnverifiable) || refusal.Reason != string(localjwt.PAJobRefusedUnverifiable) {
		t.Errorf("AuthenticateAttributed = %+v, %v", refusal, err)
	}
	// A verifier without attribution must say the same.
	h.loop.verifier = plainVerifier{h.loop.verifier}
	if _, refusal, err := h.loop.AuthenticateAttributed(r); err == nil || refusal.Reason != string(localjwt.PAJobRefusedUnverifiable) {
		t.Errorf("AuthenticateAttributed without attribution = %+v, %v", refusal, err)
	}
}

type plainVerifier struct{ JobVerifier }

// TestPAWorker_SurvivesRevocationStoreOutage: an outage longer than
// MaxRevocationSnapshotAge stops the claims but not the worker, which claims
// again once the store is back. Takes a little over the bound in real time.
func TestPAWorker_SurvivesRevocationStoreOutage(t *testing.T) {
	h := newRunLoopHarness(t)
	db := h.convoHarness.store.DB
	cache := localjwt.NewRevocationCache(h.convoHarness.store, 100*time.Millisecond)
	if err := cache.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.useCache(cache)
	if _, err := db.Exec(`ALTER TABLE worker_token_revocations RENAME TO revocations_gone`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(localjwt.MaxRevocationSnapshotAge + 500*time.Millisecond)

	var mu sync.Mutex
	seen := map[int]int{}
	mux := http.NewServeMux()
	h.loop.Mount(mux)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		mu.Lock()
		seen[rec.Code]++
		mu.Unlock()
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	defer srv.Close()
	worker := &agentworker.PAWorker{BaseURL: srv.URL, PoolToken: h.pool, HTTP: srv.Client(), PollInterval: 10 * time.Millisecond}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.Loop(ctx) }()
	waitFor := func(code, n int) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			mu.Lock()
			got := seen[code]
			mu.Unlock()
			if got >= n {
				return
			}
			select {
			case err := <-done:
				t.Fatalf("worker stopped: %v", err)
			case <-deadline:
				t.Fatalf("no %d answers with status %d", n, code)
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	waitFor(http.StatusServiceUnavailable, 3)
	if _, err := db.Exec(`ALTER TABLE revocations_gone RENAME TO worker_token_revocations`); err != nil {
		t.Fatal(err)
	}
	waitFor(http.StatusNoContent, 1)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Loop = %v", err)
	}
}
