package s1a

import (
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/sitehandler"
)

func siteServer(t testing.TB, hooks sitehandler.Hooks, errLog *syncBuffer) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(sitehandler.New(hooks))
	if errLog != nil {
		ts.Config.ErrorLog = log.New(errLog, "", 0)
	}
	ts.Start()
	t.Cleanup(ts.Close)
	return ts
}

func sitePost(t testing.TB, ts *httptest.Server, body string) (int, http.Header, []byte, error) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, ts.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := testClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b, nil
}

// TestSiteHandlerT1 runs S1a-T1 against the option A handler. Deviations are
// recorded for RESULTS.md, not fixed and not failed: the handler is measured,
// not shipped.
func TestSiteHandlerT1(t *testing.T) {
	ts := siteServer(t, sitehandler.Hooks{}, nil)
	rec := func(name string, ok bool) { t.Logf("RECORD sitehandler T1 %s: pass=%v", name, ok) }

	_, h, body, err := sitePost(t, ts, rpc(1, "initialize", initParams))
	if err != nil {
		t.Fatal(err)
	}
	var e envelope
	_ = jsonUnmarshal(body, &e)
	var init struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = jsonUnmarshal(e.Result, &init)
	rec("initialize negotiates "+protocol, init.ProtocolVersion == protocol)
	rec("no Mcp-Session-Id", h.Get("Mcp-Session-Id") == "")

	_, _, body, _ = sitePost(t, ts, rpc(2, "tools/list", ""))
	_ = jsonUnmarshal(body, &e)
	var list struct {
		Tools []map[string]any `json:"tools"`
	}
	_ = jsonUnmarshal(e.Result, &list)
	want := definitionTools(t, "catalog-a")
	names := map[string]map[string]any{}
	for _, tl := range list.Tools {
		names[tl["name"].(string)] = tl
	}
	rec("tools/list names equal the definition", reflect.DeepEqual(sortedNames(names), sortedNames(want)))
	schemasEqual := true
	for id, w := range want {
		for _, k := range []string{"inputSchema", "outputSchema"} {
			if !reflect.DeepEqual(names[id][k], jsonValue(t, mustJSON(t, w[k]))) {
				schemasEqual = false
			}
		}
	}
	rec("input and output schemas equal the definition", schemasEqual)

	_, _, body, _ = sitePost(t, ts, rpc(3, "tools/call", `{"name":"catalog_get_project","arguments":{"name":"alpha"}}`))
	_ = jsonUnmarshal(body, &e)
	res := result(t, e)
	wantAlpha := map[string]any{
		"name": "alpha", "title": "Alpha (catalog A)",
		"summary": "Synthetic project alpha as catalog A describes it.",
		"links":   []any{"https://catalog-a.example.test/projects/alpha"},
	}
	rec("get_project alpha structuredContent", reflect.DeepEqual(jsonValue(t, res.StructuredContent), wantAlpha))

	_, _, body, _ = sitePost(t, ts, rpc(4, "tools/call", `{"name":"catalog_get_project","arguments":{"name":"beta"}}`))
	rec("get_project beta keeps a missing summary missing", !strings.Contains(string(body), `"summary"`))

	_, _, body, _ = sitePost(t, ts, rpc(5, "tools/call", `{"name":"catalog_get_project","arguments":{"name":5}}`))
	rec("wrong-typed input answers invalid_input", strings.Contains(string(body), "invalid_input"))
}

// TestSiteHandlerT8 runs the S1a-T8 sentinels against the option A handler
// and records where they surface.
func TestSiteHandlerT8(t *testing.T) {
	var serverLog, stdLog syncBuffer
	oldOut, oldDefault := log.Writer(), slog.Default()
	log.SetOutput(&stdLog)
	slog.SetDefault(slog.New(slog.NewTextHandler(&stdLog, nil)))
	t.Cleanup(func() { log.SetOutput(oldOut); slog.SetDefault(oldDefault) })

	ts := siteServer(t, sitehandler.Hooks{BeforeResolve: func() { panic(sentinelPanic) }}, &serverLog)
	status, _, body, err := sitePost(t, ts, rpc(1, "tools/call", `{"name":"catalog_get_project","arguments":{"name":"alpha"}}`))
	t.Logf("RECORD sitehandler T8 panic: transport_error=%v status=%d response_has_sentinel=%v server_log_has_sentinel=%v typed_internal_body=%v",
		err != nil, status, strings.Contains(string(body), sentinelPanic),
		strings.Contains(serverLog.String()+stdLog.String(), sentinelPanic), strings.Contains(string(body), "correlationId"))

	ts2 := siteServer(t, sitehandler.Hooks{}, &serverLog)
	_, _, body, _ = sitePost(t, ts2, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+sentinelBad+`", `)
	t.Logf("RECORD sitehandler T8 malformed body: response_has_sentinel=%v logs_have_sentinel=%v",
		strings.Contains(string(body), sentinelBad), strings.Contains(serverLog.String()+stdLog.String(), sentinelBad))
}
