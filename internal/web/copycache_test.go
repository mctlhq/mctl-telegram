package web

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCopyCache(t *testing.T) {
	now := time.Unix(1_000, 0)
	c := newCopyCache()
	c.now = func() time.Time { return now }
	builds := 0
	var fail error
	get := func() (string, error) {
		return c.get(httptest.NewRequest(http.MethodGet, "/", nil), func(*http.Request) (string, error) {
			builds++
			return strings.Repeat("x", builds), fail
		})
	}

	fail = errors.New("boom")
	if _, err := get(); err == nil {
		t.Fatal("a failed build must be reported")
	}
	fail = nil
	now = now.Add(copyRetryAfter - time.Nanosecond)
	if _, err := get(); err == nil || builds != 1 {
		t.Fatalf("%d builds, err %v; want the kept failure", builds, err)
	}
	now = now.Add(time.Nanosecond)
	if got, err := get(); err != nil || got != "xx" {
		t.Fatalf("want a new build after copyRetryAfter: %q, %v", got, err)
	}
	now = now.Add(copyMaxAge - time.Nanosecond)
	if got, _ := get(); got != "xx" || builds != 2 {
		t.Fatalf("got %q after %d builds, want the kept text", got, builds)
	}
	now = now.Add(time.Nanosecond)
	if got, _ := get(); got != "xxx" {
		t.Fatalf("got %q, want a new build after copyMaxAge", got)
	}
}

// The build is shared, so it must outlive the request that started it.
func TestCopyCache_BuildSurvivesClientDisconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	_, err := newCopyCache().get(r, func(r *http.Request) (string, error) {
		cancel()
		return "", r.Context().Err()
	})
	if err != nil {
		t.Fatalf("build saw the client's cancellation: %v", err)
	}
}

// Requests that queue behind a failing build share its failure, and one whose
// client has gone stops waiting and builds nothing.
func TestCopyCache_WaitersDoNotBuildAgain(t *testing.T) {
	c := newCopyCache()
	started, release := make(chan struct{}), make(chan struct{})
	var builds atomic.Int32
	build := func(*http.Request) (string, error) {
		if builds.Add(1) == 1 {
			close(started)
			<-release
		}
		return "", errors.New("boom")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	var wg sync.WaitGroup
	get := func() {
		defer wg.Done()
		if _, err := c.get(req, build); err == nil {
			t.Error("want the shared failure")
		}
	}
	wg.Add(1)
	go get()
	<-started
	wg.Add(5)
	for range 5 {
		go get()
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.get(req.WithContext(gone), build); !errors.Is(err, context.Canceled) {
		t.Errorf("a gone client got %v, want context.Canceled", err)
	}
	close(release)
	wg.Wait()
	if n := builds.Load(); n != 1 {
		t.Errorf("%d builds, want 1", n)
	}
}

// Repeated requests for a copy and for llms.txt render each page once.
func TestMarkdownCopyAndLLMSTxt_RenderOncePerMaxAge(t *testing.T) {
	renders := 0
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		renders++
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>T</title></head><body><main><h1>T</h1></main></body></html>"))
	})
	for name, h := range map[string]http.Handler{
		"copy":     markdownCopy(page, PathDocs, publicTestBase, "/mcp"),
		"llms.txt": llmsTxtHandler(publicTestBase, "/mcp", []publicPage{{Path: PathDocs, Index: true, Page: page}}),
	} {
		renders = 0
		var first string
		for i := range 3 {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d", name, rec.Code)
			}
			if i == 0 {
				first = rec.Body.String()
			} else if rec.Body.String() != first {
				t.Errorf("%s: answer %d differs from the first", name, i+1)
			}
		}
		if renders != 1 {
			t.Errorf("%s: page rendered %d times for 3 requests, want 1", name, renders)
		}
	}
}

// A page that keeps failing is logged once per build, and a client that hung
// up while waiting is not logged at all.
func TestMarkdownCopyAndLLMSTxt_LogOncePerBuild(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(old)
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	for name, h := range map[string]http.Handler{
		"copy":     markdownCopy(page, PathDocs, publicTestBase, "/mcp"),
		"llms.txt": llmsTxtHandler(publicTestBase, "/mcp", []publicPage{{Path: PathDocs, Index: true, Page: page}}),
	} {
		logs.Reset()
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, r := range []*http.Request{req.WithContext(gone), req, req, req} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("%s: status %d", name, rec.Code)
			}
		}
		if n := strings.Count(logs.String(), "render failed"); n != 1 {
			t.Errorf("%s: %d log lines, want 1:\n%s", name, n, logs.String())
		}
	}
}
