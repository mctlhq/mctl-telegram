package pa

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

type settleSample struct {
	basis, coverage, model string
	usd                    float64
	in, out                *int64
}

type usageSink struct {
	mu  sync.Mutex
	got []settleSample
}

func (s *usageSink) ObservePASettled(basis string, usd float64, coverage, model string, in, out *int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, settleSample{basis, coverage, model, usd, in, out})
}

func withUsageSink(s *usageSink) rlOption {
	return func(c *RunLoopConfig, _ *runLoopHarness) { c.UsageMetrics = s }
}

const goodUsage = `{"model":"test-org/Model-A","returned_model_class":"same","attempts":1,"reported_calls":1,` +
	`"input_tokens":1000,"output_tokens":500,"coverage":"complete","cost_basis":"estimated","price_source":"env"}`

func (h *runLoopHarness) replyWith(t *testing.T, token string, text string, cost *float64, usage string) int {
	t.Helper()
	body := map[string]any{"text": text}
	if cost != nil {
		body["cost_usd"] = *cost
	}
	if usage != "" {
		body["usage"] = json.RawMessage(usage)
	}
	return h.post(RouteReply, token, body).Code
}

func TestSettleBasisMirrorsSettle(t *testing.T) {
	const minTurn = 0.005
	for _, tc := range []struct {
		name               string
		reported, reserved float64
		turns              int
		basis              string
	}{
		{"reported", 0.07, 0.25, 1, jobs.SettleBasisReported},
		{"exactly the factor", 1.0, 0.25, 1, jobs.SettleBasisReported},
		{"capped", 5, 0.25, 1, jobs.SettleBasisCapped},
		{"reservation", -1, 0.25, 3, jobs.SettleBasisReservation},
		{"floor on a zero report", 0, 0.25, 3, jobs.SettleBasisFloor},
		{"floor with no turn", 0, 0.25, 0, jobs.SettleBasisFloor},
		{"above the floor", 0.02, 0.25, 3, jobs.SettleBasisReported},
		{"floor over a tiny reservation", -1, 0.001, 2, jobs.SettleBasisFloor},
	} {
		if got := jobs.SettleBasis(tc.reported, tc.reserved, tc.turns, minTurn); got != tc.basis {
			t.Errorf("%s: SettleBasis = %s, want %s", tc.name, got, tc.basis)
		}
		// The basis names the branch that produced the settled amount.
		settled := jobs.Settle(tc.reported, tc.reserved, tc.turns, minTurn)
		var want float64
		switch tc.basis {
		case jobs.SettleBasisReported:
			want = tc.reported
		case jobs.SettleBasisCapped:
			want = jobs.SettleFactor * tc.reserved
		case jobs.SettleBasisReservation:
			want = tc.reserved
		case jobs.SettleBasisFloor:
			want = float64(max(tc.turns, 1)) * minTurn
		}
		if d := settled - want; d < -1e-12 || d > 1e-12 {
			t.Errorf("%s: Settle = %v, basis %s implies %v", tc.name, settled, tc.basis, want)
		}
	}
}

func TestValidUsage(t *testing.T) {
	var base usageWire
	if err := json.Unmarshal([]byte(goodUsage), &base); err != nil || !validUsage(base) {
		t.Fatalf("good report refused: %v", err)
	}
	neg := int64(-1)
	huge := maxUsageTokens + 1
	for name, mut := range map[string]func(u *usageWire){
		"coverage vocabulary":     func(u *usageWire) { u.Coverage = "full" },
		"class vocabulary":        func(u *usageWire) { u.ReturnedModelClass = "other" },
		"actual is reserved":      func(u *usageWire) { u.CostBasis = "actual" },
		"cost basis vocabulary":   func(u *usageWire) { u.CostBasis = "free" },
		"negative tokens":         func(u *usageWire) { u.InputTokens = &neg },
		"absurd tokens":           func(u *usageWire) { u.OutputTokens = &huge },
		"oversized model":         func(u *usageWire) { u.Model = strings.Repeat("a", maxUsageModelBytes+1) },
		"control char in model":   func(u *usageWire) { u.Model = "a\nb" },
		"bad price source":        func(u *usageWire) { u.PriceSource = "has space" },
		"empty price source":      func(u *usageWire) { u.PriceSource = "" },
		"reported above attempts": func(u *usageWire) { u.ReportedCalls = 2 },
		"negative attempts":       func(u *usageWire) { u.Attempts = -1 },
	} {
		u := base
		mut(&u)
		if validUsage(u) {
			t.Errorf("%s: accepted", name)
		}
	}
	u := base
	u.InputTokens, u.OutputTokens, u.Model = nil, nil, ""
	if !validUsage(u) {
		t.Error("null tokens and an empty model are valid")
	}
}

// T8 and T9: a valid report is stored with the settling update and counted
// once; a duplicate reply changes and counts nothing.
func TestRunLoop_UsageStoredAndCountedOnce(t *testing.T) {
	sink := &usageSink{}
	h := newRunLoopHarness(t, withUsageSink(sink))
	h.consent(aliceID)
	h.text(aliceID, "hello")
	c := h.mustClaim()
	cost := 0.0123
	if code := h.replyWith(t, c.Token, "ok", &cost, goodUsage); code != http.StatusOK {
		t.Fatalf("reply: %d", code)
	}
	rows, err := h.convoHarness.store.PAUsageTelemetryFor(t.Context(), aliceID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("telemetry rows = %v, %v", rows, err)
	}
	r := rows[0]
	if r.Model != "test-org/Model-A" || r.Coverage != "complete" || r.Basis != "estimated" || r.Source != "env" ||
		!r.InputTokens.Valid || r.InputTokens.Int64 != 1000 || !r.OutputTokens.Valid || r.OutputTokens.Int64 != 500 {
		t.Fatalf("telemetry = %+v", r)
	}
	var settled, reported float64
	if err := h.convoHarness.store.DB.QueryRow(`SELECT cost_usd, reported_cost_usd FROM pa_usage WHERE job_id = $1`, c.JobID).Scan(&settled, &reported); err != nil {
		t.Fatal(err)
	}
	if reported != cost || settled != jobs.Settle(cost, 0.25, 1, 0.005) {
		t.Fatalf("settled %v reported %v", settled, reported)
	}
	// A duplicate reply is stale: telemetry and counters do not move.
	other := `{"model":"other","returned_model_class":"absent","attempts":1,"reported_calls":0,"coverage":"missing","cost_basis":"unknown","price_source":"env"}`
	if code := h.replyWith(t, c.Token, "again", &cost, other); code == http.StatusOK {
		t.Fatalf("duplicate reply accepted")
	}
	rows, _ = h.convoHarness.store.PAUsageTelemetryFor(t.Context(), aliceID)
	if rows[0] != r {
		t.Fatalf("telemetry changed by a duplicate: %+v", rows[0])
	}
	if len(sink.got) != 1 {
		t.Fatalf("counted %d times", len(sink.got))
	}
	s := sink.got[0]
	if s.basis != jobs.SettleBasisReported || s.coverage != "complete" || s.model != "test-org/Model-A" || s.in == nil || *s.in != 1000 {
		t.Fatalf("sample = %+v", s)
	}
}

// T2 and T10: no report, and a malformed or invalid one, settle exactly as
// before with the columns empty.
func TestRunLoop_UsageAbsentOrInvalidSettlesAsBefore(t *testing.T) {
	for name, usage := range map[string]string{
		"absent":        "",
		"null":          `null`,
		"wrong type":    `"text"`,
		"bad vocab":     `{"model":"m","returned_model_class":"same","attempts":1,"reported_calls":1,"coverage":"everything","cost_basis":"estimated","price_source":"env"}`,
		"negative":      `{"model":"m","returned_model_class":"same","attempts":1,"reported_calls":1,"input_tokens":-5,"coverage":"complete","cost_basis":"estimated","price_source":"env"}`,
		"string tokens": `{"input_tokens":"many"}`,
	} {
		t.Run(name, func(t *testing.T) {
			sink := &usageSink{}
			h := newRunLoopHarness(t, withUsageSink(sink))
			h.consent(aliceID)
			h.text(aliceID, "hello")
			c := h.mustClaim()
			if code := h.replyWith(t, c.Token, "ok", nil, usage); code != http.StatusOK {
				t.Fatalf("reply: %d", code)
			}
			rows, err := h.convoHarness.store.PAUsageTelemetryFor(t.Context(), aliceID)
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows = %v, %v", rows, err)
			}
			if r := rows[0]; r.Model != "" || r.InputTokens.Valid || r.OutputTokens.Valid || r.Coverage != "" || r.Basis != "" || r.Source != "" {
				t.Fatalf("telemetry stored for %s: %+v", name, r)
			}
			var settled float64
			if err := h.convoHarness.store.DB.QueryRow(`SELECT cost_usd FROM pa_usage WHERE job_id = $1`, c.JobID).Scan(&settled); err != nil {
				t.Fatal(err)
			}
			if settled != 0.25 {
				t.Fatalf("settled %v, want the full reservation", settled)
			}
			if len(sink.got) != 1 || sink.got[0].basis != jobs.SettleBasisReservation || sink.got[0].coverage != jobs.UsageCoverageNone {
				t.Fatalf("sink = %+v", sink.got)
			}
		})
	}
}

// T8: capped and floor bases are labelled.
func TestRunLoop_SettleBasisCappedAndFloor(t *testing.T) {
	for name, tc := range map[string]struct {
		cost  float64
		turns int
		basis string
	}{
		"capped": {1e9, 0, jobs.SettleBasisCapped},
		"floor":  {0, 3, jobs.SettleBasisFloor},
	} {
		t.Run(name, func(t *testing.T) {
			sink := &usageSink{}
			h := newRunLoopHarness(t, withUsageSink(sink))
			h.consent(aliceID)
			h.text(aliceID, "hello")
			c := h.mustClaim()
			for i := 0; i < tc.turns; i++ {
				if w := h.post(RouteTurn, c.Token, turnRequest{ContextTokens: 10}); w.Code != http.StatusOK {
					t.Fatalf("turn: %d", w.Code)
				}
			}
			if code := h.replyWith(t, c.Token, "ok", &tc.cost, ""); code != http.StatusOK {
				t.Fatalf("reply: %d", code)
			}
			if len(sink.got) != 1 || sink.got[0].basis != tc.basis {
				t.Fatalf("sink = %+v, want basis %s", sink.got, tc.basis)
			}
		})
	}
}
