package cimd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/netsafe"
)

// switchable serves the document with cache-control cc until fail is set,
// then answers every request with fail.
type switchable struct {
	mu   sync.Mutex
	fail http.HandlerFunc
}

func (s *switchable) set(h http.HandlerFunc) { s.mu.Lock(); s.fail = h; s.mu.Unlock() }

func (s *switchable) handler(f *fixture, cc string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		h := s.fail
		s.mu.Unlock()
		if h != nil {
			h(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if cc != "" {
			w.Header().Set("Cache-Control", cc)
		}
		_, _ = fmt.Fprint(w, doc(f.url, ""))
	}
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
}

// The 2026-11-29 case (mctl-telegram#1675): a document served with
// max-age=300 expires, its host answers 503 for half a minute, and every
// token refresh in that window was refused. A transient refetch failure is
// now answered from the copy that validated, for at most the document's own
// lifetime past its expiry, and the next attempt is floored like any fetch
// failure.
func TestStaleIfErrorServesLastGoodOnTransientRefetchFailure(t *testing.T) {
	transient := map[string]http.HandlerFunc{
		"500": status(500),
		"502": status(502),
		"503": status(503),
		"429": status(429),
		"timeout": func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(600 * time.Millisecond) // past the fixture client's 300 ms
		},
	}
	for name, failure := range transient {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, nil)
			sw := &switchable{}
			f.h = sw.handler(f, "max-age=300")
			r := f.resolver()
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatal(err)
			}
			f.advance(300 * time.Second) // expired
			sw.set(failure)
			d, err := r.Resolve(context.Background(), f.url)
			if err != nil {
				t.Fatalf("transient refetch failure must be served stale, got %v", err)
			}
			if !errors.Is(d.StaleErr, ErrFetch) || d.ClientName != "Demo" || d.AllowEntry == "" {
				t.Fatalf("stale document %+v", d)
			}
			hits := f.hits.Load()
			f.advance(fetchErrTTL - time.Second)
			if d, err := r.Resolve(context.Background(), f.url); err != nil || d.StaleErr == nil {
				t.Fatalf("within the floor: %+v %v", d, err)
			}
			if f.hits.Load() != hits {
				t.Fatal("a stale answer must floor the next refetch like a fetch failure")
			}
			f.advance(time.Second)
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatalf("still inside the grace: %v", err)
			}
			if f.hits.Load() != hits+1 {
				t.Fatal("after the floor the document must be refetched")
			}
			// The grace is the document's own lifetime (300 s) past its expiry.
			f.advance(300*time.Second - fetchErrTTL)
			if _, err := r.Resolve(context.Background(), f.url); !errors.Is(err, ErrFetch) {
				t.Fatalf("past the grace the failure must refuse, got %v", err)
			}
		})
	}
}

// A document that the client withdrew or changed must stop being used at
// once: that is why every token request re-resolves it (mctl-api#694/#699).
// None of these answers is served from the stale copy.
func TestStaleIfErrorNeverCoversAWithdrawnOrInvalidDocument(t *testing.T) {
	final := map[string]http.HandlerFunc{
		"404": status(404),
		"410": status(410),
		"400": status(400),
		"401": status(401),
		"403": status(403),
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/moved.json", http.StatusFound)
		},
		"media type": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = fmt.Fprint(w, "{}")
		},
		"oversize": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"x":"`+strings.Repeat("a", 70<<10)+`"}`)
		},
		"invalid document": serve(`{"client_id":"https://other.example.com/x.json"}`),
	}
	for name, failure := range final {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, nil)
			sw := &switchable{}
			f.h = sw.handler(f, "max-age=300")
			r := f.resolver()
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatal(err)
			}
			f.advance(300 * time.Second)
			sw.set(failure)
			d, err := r.Resolve(context.Background(), f.url)
			if err == nil {
				t.Fatalf("%s must refuse at once, got a document (stale=%v)", name, d.StaleErr)
			}
			if !errors.Is(err, ErrFetch) && !errors.Is(err, ErrInvalidDocument) {
				t.Fatalf("unexpected error %v", err)
			}
		})
	}
}

// Nothing validated yet: a first fetch that fails transiently refuses as
// before (retryable at the token endpoint), with nothing to fall back on.
func TestStaleIfErrorNeedsADocumentThatValidated(t *testing.T) {
	f := newFixture(t, status(503))
	if _, err := f.resolver().Resolve(context.Background(), f.url); !errors.Is(err, ErrFetch) {
		t.Fatalf("first fetch failing must refuse, got %v", err)
	}
}

// The grace is capped at maxStaleGrace whatever lifetime the document asked
// for, and a no-store document (held for the minTTL floor) gets only that.
func TestStaleGraceIsBounded(t *testing.T) {
	cases := []struct {
		cc    string
		ttl   time.Duration
		grace time.Duration
	}{
		{"max-age=86400", maxTTL, maxStaleGrace},
		{"", defaultTTL, min(defaultTTL, maxStaleGrace)},
		{"no-store", minTTL, minTTL},
	}
	for _, c := range cases {
		t.Run(c.cc, func(t *testing.T) {
			f := newFixture(t, nil)
			sw := &switchable{}
			f.h = sw.handler(f, c.cc)
			r := f.resolver()
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatal(err)
			}
			f.advance(c.ttl)
			sw.set(status(503))
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatalf("at expiry: %v", err)
			}
			f.advance(c.grace - time.Second)
			// Refetches inside the grace keep answering from the copy.
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatalf("1 s before the grace ends: %v", err)
			}
			f.advance(time.Second)
			if _, err := r.Resolve(context.Background(), f.url); !errors.Is(err, ErrFetch) {
				t.Fatalf("at the end of the grace: %v", err)
			}
		})
	}
}

// Once the host recovers, the next refetch replaces the stale copy and the
// document is fresh again, with a new grace of its own.
func TestStaleIfErrorRecovers(t *testing.T) {
	f := newFixture(t, nil)
	sw := &switchable{}
	f.h = sw.handler(f, "max-age=300")
	r := f.resolver()
	if _, err := r.Resolve(context.Background(), f.url); err != nil {
		t.Fatal(err)
	}
	f.advance(300 * time.Second)
	sw.set(status(503))
	if d, err := r.Resolve(context.Background(), f.url); err != nil || d.StaleErr == nil {
		t.Fatalf("%+v %v", d, err)
	}
	sw.set(nil)
	f.advance(fetchErrTTL)
	d, err := r.Resolve(context.Background(), f.url)
	if err != nil || d.StaleErr != nil {
		t.Fatalf("after recovery the document must be fresh: %+v %v", d, err)
	}
}

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The production client (netsafe) turns a redirect and a non-public
// destination into transport errors. Those are the host's current answer,
// not an outage, so they refuse at once even though they arrive as errors
// from the client rather than as a status.
func TestStaleIfErrorRefusesNetsafeRefusals(t *testing.T) {
	cases := map[string]error{
		"non-public destination": fmt.Errorf("dial: %w", netsafe.ErrNonPublic),
		"redirect":               fmt.Errorf("get: %w", netsafe.ErrRedirect),
	}
	for name, refusal := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, nil)
			f.h = serve(doc(f.url, ""))
			var mu sync.Mutex
			var fail error
			cl := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				e := fail
				mu.Unlock()
				if e != nil {
					return nil, e
				}
				return f.cl.Transport.RoundTrip(r)
			})}
			r := NewResolver(Options{AllowedHosts: []string{"app.example.com"}, HTTPClient: cl, Now: func() time.Time {
				f.mu.Lock()
				defer f.mu.Unlock()
				return f.clock
			}})
			if _, err := r.Resolve(context.Background(), f.url); err != nil {
				t.Fatal(err)
			}
			f.advance(defaultTTL)
			mu.Lock()
			fail = refusal
			mu.Unlock()
			if d, err := r.Resolve(context.Background(), f.url); err == nil {
				t.Fatalf("%s must refuse at once, got a document (stale=%v)", name, d.StaleErr)
			}
		})
	}
}
