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
	"net/url"
	"os"
	"strings"
	"time"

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

// Setup builds the provider. It never fails: any problem degrades to the
// no-op provider and logs one fixed-text warning.
func Setup(_ context.Context, cfg Config) *Provider {
	if !cfg.Enabled || strings.TrimSpace(cfg.Endpoint) == "" || strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")), "true") {
		return disabled()
	}
	target := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/") + "/v1/traces"
	if u, err := url.Parse(target); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		// Checked here so the exporter never logs the value it was given.
		slog.Warn("pa tracing disabled: setup failed", "reason", "endpoint")
		return disabled()
	}
	exp, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(target),
		otlptracehttp.WithTimeout(exportTimeout),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	if err != nil {
		slog.Warn("pa tracing disabled: setup failed", "reason", "exporter")
		return disabled()
	}
	return build(cfg, exp, queueSize, batchSize, batchInterval, exportTimeout)
}

func build(cfg Config, exp sdktrace.SpanExporter, queue, batch int, interval, timeout time.Duration) *Provider {
	res := resource.NewSchemaless(semconv.ServiceName(cfg.ServiceName))
	if env, err := resource.New(context.Background(), resource.WithFromEnv()); err == nil {
		// Env attributes win, except service.name, which is ours.
		if merged, err := resource.Merge(res, env); err == nil {
			res = merged
		}
	}
	dp := newDropProcessor(exp, cfg.Dropped, queue, batch, interval, timeout)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(dp),
		sdktrace.WithSampler(paSampler{}),
		sdktrace.WithIDGenerator(paIDGenerator{}),
		sdktrace.WithResource(res),
	)
	return &Provider{
		tracer:  tp.Tracer(TracerName),
		enabled: true,
		shutdown: func(ctx context.Context) error {
			return tp.Shutdown(ctx)
		},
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
