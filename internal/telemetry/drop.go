package telemetry

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// dropProcessor is a span processor with a bounded queue that counts every
// span it does not see confirmed by the exporter. Its contract:
//
//   - OnEnd never blocks. A span is either queued or counted as dropped
//     right there (queue full, or the processor shut down).
//   - Only the run goroutine receives from the queue and only it calls the
//     exporter (ExportSpans, then Shutdown last), so exporter calls are
//     serialized and every queued span is counted at most once, by that
//     goroutine: exported, or dropped.
//   - The queue channel is never closed; admission and shutdown are ordered
//     by mu, so OnEnd cannot send after Shutdown marked the processor
//     closed, and there is no send on a closed channel.
//   - ForceFlush exports what is queued now and waits for it, bounded by
//     its context.
//   - Shutdown is bounded by its context. If the deadline passes first, the
//     run goroutine stops exporting: it finishes the export in flight
//     (itself bounded by timeout) and counts everything still held as
//     dropped without sending it. Repeated Shutdown calls are no-ops.
//
// "Dropped" means not confirmed exported. A batch whose export timed out is
// counted as dropped although the collector may have received it: a timeout
// is ambiguous, and the counter errs toward reporting a possible loss.
type dropProcessor struct {
	exp      sdktrace.SpanExporter
	dropped  DropCounter
	queue    chan sdktrace.ReadOnlySpan
	batch    int
	interval time.Duration
	timeout  time.Duration
	clean    func(sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan

	mu       sync.Mutex
	closed   bool
	stop     chan struct{} // closed by the first Shutdown
	done     chan struct{} // closed when run returns
	flushReq chan chan struct{}
	abandon  atomic.Bool // set when Shutdown's deadline passed
}

var _ sdktrace.SpanProcessor = (*dropProcessor)(nil)

func newDropProcessor(exp sdktrace.SpanExporter, dropped DropCounter, queue, batch int, interval, timeout time.Duration, clean func(sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan) *dropProcessor {
	p := &dropProcessor{
		exp: exp, dropped: dropped,
		queue: make(chan sdktrace.ReadOnlySpan, queue),
		batch: batch, interval: interval, timeout: timeout, clean: clean,
		stop: make(chan struct{}), done: make(chan struct{}), flushReq: make(chan chan struct{}),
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

// export sends spans in batches. Called only from run.
func (p *dropProcessor) export(spans []sdktrace.ReadOnlySpan) {
	for len(spans) > 0 {
		n := min(len(spans), p.batch)
		b := spans[:n]
		spans = spans[n:]
		if p.abandon.Load() {
			p.drop(n)
			continue
		}
		if p.clean != nil {
			out := make([]sdktrace.ReadOnlySpan, len(b))
			for i, s := range b {
				out[i] = p.clean(s)
			}
			b = out
		}
		ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
		err := p.exp.ExportSpans(ctx, b)
		cancel()
		if err != nil {
			p.drop(n)
		}
	}
}

// drain moves up to max queued spans into buf without blocking.
func (p *dropProcessor) drain(buf []sdktrace.ReadOnlySpan, max int) []sdktrace.ReadOnlySpan {
	for i := 0; i < max; i++ {
		select {
		case s := <-p.queue:
			buf = append(buf, s)
		default:
			return buf
		}
	}
	return buf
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
		case ack := <-p.flushReq:
			buf = p.drain(buf, cap(p.queue))
			flush()
			close(ack)
		case <-p.stop:
			// Closed is set under mu before stop is closed, so no span
			// enters the queue any more: this drain ends.
			buf = p.drain(buf, cap(p.queue))
			flush()
			ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
			_ = p.exp.Shutdown(ctx)
			cancel()
			return
		}
	}
}

// ForceFlush exports every span queued when it is called and waits for that
// export, bounded by ctx. After Shutdown it is a no-op.
func (p *dropProcessor) ForceFlush(ctx context.Context) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return nil
	}
	ack := make(chan struct{})
	select {
	case p.flushReq <- ack:
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-ack:
		return nil
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown stops intake and waits, bounded by ctx, for the queue to be
// exported and the exporter shut down. On the deadline it returns ctx's
// error and leaves the run goroutine to count what it still holds as
// dropped (see the type comment). It is safe to call more than once.
func (p *dropProcessor) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.stop)
	}
	p.mu.Unlock()
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		p.abandon.Store(true)
		return ctx.Err()
	}
}

// cleaner returns the export-boundary filter: every span leaves with res as
// its whole resource, only the attributes whose key starts with prefix, no
// events, no links and an empty status description. The SDK merges
// OTEL_RESOURCE_ATTRIBUTES and OTEL_SERVICE_NAME into the provider's
// resource whatever it is given (sdktrace.WithResource), so the allowlist
// is enforced here, on what is actually sent.
func cleaner(res *resource.Resource, prefix string) func(sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan {
	return func(s sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan {
		st := tracetest.SpanStubFromReadOnlySpan(s)
		st.Resource = res
		var kv []attribute.KeyValue
		for _, a := range st.Attributes {
			if strings.HasPrefix(string(a.Key), prefix) {
				kv = append(kv, a)
			}
		}
		st.Attributes = kv
		st.Events, st.Links = nil, nil
		st.Status.Description = ""
		return st.Snapshot()
	}
}
