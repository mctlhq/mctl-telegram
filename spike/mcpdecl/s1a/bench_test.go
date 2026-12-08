package s1a

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/sitehandler"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/telemetry"
)

const benchBody = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"catalog_get_project","arguments":{"name":"alpha"}}}`

func benchHandler(b *testing.B, h http.Handler, path string) {
	b.Helper()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(benchBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Alpha (catalog A)") {
			b.Fatalf("bad answer %d", rec.Code)
		}
	}
}

// BenchmarkCall measures one catalog_get_project call end to end through the
// handler (no network): the option A site handler and the contract runner on
// both SDKs. Numbers go to RESULTS.md.
func BenchmarkCall(b *testing.B) {
	b.Run("sitehandler", func(b *testing.B) { benchHandler(b, sitehandler.New(sitehandler.Hooks{}), "/") })
	for _, sdk := range sdks {
		b.Run("runner-"+sdk, func(b *testing.B) {
			tel, err := telemetry.New(telemetry.Config{})
			if err != nil {
				b.Fatal(err)
			}
			h, err := runner.New(normativeRoutes(), runner.Options{SDK: sdk, Telemetry: tel})
			if err != nil {
				b.Fatal(err)
			}
			benchHandler(b, h, pathA)
		})
	}
}
