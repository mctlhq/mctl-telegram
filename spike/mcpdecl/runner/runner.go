// Package runner turns a reviewed route table into one http.Handler. It owns
// steps 1 to 4 of the pipeline: tracing, typed-error recovery, path-only
// endpoint binding and the capped body read. Steps 5 to 9 live in core and
// in the SDK adapters.
package runner

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/adapter"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/adapter/gosdk"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/adapter/mcpgo"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/core"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// SDK names.
const (
	SDKMCPGo = "mcp-go"
	SDKGoSDK = "go-sdk"
)

// DefaultGlobalListenerCap is the global request body cap.
const DefaultGlobalListenerCap = 1 << 20

// Route binds one path to one definition directory. ExpectedRevision is the
// revision digest from the reviewed route table; it never comes from the
// definition.
type Route struct {
	Path             string
	Dir              string
	ExpectedRevision string
}

// Options configure New.
type Options struct {
	SDK               string
	GlobalListenerCap int64
	Telemetry         *telemetry.Telemetry
	// ResolverFactory builds the resolver of one revision; default is the
	// static resolver behind the keyed cache.
	ResolverFactory func(*definition.Revision) resolver.Resolver
	// Adapter carries the per-SDK transport options (Host protection).
	Adapter adapter.Options
}

type endpoint struct {
	rev     *definition.Revision
	handler http.Handler
	cap     int64
}

type runner struct {
	routes map[string]*endpoint
	tel    *telemetry.Telemetry
}

// New loads every route first. Any refused definition is returned as its
// *definition.LoadError and no handler exists.
func New(routes []Route, opts Options) (http.Handler, error) {
	if opts.Telemetry == nil {
		return nil, errors.New("runner: telemetry is required")
	}
	if opts.SDK != SDKMCPGo && opts.SDK != SDKGoSDK {
		return nil, fmt.Errorf("runner: unknown SDK %q", opts.SDK)
	}
	globalCap := opts.GlobalListenerCap
	if globalCap <= 0 {
		globalCap = DefaultGlobalListenerCap
	}
	revs := make([]*definition.Revision, len(routes))
	for i, r := range routes {
		rev, err := definition.Load(r.Dir, r.ExpectedRevision)
		if err != nil {
			return nil, err
		}
		revs[i] = rev
	}
	run := &runner{routes: map[string]*endpoint{}, tel: opts.Telemetry}
	for i, r := range routes {
		if _, dup := run.routes[r.Path]; dup {
			return nil, fmt.Errorf("runner: duplicate route path")
		}
		rev := revs[i]
		var res resolver.Resolver
		if opts.ResolverFactory != nil {
			res = opts.ResolverFactory(rev)
		} else {
			res = resolver.NewCache(resolver.NewStatic())
		}
		c := core.New(rev, res)
		var h http.Handler
		if opts.SDK == SDKMCPGo {
			h = mcpgo.New(c, opts.Telemetry, opts.Adapter)
		} else {
			h = gosdk.New(c, opts.Telemetry, opts.Adapter)
		}
		capBytes := int64(rev.Limits.MaxRequestBytes)
		if globalCap < capBytes {
			capBytes = globalCap
		}
		run.routes[r.Path] = &endpoint{rev: rev, handler: h, cap: capBytes}
	}
	return run, nil
}

type trackedWriter struct {
	http.ResponseWriter
	wrote  bool
	status int
}

func (w *trackedWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
	}
	w.wrote = true
	w.ResponseWriter.WriteHeader(code)
}
func (w *trackedWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.status = http.StatusOK
	}
	w.wrote = true
	return w.ResponseWriter.Write(b)
}
func (w *trackedWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (w *trackedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (run *runner) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	// Step 1: tracing, the outermost layer.
	ctx, tc := run.tel.Start(r.Context())
	defer run.tel.End(ctx, tc)
	w := &trackedWriter{ResponseWriter: rw}

	// Step 2: typed-error recovery. The panic value is discarded unformatted.
	defer func() {
		if recover() != nil {
			tc.SetOutcome(string(core.Internal))
			if !w.wrote {
				writeJSON(w, http.StatusInternalServerError, `{"error":"internal","correlationId":"`+tc.CorrelationID+`"}`)
			}
		}
	}()

	// Step 3: endpoint binding from the request path only. Host is never read.
	ep, ok := run.routes[r.URL.Path]
	if !ok {
		tc.SetOutcome(string(core.NotFound))
		writeJSON(w, http.StatusNotFound, `{"error":"not_found"}`)
		return
	}
	tc.Bind(ep.rev.Tenant, ep.rev.Endpoint, ep.rev.Digest)

	// Step 4: capped body read before any JSON parsing.
	var body []byte
	if r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, ep.cap+1))
		if err != nil {
			tc.SetOutcome(string(core.InvalidInput))
			writeJSON(w, http.StatusBadRequest, `{"error":"invalid_input"}`)
			return
		}
		if int64(len(body)) > ep.cap {
			tc.SetOutcome(string(core.InvalidInput))
			tc.SetSize(int64(len(body)), 0)
			writeJSON(w, http.StatusRequestEntityTooLarge, `{"error":"request_too_large"}`)
			return
		}
	}
	r2 := r.Clone(ctx)
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	ep.handler.ServeHTTP(w, r2)
	if tc.Outcome() == "" {
		switch {
		case w.status >= 500:
			tc.SetOutcome(string(core.Internal))
		case w.status >= 400:
			tc.SetOutcome(string(core.InvalidInput))
		default:
			tc.SetOutcome(string(core.OK))
		}
	}
}
