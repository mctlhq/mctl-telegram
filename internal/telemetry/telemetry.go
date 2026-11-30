// Package telemetry builds the Personal Assistant trace provider.
//
// The provider is PA-scoped and never global: Setup does not call
// otel.SetTracerProvider or otel.SetTextMapPropagator, so every non-PA span
// site keeps seeing the global no-op provider. It is off unless tracing is
// enabled AND an OTLP endpoint is set AND OTEL_SDK_DISABLED is not true. A
// span is recorded only when its trace is rooted in a stored PA context with
// the sampled flag. Nothing here ever returns an error to a PA code path.
package telemetry

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// TracerName is the instrumentation scope of every PA span.
const TracerName = "mctl-telegram/pa"

const (
	queueSize     = 2048
	batchSize     = 256
	batchInterval = 5 * time.Second
	exportTimeout = 2 * time.Second
)

// DropCounter counts spans dropped before export. *metrics.Registry
// satisfies it.
type DropCounter interface{ AddPATraceSpansDropped(n int) }

// Config configures Setup.
type Config struct {
	Enabled     bool   // PA_TRACING_ENABLED
	Endpoint    string // OTEL_EXPORTER_OTLP_ENDPOINT, a base URL
	ServiceName string // "mctl-telegram" or "agent-worker-pa"
	Dropped     DropCounter
}

// Provider owns the PA tracer. The zero value is a disabled provider.
type Provider struct {
	tracer   trace.Tracer
	enabled  bool
	shutdown func(context.Context) error
	flush    func(context.Context) error
	proc     *dropProcessor
}

func disabled() *Provider {
	return &Provider{tracer: noop.NewTracerProvider().Tracer(TracerName)}
}

// Tracer returns the PA tracer; a no-op tracer when disabled.
func (p *Provider) Tracer() trace.Tracer {
	if p == nil || p.tracer == nil {
		return noop.NewTracerProvider().Tracer(TracerName)
	}
	return p.tracer
}

// Enabled reports whether spans are recorded.
func (p *Provider) Enabled() bool { return p != nil && p.enabled }

// Shutdown flushes and stops the exporter, bounded by ctx and exportTimeout.
func (p *Provider) Shutdown(ctx context.Context) error {
	if p == nil || p.shutdown == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, exportTimeout)
	defer cancel()
	return p.shutdown(ctx)
}

// ForceFlush exports the spans queued now and waits for that export,
// bounded by ctx and exportTimeout.
func (p *Provider) ForceFlush(ctx context.Context) error {
	if p == nil || p.flush == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, exportTimeout)
	defer cancel()
	return p.flush(ctx)
}

// Setup builds the provider. It never fails: any problem degrades to the
// no-op provider and logs one fixed-text warning.
func Setup(_ context.Context, cfg Config) *Provider {
	if !cfg.Enabled || strings.TrimSpace(cfg.Endpoint) == "" || strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")), "true") {
		return disabled()
	}
	target, ok := endpointURL(cfg.Endpoint)
	if !ok {
		// Checked here so the exporter never logs the value it was given.
		slog.Warn("pa tracing disabled: setup failed", "reason", "endpoint")
		return disabled()
	}
	exp, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(target),
		otlptracehttp.WithTimeout(exportTimeout),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
		// OTEL_EXPORTER_OTLP_HEADERS / _TRACES_HEADERS are not sent: the
		// in-cluster collector needs none, and a credential put there for
		// another exporter must not travel with PA spans.
		otlptracehttp.WithHeaders(map[string]string{}),
		// Spans go to the collector only: no HTTP(S)_PROXY, and no redirect
		// (a 3xx from the collector ends the export as a failed batch).
		otlptracehttp.WithHTTPClient(exportClient()),
	)
	if err != nil {
		slog.Warn("pa tracing disabled: setup failed", "reason", "exporter")
		return disabled()
	}
	return build(cfg, exp, queueSize, batchSize, batchInterval, exportTimeout)
}

// endpointURL returns the traces URL for a base OTLP endpoint, or false
// unless it is an http(s) URL without userinfo, query or fragment whose host
// is in-cluster (a *.svc or *.svc.cluster.local name) or loopback. PA spans
// are never sent off the cluster.
func endpointURL(endpoint string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "":
		return "", false
	case host == "localhost", strings.HasSuffix(host, ".svc"), strings.HasSuffix(host, ".svc.cluster.local"):
	default:
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return "", false
		}
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/v1/traces"
	return u.String(), true
}

// attrPrefix is the only span attribute namespace PA spans export; every
// key the PA code sets (pa.Attr*) is under it. Anything else a span might
// carry, such as an audit label like mctl.user.id, is removed at export.
const attrPrefix = "mctl.pa."

// namespaceRE is what a service.namespace value from the environment must
// match to be exported: a Kubernetes namespace name.
var namespaceRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// exportClient is the exporter's HTTP client: no proxy and no redirect.
func exportClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &http.Client{
		Transport:     tr,
		Timeout:       exportTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// exportResource is the whole resource every exported span carries:
// service.name (ours, never the environment's) and service.namespace when
// OTEL_RESOURCE_ATTRIBUTES sets a valid one. No other resource attribute is
// exported, whatever OTEL_RESOURCE_ATTRIBUTES or the SDK detectors add.
func exportResource(serviceName string) *resource.Resource {
	kv := []attribute.KeyValue{semconv.ServiceName(serviceName)}
	if v, ok := resource.Environment().Set().Value(semconv.ServiceNamespaceKey); ok && namespaceRE.MatchString(v.AsString()) {
		kv = append(kv, semconv.ServiceNamespace(v.AsString()))
	}
	return resource.NewSchemaless(kv...)
}

func build(cfg Config, exp sdktrace.SpanExporter, queue, batch int, interval, timeout time.Duration) *Provider {
	res := exportResource(cfg.ServiceName)
	dp := newDropProcessor(exp, cfg.Dropped, queue, batch, interval, timeout, cleaner(res, attrPrefix))
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(dp),
		sdktrace.WithSampler(paSampler{}),
		sdktrace.WithIDGenerator(paIDGenerator{}),
		sdktrace.WithResource(res),
	)
	return &Provider{
		tracer: tp.Tracer(TracerName), enabled: true, proc: dp,
		shutdown: tp.Shutdown, flush: tp.ForceFlush,
	}
}

// NewProvider returns an SDK provider with the PA sampler and id generator
// that exports synchronously to exp. It is for tests that record spans in
// memory; it is never installed globally.
func NewProvider(exp sdktrace.SpanExporter) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(exp), sdktrace.WithSampler(paSampler{}), sdktrace.WithIDGenerator(paIDGenerator{}),
	)
}
