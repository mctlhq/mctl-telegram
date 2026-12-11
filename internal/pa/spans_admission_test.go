package pa_test

import (
	"net/http"
	"testing"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/pa"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

// TestSpans_AdmissionRefusalStatus: a call the store refuses at admission is a
// failed tool span; one refused because its run was fenced is not.
func TestSpans_AdmissionRefusalStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		refuse string
		args   func(job int64) []any
		result string
		status codes.Code
	}{
		"denied": {`UPDATE pa_jobs SET tool_calls = $2 WHERE id = $1`,
			func(job int64) []any { return []any{job, jobs.DefaultLimits().MaxToolCalls} }, pa.ResultDenied, codes.Error},
		"fenced": {`UPDATE pa_jobs SET attempts = attempts + 1 WHERE id = $1`,
			func(job int64) []any { return []any{job} }, pa.ResultFenced, codes.Unset},
	} {
		t.Run(name, func(t *testing.T) {
			forEachDialect(t, func(t *testing.T, s *db.Store) {
				exp := tracetest.NewInMemoryExporter()
				tp := telemetry.NewProvider(exp)
				t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })
				e := newDispatchEnv(t, s, pa.WithTracer(tp.Tracer("test"), 1))
				token, job := e.run(alice)
				if _, err := s.DB.Exec(tc.refuse, tc.args(job)...); err != nil {
					t.Fatal(err)
				}
				if a := e.call(token, req("tg", "list_dialogs", "")); a.code == http.StatusOK {
					t.Fatalf("call admitted: %+v", a)
				}
				got := byName(exp.GetSpans())[pa.SpanTool]
				if len(got) != 1 {
					t.Fatalf("spans = %v, want one %s", spanNames(exp.GetSpans()), pa.SpanTool)
				}
				if r := attrOf(got[0], pa.AttrResult); r != tc.result || got[0].Status.Code != tc.status {
					t.Fatalf("result %q status %v, want %q %v", r, got[0].Status.Code, tc.result, tc.status)
				}
				e.noDispatch()
			})
		})
	}
}
