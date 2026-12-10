package s1a

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

// The reviewed route table. The revision digests live here and in the design
// table only, never inside a definition.
const (
	revisionA = "sha256:60b71bca089469eaa89aaaa936e4bccc8a97e004a23a9a4d2d4d793afd4973d0"
	revisionB = "sha256:74c482aaff6e790f9ded4ade4529609c1b1c4548c442a192c8848853dba7d459"
	pathA     = "/catalog-a/mcp"
	pathB     = "/catalog-b/mcp"
	protocol  = "2025-11-25"
)

var sdks = []string{runner.SDKMCPGo, runner.SDKGoSDK}

func normativeRoutes() []runner.Route {
	return []runner.Route{
		{Path: pathA, Dir: filepath.Join("..", "fixtures", "catalog-a"), ExpectedRevision: revisionA},
		{Path: pathB, Dir: filepath.Join("..", "fixtures", "catalog-b"), ExpectedRevision: revisionB},
	}
}

// syncBuffer is a goroutine-safe log sink.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// sinks are the in-memory log, span and metric sinks.
type sinks struct {
	logs   *syncBuffer
	spans  *tracetest.SpanRecorder
	reader *metric.ManualReader
	tel    *telemetry.Telemetry
}

func newSinks(t testing.TB) *sinks {
	t.Helper()
	s := &sinks{logs: &syncBuffer{}, spans: tracetest.NewSpanRecorder(), reader: metric.NewManualReader()}
	tel, err := telemetry.New(telemetry.Config{LogWriter: s.logs, SpanProcessors: []sdktrace.SpanProcessor{s.spans}, MetricReader: s.reader})
	if err != nil {
		t.Fatal(err)
	}
	s.tel = tel
	return s
}

// dump renders every sink to one string for sentinel scans.
func (s *sinks) dump(t testing.TB) string {
	t.Helper()
	var out bytes.Buffer
	out.WriteString(s.logs.String())
	for _, sp := range s.spans.Ended() {
		out.WriteString(sp.Name())
		for _, kv := range sp.Attributes() {
			out.WriteString(string(kv.Key) + "=" + kv.Value.Emit() + ";")
		}
		for _, ev := range sp.Events() {
			out.WriteString(ev.Name)
		}
		out.WriteString(sp.Status().Description)
	}
	var rm metricdata.ResourceMetrics
	if err := s.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rm)
	out.Write(b)
	return out.String()
}

type server struct {
	*httptest.Server
	sinks *sinks
}

func start(t testing.TB, routes []runner.Route, opts runner.Options) *server {
	t.Helper()
	s := newSinks(t)
	opts.Telemetry = s.tel
	h, err := runner.New(routes, opts)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &server{Server: ts, sinks: s}
}

type response struct {
	Status int
	Header http.Header
	Body   []byte
}

func (s *server) post(t testing.TB, path string, body string, hdr map[string]string) response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, s.URL+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := testClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return response{Status: resp.StatusCode, Header: resp.Header, Body: b}
}

func rpc(id int, method, params string) string {
	if params == "" {
		params = "{}"
	}
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"` + method + `","params":` + params + `}`
}

// envelope is a decoded JSON-RPC response.
type envelope struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decode(t testing.TB, r response) envelope {
	t.Helper()
	var e envelope
	if err := json.Unmarshal(r.Body, &e); err != nil {
		t.Fatalf("response is not a JSON-RPC envelope (status %d)", r.Status)
	}
	return e
}

func call(t testing.TB, s *server, path, tool, args string) (envelope, response) {
	t.Helper()
	r := s.post(t, path, rpc(1, "tools/call", `{"name":"`+tool+`","arguments":`+args+`}`), nil)
	return decode(t, r), r
}

// toolResult is a decoded CallToolResult.
type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
	Meta              json.RawMessage `json:"_meta"`
}

func result(t testing.TB, e envelope) toolResult {
	t.Helper()
	var r toolResult
	if e.Error != nil {
		t.Fatalf("unexpected JSON-RPC error %d", e.Error.Code)
	}
	if err := json.Unmarshal(e.Result, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// testClient has its own transport so that S1a-T10 can replace
// http.DefaultTransport with a counting refuser and still reach loopback.
var testClient = &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}

func optsFor(sdk string) runner.Options { return runner.Options{SDK: sdk} }
