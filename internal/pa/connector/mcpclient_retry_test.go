// Copyright 2025 MCTL Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package connector

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
)

// recordedSleep returns a sleep hook that records the waits instead of
// spending them, and the slice they land in.
func recordedSleep(waits *[]time.Duration) func(context.Context, time.Duration) error {
	return func(_ context.Context, d time.Duration) error {
		*waits = append(*waits, d)
		return nil
	}
}

// count returns how many requests of method the fake server has seen.
func (f *fakeServer) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, m := range f.methods {
		if m == method {
			n++
		}
	}
	return n
}

// #1620: a 429 on tools/list is retried and the listing comes back whole.
func TestEndpoint_ListToolsRetriesRateLimit(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{http.StatusTooManyRequests}}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	pages, err := ep.ListTools(context.Background(), tok)
	if err != nil || len(pages) != 1 {
		t.Fatalf("pages %d, err %v; want one page after one retry", len(pages), err)
	}
	if got := f.count("tools/list"); got != 2 {
		t.Fatalf("tools/list requests = %d, want 2", got)
	}
	if len(waits) != 1 || waits[0] != listBackoff {
		t.Fatalf("waits = %v, want [%v]", waits, listBackoff)
	}
}

// A refusal at initialize is the same shed load and is retried too: the
// session is opened again from scratch.
func TestEndpoint_ListToolsRetriesRateLimitedInitialize(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, initFail: []int{http.StatusTooManyRequests}}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	if _, err := ep.ListTools(context.Background(), tok); err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := f.count("initialize"); got != 2 {
		t.Fatalf("initialize requests = %d, want 2", got)
	}
}

// The server's Retry-After wins over the default backoff, in seconds and
// as an HTTP date.
func TestEndpoint_ListToolsHonoursRetryAfter(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{http.StatusTooManyRequests}, retryAfter: "2"}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	if _, err := ep.ListTools(context.Background(), tok); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(waits) != 1 || waits[0] != 2*time.Second {
		t.Fatalf("waits = %v, want [2s]", waits)
	}
}

// A Retry-After past listMaxWait is not waited for: the job fails now,
// with the rate-limit kind, and no second request is made.
func TestEndpoint_ListToolsDoesNotWaitPastTheCap(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{http.StatusTooManyRequests}, retryAfter: "60"}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	_, err := ep.ListTools(context.Background(), tok)
	if !errors.Is(err, ErrMCPRateLimited) || !errors.Is(err, ErrMCPProtocol) {
		t.Fatalf("err = %v, want ErrMCPRateLimited and ErrMCPProtocol", err)
	}
	if len(waits) != 0 || f.count("tools/list") != 1 {
		t.Fatalf("waits %v, tools/list %d; want no wait and one request", waits, f.count("tools/list"))
	}
}

// A server that keeps refusing is asked listAttempts times, with growing
// waits, and then the failure is returned unchanged in kind.
func TestEndpoint_ListToolsGivesUpAfterTheAttempts(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{429, 429, 429, 429, 429}}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	_, err := ep.ListTools(context.Background(), tok)
	if !errors.Is(err, ErrMCPRateLimited) {
		t.Fatalf("err = %v, want ErrMCPRateLimited", err)
	}
	if got := f.count("tools/list"); got != listAttempts {
		t.Fatalf("tools/list requests = %d, want %d", got, listAttempts)
	}
	if len(waits) != listAttempts-1 || waits[0] != listBackoff || waits[1] != 2*listBackoff {
		t.Fatalf("waits = %v, want [%v %v]", waits, listBackoff, 2*listBackoff)
	}
}

// Only transient statuses are retried: 502, 503 and 504 yes; 500, 400, 401
// and 403 no.
func TestEndpoint_ListToolsRetriesOnlyTransientStatuses(t *testing.T) {
	cases := map[int]bool{
		http.StatusBadGateway:          true,
		http.StatusServiceUnavailable:  true,
		http.StatusGatewayTimeout:      true,
		http.StatusInternalServerError: false,
		http.StatusBadRequest:          false,
		http.StatusUnauthorized:        false,
		http.StatusForbidden:           false,
	}
	for code, retried := range cases {
		f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{code}}
		ep := testEndpoint(t, f)
		var waits []time.Duration
		ep.sleep = recordedSleep(&waits)
		_, err := ep.ListTools(context.Background(), tok)
		if retried && err != nil {
			t.Errorf("status %d: err = %v, want a retry that succeeds", code, err)
		}
		if !retried && err == nil {
			t.Errorf("status %d: listing succeeded, want the failure returned", code)
		}
		if got := f.count("tools/list"); retried != (got == 2) {
			t.Errorf("status %d: tools/list requests = %d, retried = %v", code, got, retried)
		}
	}
}

// A cancelled context stops the retry: no further request is made.
func TestEndpoint_ListToolsStopsWhenTheWaitIsCancelled(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, listFail: []int{429, 429, 429}}
	ep := testEndpoint(t, f)
	ep.sleep = func(context.Context, time.Duration) error { return context.Canceled }
	_, err := ep.ListTools(context.Background(), tok)
	if !errors.Is(err, ErrMCPRateLimited) {
		t.Fatalf("err = %v, want the original rate-limit failure", err)
	}
	if got := f.count("tools/list"); got != 1 {
		t.Fatalf("tools/list requests = %d, want 1", got)
	}
}

// tools/call is never retried by the client: a write may already have been
// dispatched (T2). A 429 on it is returned once.
func TestEndpoint_CallToolIsNeverRetried(t *testing.T) {
	f := &fakeServer{pages: []string{`{"tools":[]}`}, status: http.StatusTooManyRequests}
	ep := testEndpoint(t, f)
	var waits []time.Duration
	ep.sleep = recordedSleep(&waits)
	if _, err := ep.CallTool(context.Background(), tok, "list_dialogs", json.RawMessage(`{}`)); !errors.Is(err, ErrMCPRateLimited) {
		t.Fatalf("err = %v, want ErrMCPRateLimited", err)
	}
	if len(waits) != 0 {
		t.Fatalf("waits = %v, want none", waits)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	hdr := func(v string) http.Header {
		h := http.Header{}
		if v != "" {
			h.Set("Retry-After", v)
		}
		return h
	}
	cases := map[string]time.Duration{
		"":                  0,
		"3":                 3 * time.Second,
		" 3 ":               3 * time.Second,
		"0":                 0,
		"-5":                0,
		"soon":              0,
		"99999999999999999": 24 * time.Hour, // overflowed int64 nanoseconds before the clamp
		now.Add(7 * time.Second).UTC().Format(http.TimeFormat): 7 * time.Second,
		now.Add(-time.Minute).UTC().Format(http.TimeFormat):    0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(hdr(in), now); got != want {
			t.Errorf("Retry-After %q = %v, want %v", in, got, want)
		}
	}
}
