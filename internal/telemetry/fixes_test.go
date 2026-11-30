package telemetry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func sampledRemote() trace.SpanContext {
	return trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid, TraceFlags: trace.FlagsSampled, Remote: true})
}

// A hint names one span. A child started from the hinted span's context
// must get a fresh span id, never the hinted one (duplicate span ids).
func TestHintNotInheritedByChild(t *testing.T) {
	tp, exp := recorder()
	tr := tp.Tracer("t")
	att := trace.SpanID{9, 9, 9, 9, 9, 9, 9, 9}
	ctx, parent := tr.Start(WithIDs(TrustedParent(context.Background(), sampledRemote()), tid, att, true), "attempt")
	_, child := tr.Start(ctx, "child")
	child.End()
	parent.End()
	spans := exp.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("spans = %d", len(spans))
	}
	for _, sp := range spans {
		if sp.Name == "child" && (sp.SpanContext.SpanID() == att || sp.Parent.SpanID() != att) {
			t.Fatalf("child id %s parent %s", sp.SpanContext.SpanID(), sp.Parent.SpanID())
		}
	}
	// The same hint under another parent is not applied either.
	exp.Reset()
	other := trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: trace.SpanID{7, 7, 7, 7, 7, 7, 7, 7}, TraceFlags: trace.FlagsSampled, Remote: true})
	hinted := WithIDs(TrustedParent(context.Background(), sampledRemote()), tid, att, true)
	_, s := tr.Start(TrustedParent(hinted, other), "elsewhere")
	s.End()
	if sp := exp.GetSpans(); len(sp) != 1 || sp[0].SpanContext.SpanID() == att {
		t.Fatalf("hint applied under another parent: %+v", sp)
	}
}

// A sampled parent that did not come through TrustedParent (a request's
// own span context, a propagated header) is not followed, and neither is
// a trusted mark for another trace.
func TestSamplerFollowsOnlyTrustedParents(t *testing.T) {
	tp, exp := recorder()
	tr := tp.Tracer("t")
	_, s := tr.Start(trace.ContextWithRemoteSpanContext(context.Background(), sampledRemote()), "untrusted")
	s.End()
	otherTrace := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{9}, SpanID: sid, TraceFlags: trace.FlagsSampled, Remote: true})
	_, s = tr.Start(trace.ContextWithRemoteSpanContext(TrustedParent(context.Background(), sampledRemote()), otherTrace), "other-trace")
	s.End()
	// A hint under an untrusted parent does not make it a root.
	_, s = tr.Start(WithIDs(trace.ContextWithRemoteSpanContext(context.Background(), sampledRemote()), tid, sid, true), "hinted-untrusted")
	s.End()
	if n := len(exp.GetSpans()); n != 0 {
		t.Fatalf("recorded %d spans under untrusted parents", n)
	}
}

// gateExporter records calls, fails on concurrent use, and can be held.
type gateExporter struct {
	inflight  atomic.Int32
	overlap   atomic.Bool
	exported  atomic.Int64
	shutdowns atomic.Int32
	hold      chan struct{} // when non-nil, ExportSpans waits on it or ctx
	mu        sync.Mutex
	spans     []sdktrace.ReadOnlySpan
}

func (g *gateExporter) enter() {
	if g.inflight.Add(1) > 1 {
		g.overlap.Store(true)
	}
}

func (g *gateExporter) ExportSpans(ctx context.Context, s []sdktrace.ReadOnlySpan) error {
	g.enter()
	defer g.inflight.Add(-1)
	if g.hold != nil {
		select {
		case <-g.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	g.mu.Lock()
	g.spans = append(g.spans, s...)
	g.mu.Unlock()
	g.exported.Add(int64(len(s)))
	return nil
}

func (g *gateExporter) Shutdown(context.Context) error {
	g.enter()
	defer g.inflight.Add(-1)
	g.shutdowns.Add(1)
	return nil
}

func hintedSpan(tr trace.Tracer) {
	_, s := tr.Start(WithIDs(context.Background(), tid, sid, true), "s")
	s.End()
}

// ForceFlush exports what is queued and waits for it.
func TestForceFlushExportsQueued(t *testing.T) {
	g := &gateExporter{}
	p := build(Config{Enabled: true, ServiceName: "t"}, g, 16, 8, time.Hour, time.Second)
	for i := 0; i < 3; i++ {
		hintedSpan(p.Tracer())
	}
	if err := p.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := g.exported.Load(); got != 3 {
		t.Fatalf("exported after ForceFlush = %d", got)
	}
	_ = p.Shutdown(context.Background())
}

// The processor contract is exercised on the processor itself: after the
// SDK provider's Shutdown its tracers stop recording, so OnEnd would never
// see the spans the test counts.
//
// Every span is accounted for exactly once (exported or dropped) under
// concurrent OnEnd, ForceFlush and Shutdown, and the exporter is never
// called concurrently, Shutdown included.
func TestProcessorConcurrentLifecycle(t *testing.T) {
	for round := 0; round < 20; round++ {
		g := &gateExporter{}
		c := &counter{}
		p := build(Config{Enabled: true, ServiceName: "t", Dropped: c}, g, 8, 3, time.Millisecond, time.Second)
		var wg sync.WaitGroup
		var ended atomic.Int64
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 50; i++ {
					hintedSpan(p.Tracer())
					ended.Add(1)
				}
			}()
		}
		wg.Add(2)
		go func() { defer wg.Done(); _ = p.proc.ForceFlush(context.Background()) }()
		go func() { defer wg.Done(); time.Sleep(time.Millisecond); _ = p.proc.Shutdown(context.Background()) }()
		wg.Wait()
		_ = p.proc.Shutdown(context.Background())
		_ = p.proc.ForceFlush(context.Background())
		if g.overlap.Load() {
			t.Fatal("exporter called concurrently")
		}
		if g.shutdowns.Load() != 1 {
			t.Fatalf("exporter shutdowns = %d", g.shutdowns.Load())
		}
		if got := g.exported.Load() + c.n.Load(); got != ended.Load() {
			t.Fatalf("exported %d + dropped %d != ended %d", g.exported.Load(), c.n.Load(), ended.Load())
		}
	}
}

// A Shutdown whose deadline passes while an export hangs returns at the
// deadline; what was not exported is counted once, nothing is exported
// after the deadline, and the exporter's Shutdown still runs once, after
// the export (never concurrently with it).
func TestShutdownDeadlineAbandonsOnce(t *testing.T) {
	g := &gateExporter{hold: make(chan struct{})}
	c := &counter{}
	p := build(Config{Enabled: true, ServiceName: "t", Dropped: c}, g, 64, 2, time.Hour, 300*time.Millisecond)
	for i := 0; i < 10; i++ {
		hintedSpan(p.Tracer())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := p.proc.Shutdown(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown err = %v", err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("shutdown not bounded by ctx: %s", d)
	}
	// The collector recovers right after the deadline: only the batch in
	// flight may still complete; nothing else is sent.
	close(g.hold)
	select {
	case <-p.proc.done:
	case <-time.After(2 * time.Second):
		t.Fatal("run goroutine did not finish")
	}
	if g.overlap.Load() || g.shutdowns.Load() != 1 {
		t.Fatalf("overlap=%v shutdowns=%d", g.overlap.Load(), g.shutdowns.Load())
	}
	if g.exported.Load() > 2 || g.exported.Load()+c.n.Load() != 10 {
		t.Fatalf("exported %d dropped %d, want at most one batch exported and 10 in all", g.exported.Load(), c.n.Load())
	}
	// After shutdown: a new span is counted, never queued; repeat calls are safe.
	before := c.n.Load()
	hintedSpan(p.Tracer())
	if c.n.Load() != before+1 {
		t.Fatalf("post-shutdown span not counted: %d", c.n.Load())
	}
	if err := p.proc.Shutdown(context.Background()); err != nil {
		t.Fatalf("second shutdown: %v", err)
	}
	if err := p.proc.ForceFlush(context.Background()); err != nil {
		t.Fatalf("flush after shutdown: %v", err)
	}
}

// Only service.name (ours) and a valid service.namespace leave the
// process, whatever the environment says; span attributes outside
// mctl.pa.* (an audit label such as mctl.user.id) are removed at export.
func TestExportResourceAndAttributeAllowlist(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.namespace=mctl-telegram,k8s.pod.name=pod-1,mctl.user.id=1001,service.name=evil")
	t.Setenv("OTEL_SERVICE_NAME", "evil")
	exp := tracetest.NewInMemoryExporter()
	p := build(Config{Enabled: true, ServiceName: "mctl-telegram"}, exp, 16, 8, time.Hour, time.Second)
	_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "s",
		trace.WithAttributes(attribute.String("mctl.pa.result", "ok"), attribute.Int64("mctl.user.id", 1001)))
	s.AddEvent("e")
	s.End()
	if err := p.flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("spans = %d", len(spans))
	}
	got := map[string]string{}
	for _, kv := range spans[0].Resource.Attributes() {
		got[string(kv.Key)] = kv.Value.Emit()
	}
	want := map[string]string{"service.name": "mctl-telegram", "service.namespace": "mctl-telegram"}
	if len(got) != len(want) || got["service.name"] != want["service.name"] || got["service.namespace"] != want["service.namespace"] {
		t.Fatalf("resource = %v", got)
	}
	if a := spans[0].Attributes; len(a) != 1 || a[0].Key != "mctl.pa.result" {
		t.Fatalf("attributes = %v", a)
	}
	if len(spans[0].Events) != 0 {
		t.Fatal("events exported")
	}
	_ = p.Shutdown(context.Background())

	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "service.namespace=Bad_NS!")
	if v, ok := exportResource("x").Set().Value("service.namespace"); ok {
		t.Fatalf("invalid namespace exported: %v", v.AsString())
	}
}

func TestEndpointURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://otel-collector.monitoring.svc.cluster.local:4318": "http://otel-collector.monitoring.svc.cluster.local:4318/v1/traces",
		"http://otel-collector.monitoring.svc:4318/":              "http://otel-collector.monitoring.svc:4318/v1/traces",
		"http://127.0.0.1:4318":                                   "http://127.0.0.1:4318/v1/traces",
		"http://localhost:4318":                                   "http://localhost:4318/v1/traces",
		"https://collector.example.com":                           "",
		"http://user:pass@otel.monitoring.svc.cluster.local:4318": "",
		"http://otel.monitoring.svc.cluster.local:4318/?token=x":  "",
		"http://otel.monitoring.svc.cluster.local:4318/#frag":     "",
		"http://10.0.0.5:4318":                                    "",
		"ftp://otel.monitoring.svc.cluster.local":                 "",
		"http://svc.cluster.local.evil.com":                       "",
		"http://[::1":                                             "",
	} {
		got, ok := endpointURL(in)
		if (want == "") == ok || got != want {
			t.Errorf("endpointURL(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

// OTEL_EXPORTER_OTLP_HEADERS never travels with PA spans.
func TestEnvHeadersNotSent(t *testing.T) {
	var auth atomic.Value
	auth.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization") + r.Header.Get("X-Extra"))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Bearer%20secret,X-Extra=1")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_HEADERS", "Authorization=Bearer%20secret2")
	p := Setup(context.Background(), Config{Enabled: true, Endpoint: srv.URL, ServiceName: "t"})
	if !p.Enabled() {
		t.Fatal("not enabled")
	}
	hintedSpan(p.Tracer())
	_ = p.Shutdown(context.Background())
	if v := auth.Load().(string); v != "" {
		t.Fatalf("env headers sent: %q", v)
	}
}

// #1584 review: the exporter follows no redirect. A collector answering 307
// to another host gets the batch counted as dropped, and the other host
// sees nothing. (No proxy is exportClient's Proxy == nil; Go never proxies
// a loopback target, so a loopback test could not show it.)
func TestExportFollowsNoRedirect(t *testing.T) {
	var elsewhere atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/v1/traces", http.StatusTemporaryRedirect)
	}))
	defer collector.Close()
	c := &counter{}
	p := Setup(context.Background(), Config{Enabled: true, Endpoint: collector.URL, ServiceName: "t", Dropped: c})
	if !p.Enabled() {
		t.Fatal("not enabled")
	}
	_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "s")
	s.End()
	_ = p.Shutdown(context.Background())
	if elsewhere.Load() != 0 {
		t.Fatalf("redirected %d times", elsewhere.Load())
	}
	if c.n.Load() != 1 {
		t.Fatalf("dropped = %d, want the redirected span counted", c.n.Load())
	}
}

func TestExportClientHasNoProxy(t *testing.T) {
	c := exportClient()
	if tr, ok := c.Transport.(*http.Transport); !ok || tr.Proxy != nil || c.CheckRedirect == nil {
		t.Fatal("export client follows a proxy or redirects")
	}
}
