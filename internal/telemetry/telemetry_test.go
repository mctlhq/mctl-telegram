package telemetry

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type counter struct{ n atomic.Int64 }

func (c *counter) AddPATraceSpansDropped(n int) { c.n.Add(int64(n)) }

var (
	tid = trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	sid = trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8}
)

func recorder() (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp), sdktrace.WithSampler(paSampler{}), sdktrace.WithIDGenerator(paIDGenerator{}))
	return tp, exp
}

func TestSamplerAndIDs(t *testing.T) {
	tp, exp := recorder()
	tr := tp.Tracer("t")

	// Unhinted root: dropped.
	_, s := tr.Start(context.Background(), "unhinted")
	s.End()
	if got := len(exp.GetSpans()); got != 0 {
		t.Fatalf("unhinted root recorded: %d", got)
	}
	// Hinted but unsampled: dropped.
	_, s = tr.Start(WithIDs(context.Background(), tid, sid, false), "unsampled")
	s.End()
	if got := len(exp.GetSpans()); got != 0 {
		t.Fatalf("unsampled hint recorded: %d", got)
	}
	// Hinted sampled root uses hinted ids; a child follows the parent.
	ctx, root := tr.Start(WithIDs(context.Background(), tid, sid, true), "root")
	_, child := tr.Start(ctx, "child")
	child.End()
	root.End()
	spans := exp.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("spans = %d", len(spans))
	}
	for _, sp := range spans {
		if sp.SpanContext.TraceID() != tid {
			t.Fatalf("trace id %s", sp.SpanContext.TraceID())
		}
		if sp.Name == "root" && sp.SpanContext.SpanID() != sid {
			t.Fatalf("root span id %s", sp.SpanContext.SpanID())
		}
	}
	// Child of an unsampled remote parent is dropped; of a sampled one, kept.
	exp.Reset()
	remote := func(flags trace.TraceFlags) context.Context {
		return trace.ContextWithRemoteSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid, TraceFlags: flags, Remote: true}))
	}
	_, s = tr.Start(remote(0), "off")
	s.End()
	_, s = tr.Start(remote(trace.FlagsSampled), "on")
	s.End()
	if sp := exp.GetSpans(); len(sp) != 1 || sp[0].Name != "on" || sp[0].Parent.SpanID() != sid {
		t.Fatalf("spans = %+v", sp)
	}
	// Hinted span id under a remote parent of the same trace.
	exp.Reset()
	att := trace.SpanID{9, 9, 9, 9, 9, 9, 9, 9}
	_, s = tr.Start(WithIDs(remote(trace.FlagsSampled), tid, att, true), "attempt")
	s.End()
	if sp := exp.GetSpans(); len(sp) != 1 || sp[0].SpanContext.SpanID() != att {
		t.Fatalf("attempt = %+v", sp)
	}
}

func TestSetupDoesNotTouchGlobals(t *testing.T) {
	tpBefore, propBefore := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	var _ propagation.TextMapPropagator = propBefore
	for _, cfg := range []Config{
		{},
		{Enabled: true},
		{Enabled: true, Endpoint: "http://127.0.0.1:1", ServiceName: "x"},
	} {
		p := Setup(context.Background(), cfg)
		if p.Enabled() != (cfg.Enabled && cfg.Endpoint != "") {
			t.Fatalf("Enabled() = %v for %+v", p.Enabled(), cfg)
		}
		_ = p.Shutdown(context.Background())
		if otel.GetTracerProvider() != tpBefore {
			t.Fatal("global tracer provider changed")
		}
		if _, ok := otel.GetTextMapPropagator().(propagation.TextMapPropagator); !ok {
			t.Fatal("propagator")
		}
	}
	// Global no-op provider records nothing.
	_, s := otel.Tracer("x").Start(context.Background(), "bg")
	if s.SpanContext().IsValid() || s.IsRecording() {
		t.Fatal("global span recorded")
	}
}

func TestDisabledOpensNoConnection(t *testing.T) {
	var conns atomic.Int64
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			c.Close()
		}
	}()
	ep := "http://" + ln.Addr().String()
	t.Run("flag off", func(t *testing.T) { Setup(context.Background(), Config{Endpoint: ep}) })
	t.Run("endpoint empty", func(t *testing.T) { Setup(context.Background(), Config{Enabled: true}) })
	t.Run("sdk disabled", func(t *testing.T) {
		t.Setenv("OTEL_SDK_DISABLED", "true")
		p := Setup(context.Background(), Config{Enabled: true, Endpoint: ep})
		if p.Enabled() {
			t.Fatal("enabled")
		}
		_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "x")
		s.End()
	})
	time.Sleep(50 * time.Millisecond)
	if conns.Load() != 0 {
		t.Fatalf("connections = %d", conns.Load())
	}
}

func TestExportRefusedCountsDrops(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &counter{}
	p := Setup(context.Background(), Config{Enabled: true, Endpoint: srv.URL, ServiceName: "t", Dropped: c})
	if !p.Enabled() {
		t.Fatal("not enabled")
	}
	for i := 0; i < 3; i++ {
		_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "s")
		s.End()
	}
	_ = p.Shutdown(context.Background())
	if c.n.Load() != 3 || hits.Load() == 0 {
		t.Fatalf("dropped = %d hits = %d", c.n.Load(), hits.Load())
	}
}

func TestBlackholeNeverBlocksAndCountsDrops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var open []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			open = append(open, c)
			mu.Unlock()
		}
	}()
	defer func() {
		ln.Close()
		mu.Lock()
		for _, c := range open {
			c.Close()
		}
		mu.Unlock()
	}()
	c := &counter{}
	exp, err := newTestExporter("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	p := build(Config{Enabled: true, ServiceName: "t", Dropped: c}, exp, 4, 2, time.Hour, 100*time.Millisecond)
	start := time.Now()
	const total = 50
	for i := 0; i < total; i++ {
		_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "s")
		s.End()
	}
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Fatalf("OnEnd blocked: %s", d)
	}
	sd := time.Now()
	_ = p.Shutdown(context.Background())
	if d := time.Since(sd); d > 3*time.Second {
		t.Fatalf("shutdown unbounded: %s", d)
	}
	if c.n.Load() == 0 {
		t.Fatal("no drops counted")
	}
	if c.n.Load() > total {
		t.Fatalf("over-counted: %d", c.n.Load())
	}
}

// AC19: a bad endpoint never fails start-up and never reaches a PA path: the
// provider either degrades to no-op or counts its spans as dropped.
func TestSetupBadEndpointNeverFails(t *testing.T) {
	c := &counter{}
	p := Setup(context.Background(), Config{Enabled: true, Endpoint: "http://[::1", ServiceName: "t", Dropped: c})
	_, s := p.Tracer().Start(WithIDs(context.Background(), tid, sid, true), "s")
	s.End()
	if err := p.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if p.Enabled() {
		t.Fatal("a bad endpoint must degrade to the no-op provider")
	}
}
