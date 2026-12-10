// Package telemetry is the allowlisted sink layer: an slog handler, an OTel
// span processor and an OTel metric view that let only the allowlisted
// metadata through. SDK and net/http log records lose message and attributes.
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log"
	"log/slog"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Unknown labels a tool before the tool allowlist accepted it.
const Unknown = "unknown"

// AllowedKeys is the closed attribute allowlist for logs, spans and metrics.
var AllowedKeys = []string{"tenant", "endpoint", "revision", "tool", "correlation_id", "outcome", "duration_ms", "bytes", "count"}

var allowed = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range AllowedKeys {
		m[k] = true
	}
	return m
}()

// allowlistHandler filters records. source == "" is S1a's own code: the
// message is a fixed event name and only allowlisted attributes survive. A
// non-empty source marks SDK or net/http output: message and attributes are
// dropped, only level and the source tag remain.
type allowlistHandler struct {
	inner  slog.Handler
	source string
}

func (h *allowlistHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.inner.Enabled(ctx, l)
}

func (h *allowlistHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.source != "" {
		out := slog.NewRecord(r.Time, r.Level, h.source+" log", 0)
		out.AddAttrs(slog.String("source", h.source))
		return h.inner.Handle(ctx, out)
	}
	out := slog.NewRecord(r.Time, r.Level, r.Message, 0)
	r.Attrs(func(a slog.Attr) bool {
		if allowed[a.Key] && a.Value.Kind() != slog.KindGroup && a.Value.Kind() != slog.KindAny && a.Value.Kind() != slog.KindLogValuer {
			out.AddAttrs(a)
		}
		return true
	})
	return h.inner.Handle(ctx, out)
}

func (h *allowlistHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if h.source != "" {
		return h
	}
	var keep []slog.Attr
	for _, a := range attrs {
		if allowed[a.Key] && a.Value.Kind() != slog.KindGroup && a.Value.Kind() != slog.KindAny && a.Value.Kind() != slog.KindLogValuer {
			keep = append(keep, a)
		}
	}
	return &allowlistHandler{inner: h.inner.WithAttrs(keep), source: h.source}
}

func (h *allowlistHandler) WithGroup(string) slog.Handler { return h }

// spanFilter forwards finished spans with only allowlisted attributes, no
// events and no status description.
type spanFilter struct{ next sdktrace.SpanProcessor }

type filteredSpan struct{ sdktrace.ReadOnlySpan }

func (f filteredSpan) Attributes() []attribute.KeyValue {
	var out []attribute.KeyValue
	for _, kv := range f.ReadOnlySpan.Attributes() {
		if allowed[string(kv.Key)] {
			out = append(out, kv)
		}
	}
	return out
}
func (filteredSpan) Events() []sdktrace.Event { return nil }
func (f filteredSpan) Status() sdktrace.Status {
	s := f.ReadOnlySpan.Status()
	s.Description = ""
	return s
}

func (p spanFilter) OnStart(ctx context.Context, s sdktrace.ReadWriteSpan) { p.next.OnStart(ctx, s) }
func (p spanFilter) OnEnd(s sdktrace.ReadOnlySpan)                         { p.next.OnEnd(filteredSpan{s}) }
func (p spanFilter) Shutdown(ctx context.Context) error                    { return p.next.Shutdown(ctx) }
func (p spanFilter) ForceFlush(ctx context.Context) error                  { return p.next.ForceFlush(ctx) }

// Config attaches sinks. Nil members disable that signal's sink.
type Config struct {
	LogWriter      io.Writer
	SpanProcessors []sdktrace.SpanProcessor
	MetricReader   sdkmetric.Reader
}

// Telemetry owns the logger, tracer and instruments.
type Telemetry struct {
	logger *slog.Logger
	base   slog.Handler
	tp     *sdktrace.TracerProvider
	mp     *sdkmetric.MeterProvider
	calls  metric.Int64Counter
	dur    metric.Float64Histogram
}

// New builds a Telemetry from cfg.
func New(cfg Config) (*Telemetry, error) {
	w := cfg.LogWriter
	if w == nil {
		w = io.Discard
	}
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo, ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		return a
	}})
	t := &Telemetry{base: base}
	t.logger = slog.New(&allowlistHandler{inner: base})

	var tpOpts []sdktrace.TracerProviderOption
	for _, p := range cfg.SpanProcessors {
		tpOpts = append(tpOpts, sdktrace.WithSpanProcessor(spanFilter{next: p}))
	}
	t.tp = sdktrace.NewTracerProvider(tpOpts...)

	var mpOpts []sdkmetric.Option
	if cfg.MetricReader != nil {
		mpOpts = append(mpOpts, sdkmetric.WithReader(cfg.MetricReader))
	}
	filter := attribute.NewAllowKeysFilter(attributeKeys()...)
	mpOpts = append(mpOpts,
		sdkmetric.WithView(sdkmetric.NewView(sdkmetric.Instrument{Name: "mcpdecl.*"}, sdkmetric.Stream{AttributeFilter: filter})))
	t.mp = sdkmetric.NewMeterProvider(mpOpts...)
	m := t.mp.Meter("mcpdecl")
	var err error
	if t.calls, err = m.Int64Counter("mcpdecl.calls"); err != nil {
		return nil, err
	}
	if t.dur, err = m.Float64Histogram("mcpdecl.duration", metric.WithUnit("ms")); err != nil {
		return nil, err
	}
	return t, nil
}

func attributeKeys() []attribute.Key {
	var ks []attribute.Key
	for _, k := range AllowedKeys {
		ks = append(ks, attribute.Key(k))
	}
	return ks
}

// Logger is S1a's own allowlisted logger.
func (t *Telemetry) Logger() *slog.Logger { return t.logger }

// SDKLogger is for an MCP SDK: only level and source "sdk" reach the sink.
func (t *Telemetry) SDKLogger() *slog.Logger {
	return slog.New(&allowlistHandler{inner: t.base, source: "sdk"})
}

// HTTPErrorLog is for net/http.Server.ErrorLog: only level and source "http".
func (t *Telemetry) HTTPErrorLog() *log.Logger {
	return slog.NewLogLogger(&allowlistHandler{inner: t.base, source: "http"}, slog.LevelError)
}

// Shutdown flushes providers.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	err := t.tp.Shutdown(ctx)
	if e := t.mp.Shutdown(ctx); err == nil {
		err = e
	}
	return err
}

// NewCorrelationID returns a random 128-bit id as 32 hex characters.
func NewCorrelationID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("telemetry: no entropy")
	}
	return hex.EncodeToString(b[:])
}

// Call is the per-request record, created by the outermost layer.
type Call struct {
	mu            sync.Mutex
	CorrelationID string
	tenant        string
	endpoint      string
	revision      string
	tool          string
	outcome       string
	bytes         int64
	count         int64
	start         time.Time
	span          trace.Span
}

type ctxKey struct{}

// Start begins the outermost span and mints the correlation id.
func (t *Telemetry) Start(ctx context.Context) (context.Context, *Call) {
	ctx, span := t.tp.Tracer("mcpdecl").Start(ctx, "mcpdecl.request")
	c := &Call{CorrelationID: NewCorrelationID(), tool: Unknown, tenant: Unknown, endpoint: Unknown, revision: Unknown, outcome: "", start: time.Now(), span: span}
	return context.WithValue(ctx, ctxKey{}, c), c
}

// FromContext returns the request's Call, or a detached one so callers
// never need a nil check.
func FromContext(ctx context.Context) *Call {
	if c, ok := ctx.Value(ctxKey{}).(*Call); ok {
		return c
	}
	return &Call{CorrelationID: NewCorrelationID(), tool: Unknown, tenant: Unknown, endpoint: Unknown, revision: Unknown, outcome: "", start: time.Now(), span: trace.SpanFromContext(context.Background())}
}

// Bind records the endpoint identity after endpoint binding.
func (c *Call) Bind(tenant, endpoint, revision string) {
	c.mu.Lock()
	c.tenant, c.endpoint, c.revision = tenant, endpoint, revision
	c.mu.Unlock()
}

// SetTool records the tool id; call it only after the tool allowlist accepted it.
func (c *Call) SetTool(id string) { c.mu.Lock(); c.tool = id; c.mu.Unlock() }

// Tool returns the recorded tool label.
func (c *Call) Tool() string { c.mu.Lock(); defer c.mu.Unlock(); return c.tool }

// Outcome returns the recorded outcome, empty when none was set.
func (c *Call) Outcome() string { c.mu.Lock(); defer c.mu.Unlock(); return c.outcome }

// SetOutcome records the typed outcome.
func (c *Call) SetOutcome(o string) { c.mu.Lock(); c.outcome = o; c.mu.Unlock() }

// SetSize records bounded size and count.
func (c *Call) SetSize(bytes, count int64) {
	c.mu.Lock()
	c.bytes, c.count = bytes, count
	c.mu.Unlock()
}

// End records the span attributes, one log line and the metrics.
func (t *Telemetry) End(ctx context.Context, c *Call) {
	c.mu.Lock()
	tenant, endpoint, revision, tool, outcome := c.tenant, c.endpoint, c.revision, c.tool, c.outcome
	bytes, count := c.bytes, c.count
	c.mu.Unlock()
	ms := float64(time.Since(c.start)) / float64(time.Millisecond)
	c.span.SetAttributes(
		attribute.String("tenant", tenant), attribute.String("endpoint", endpoint),
		attribute.String("revision", revision), attribute.String("tool", tool),
		attribute.String("correlation_id", c.CorrelationID), attribute.String("outcome", outcome),
		attribute.Float64("duration_ms", ms), attribute.Int64("bytes", bytes), attribute.Int64("count", count),
	)
	c.span.End()
	t.logger.LogAttrs(ctx, slog.LevelInfo, "mcpdecl.call",
		slog.String("tenant", tenant), slog.String("endpoint", endpoint), slog.String("revision", revision),
		slog.String("tool", tool), slog.String("correlation_id", c.CorrelationID), slog.String("outcome", outcome),
		slog.Float64("duration_ms", ms), slog.Int64("bytes", bytes), slog.Int64("count", count))
	attrs := metric.WithAttributes(attribute.String("tenant", tenant), attribute.String("endpoint", endpoint),
		attribute.String("tool", tool), attribute.String("outcome", outcome))
	t.calls.Add(ctx, 1, attrs)
	t.dur.Record(ctx, ms, attrs)
}
