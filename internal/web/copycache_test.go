package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCopyCache(t *testing.T) {
	now := time.Unix(1_000, 0)
	c := &copyCache{now: func() time.Time { return now }}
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
	if got, err := get(); err != nil || got != "xx" {
		t.Fatalf("a failure must not be kept: %q, %v", got, err)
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
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	_, err := (&copyCache{}).get(r, func(r *http.Request) (string, error) { return "", r.Context().Err() })
	if err != nil {
		t.Fatalf("build saw the client's cancellation: %v", err)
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
