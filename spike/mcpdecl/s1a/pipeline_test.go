package s1a

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
)

// counting counts resolutions per endpoint and delegates.
type counting struct {
	inner  resolver.Resolver
	mu     sync.Mutex
	counts map[string]int
}

func newCounting(inner resolver.Resolver) *counting {
	return &counting{inner: inner, counts: map[string]int{}}
}

func (c *counting) Resolve(ctx context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error) {
	c.mu.Lock()
	c.counts[rev.Endpoint]++
	c.mu.Unlock()
	return c.inner.Resolve(ctx, rev, tool, args)
}

func (c *counting) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, v := range c.counts {
		n += v
	}
	return n
}

// withResolver returns Options whose factory builds wrap(static) per revision.
func withResolver(sdk string, wrap func(rev *definition.Revision, inner resolver.Resolver) resolver.Resolver) runner.Options {
	static := resolver.NewStatic()
	o := optsFor(sdk)
	o.ResolverFactory = func(rev *definition.Revision) resolver.Resolver { return wrap(rev, static) }
	return o
}

func titleOf(t *testing.T, s *server, path string) string {
	t.Helper()
	e, _ := call(t, s, path, "catalog_get_project", `{"name":"alpha"}`)
	var out struct {
		Title string `json:"title"`
	}
	if err := jsonUnmarshal(result(t, e).StructuredContent, &out); err != nil {
		t.Fatal(err)
	}
	return out.Title
}

// TestS1aT3CacheIsolation is S1a-T3.
func TestS1aT3CacheIsolation(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk, func(t *testing.T) {
			counter := newCounting(resolver.NewStatic())
			opts := optsFor(sdk)
			opts.ResolverFactory = func(*definition.Revision) resolver.Resolver { return resolver.NewCache(counter) }
			s := start(t, normativeRoutes(), opts)
			for i := 0; i < 2; i++ {
				if got := titleOf(t, s, pathA); got != "Alpha (catalog A)" {
					t.Fatalf("A answered %q", got)
				}
				if got := titleOf(t, s, pathB); got != "Alpha (catalog B)" {
					t.Fatalf("B answered %q", got)
				}
			}
			if counter.counts["catalog-a"] != 1 || counter.counts["catalog-b"] != 1 {
				t.Fatalf("resolutions per endpoint: %v, want exactly one each", counter.counts)
			}
		})
	}
}

func isError(t *testing.T, e envelope, outcome string) {
	t.Helper()
	r := result(t, e)
	if !r.IsError || r.StructuredContent != nil || len(r.Content) != 1 {
		t.Fatalf("want a tool-level %s error without data", outcome)
	}
	var body map[string]string
	if err := jsonUnmarshal([]byte(r.Content[0].Text), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != outcome {
		t.Fatalf("outcome %q, want %q", body["error"], outcome)
	}
	if len(body["correlationId"]) != 32 {
		t.Fatalf("correlation id %q", body["correlationId"])
	}
}

// countingBody records how many bytes a handler read.
type countingBody struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}
func (c *countingBody) Close() error { return nil }

func serveDirect(t *testing.T, h http.Handler, path, body string) (*httptest.ResponseRecorder, *countingBody) {
	t.Helper()
	cb := &countingBody{r: strings.NewReader(body)}
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Body = cb
	req.ContentLength = int64(len(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, cb
}

// TestS1aT5InputAndBodyBounds is S1a-T5.
func TestS1aT5InputAndBodyBounds(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk+"/invalid_input", func(t *testing.T) {
			counter := newCounting(resolver.NewStatic())
			opts := optsFor(sdk)
			opts.ResolverFactory = func(*definition.Revision) resolver.Resolver { return counter }
			s := start(t, normativeRoutes(), opts)
			for name, args := range map[string]string{
				"wrong type":       `{"name":5}`,
				"unknown property": `{"name":"alpha","extra":1}`,
				"over-long string": `{"name":"` + strings.Repeat("a", 65) + `"}`,
				"pattern":          `{"name":"ALPHA"}`,
				"missing required": `{}`,
				"non-object":       `[]`,
			} {
				e, _ := call(t, s, pathA, "catalog_get_project", args)
				isError(t, e, "invalid_input")
				if counter.total() != 0 {
					t.Fatalf("%s: resolver was called", name)
				}
			}
		})

		t.Run(sdk+"/body", func(t *testing.T) {
			sk := newSinks(t)
			opts := optsFor(sdk)
			opts.Telemetry = sk.tel
			h, err := runner.New(normativeRoutes(), opts)
			if err != nil {
				t.Fatal(err)
			}
			garbage := strings.Repeat("x", 4<<20) // not JSON on purpose

			// Unbound route: 404, zero bytes read, no tool name.
			rec, cb := serveDirect(t, h, "/catalog-c/mcp", garbage)
			if rec.Code != 404 || cb.n.Load() != 0 || strings.Contains(rec.Body.String(), "catalog_") {
				t.Fatalf("unbound: %d, read %d bytes", rec.Code, cb.n.Load())
			}

			// Bound, endpoint limit (16384) is the smaller one.
			rec, cb = serveDirect(t, h, pathA, garbage)
			if rec.Code != 413 || cb.n.Load() > 16384+1 {
				t.Fatalf("endpoint limit: %d, read %d bytes", rec.Code, cb.n.Load())
			}
			if strings.Contains(rec.Body.String(), "parse") || strings.Contains(rec.Body.String(), "jsonrpc") {
				t.Fatalf("413 came after parsing: %s", rec.Body.String())
			}

			// Bound, a test-lowered global cap is the smaller one.
			opts.GlobalListenerCap = 100
			h2, err := runner.New(normativeRoutes(), opts)
			if err != nil {
				t.Fatal(err)
			}
			rec, cb = serveDirect(t, h2, pathA, garbage[:5000])
			if rec.Code != 413 || cb.n.Load() > 101 {
				t.Fatalf("global cap: %d, read %d bytes", rec.Code, cb.n.Load())
			}

			// A body at exactly the cap is not refused by the cap.
			rec, _ = serveDirect(t, h2, pathA, rpc(1, "tools/list", "")+strings.Repeat(" ", 100-len(rpc(1, "tools/list", ""))))
			if rec.Code == 413 {
				t.Fatal("body of exactly cap bytes was refused")
			}
		})
	}
}

// barrier blocks calls until released, signalling entry.
type barrier struct {
	inner   resolver.Resolver
	entered chan struct{}
	release chan struct{}
	ignore  bool // ignore ctx cancellation while blocked
}

func (b *barrier) Resolve(ctx context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error) {
	b.entered <- struct{}{}
	if b.ignore {
		<-b.release
	} else {
		select {
		case <-b.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return b.inner.Resolve(ctx, rev, tool, args)
}

// TestS1aT7ConcurrencyAndTimeout is S1a-T7.
func TestS1aT7ConcurrencyAndTimeout(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk+"/quota", func(t *testing.T) {
			bar := &barrier{entered: make(chan struct{}, 16), release: make(chan struct{})}
			opts := withResolver(sdk, func(rev *definition.Revision, inner resolver.Resolver) resolver.Resolver {
				if rev.Endpoint == "catalog-a" {
					bar.inner = inner
					return bar
				}
				return inner
			})
			s := start(t, normativeRoutes(), opts)
			if s.sinks == nil {
				t.Fatal("no sinks")
			}
			type out struct {
				e envelope
			}
			results := make(chan out, 4)
			for i := 0; i < 4; i++ {
				go func() {
					r := s.post(t, pathA, rpc(1, "tools/call", `{"name":"catalog_get_project","arguments":{"name":"alpha"}}`), nil)
					results <- out{decode(t, r)}
				}()
			}
			for i := 0; i < 4; i++ {
				select {
				case <-bar.entered:
				case <-time.After(5 * time.Second):
					t.Fatal("calls did not reach the resolver")
				}
			}
			// One more on A is refused; B is not.
			e, _ := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
			isError(t, e, "quota_exceeded")
			if got := titleOf(t, s, pathB); got != "Alpha (catalog B)" {
				t.Fatalf("B was refused or wrong: %q", got)
			}
			close(bar.release)
			for i := 0; i < 4; i++ {
				o := <-results
				if r := result(t, o.e); r.IsError {
					t.Fatal("held call failed after release")
				}
			}
		})

		t.Run(sdk+"/timeout", func(t *testing.T) {
			dir := variantA(t, func(def, _ map[string]any) {
				def["spec"].(map[string]any)["limits"].(map[string]any)["callTimeout"] = "100ms"
			})
			for _, ignore := range []bool{false, true} {
				bar := &barrier{entered: make(chan struct{}, 4), release: make(chan struct{}), ignore: ignore}
				opts := withResolver(sdk, func(_ *definition.Revision, inner resolver.Resolver) resolver.Resolver {
					bar.inner = inner
					return bar
				})
				s := start(t, []runner.Route{dir}, opts)
				began := time.Now()
				e, _ := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
				isError(t, e, "timeout")
				if time.Since(began) > 3*time.Second {
					t.Fatal("timeout took too long")
				}
				close(bar.release)
			}
		})
	}
}
