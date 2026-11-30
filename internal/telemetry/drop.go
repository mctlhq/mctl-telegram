package telemetry

import (
	"context"
	"sync"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// dropProcessor is a span processor with a bounded queue that counts every
// span it cannot export. OnEnd never blocks.
type dropProcessor struct {
	exp      sdktrace.SpanExporter
	dropped  DropCounter
	queue    chan sdktrace.ReadOnlySpan
	batch    int
	interval time.Duration
	timeout  time.Duration

	mu     sync.Mutex
	closed bool
	stop   chan struct{}
	done   chan struct{}
}

var _ sdktrace.SpanProcessor = (*dropProcessor)(nil)

func newDropProcessor(exp sdktrace.SpanExporter, dropped DropCounter, queue, batch int, interval, timeout time.Duration) *dropProcessor {
	p := &dropProcessor{
		exp: exp, dropped: dropped,
		queue: make(chan sdktrace.ReadOnlySpan, queue),
		batch: batch, interval: interval, timeout: timeout,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	go p.run()
	return p
}

func (p *dropProcessor) drop(n int) {
	if p.dropped != nil && n > 0 {
		p.dropped.AddPATraceSpansDropped(n)
	}
}

func (p *dropProcessor) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

func (p *dropProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	if !s.SpanContext().IsSampled() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		p.drop(1)
		return
	}
	select {
	case p.queue <- s:
	default:
		p.drop(1)
	}
}

func (p *dropProcessor) export(batch []sdktrace.ReadOnlySpan) {
	if len(batch) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	if err := p.exp.ExportSpans(ctx, batch); err != nil {
		p.drop(len(batch))
	}
}

func (p *dropProcessor) run() {
	defer close(p.done)
	t := time.NewTicker(p.interval)
	defer t.Stop()
	var buf []sdktrace.ReadOnlySpan
	flush := func() {
		p.export(buf)
		buf = nil
	}
	for {
		select {
		case s := <-p.queue:
			buf = append(buf, s)
			if len(buf) >= p.batch {
				flush()
			}
		case <-t.C:
			flush()
		case <-p.stop:
			for {
				select {
				case s := <-p.queue:
					buf = append(buf, s)
				default:
					flush()
					return
				}
			}
		}
	}
}

// ForceFlush is a no-op: export is periodic and best effort.
func (p *dropProcessor) ForceFlush(context.Context) error { return nil }

// Shutdown stops intake and flushes under ctx. Spans not flushed in time are
// counted as dropped.
func (p *dropProcessor) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	close(p.stop)
	p.mu.Unlock()
	select {
	case <-p.done:
	case <-ctx.Done():
		// The loop is still in an export bounded by its own timeout; it
		// counts that batch as dropped itself if the export fails.
	}
	// Bounded: do not wait on the exporter past the deadline.
	done := make(chan struct{})
	go func() { _ = p.exp.Shutdown(ctx); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return nil
}
