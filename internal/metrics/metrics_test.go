package metrics

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
)

// expectedMetricNames lists every metric family that New() must register.
var expectedMetricNames = []string{
	"mctl_http_requests_total",
	"mctl_events_published_total",
	"mctl_events_publish_failures_total",
	"mctl_events_outbox_backlog",
	"mctl_worker_token_revocation_refresh_failures_total",
	"mctl_auth_failures_total",
	"mctl_rate_limit_events_total",
	"mctl_tool_invocations_total",
	"mctl_tool_invocation_duration_seconds",
	"mctl_tool_call_errors_total",
	"mctl_telegram_client_pool_size",
	"mctl_telegram_pool_capacity",
	"mctl_telegram_client_errors_total",
	"mctl_telegram_flood_wait_events_total",
	"mctl_telegram_flood_wait_seconds",
	"mctl_telegram_sponsored_messages_total",
	"mctl_oauth_pending_auth_size",
	"mctl_oauth_client_registrations_total",
	"mctl_login_phone_step_total",
	"mctl_login_phone_to_code_duration_seconds",
	"mctl_login_flow_total",
	"mctl_login_flow_seconds",
	"mctl_login_flow_started_total",
	"mctl_login_callback_rejected_total",
	"mctl_root_mcp_requests_total",
	"mctl_sessions_connected_total",
	"mctl_sessions_revoked_total",
	"mctl_sessions_active",
	"mctl_sessions_borrow_total",
	"mctl_telegram_replica_id",
	"mctl_bridge_active_daemons",
	"mctl_bridge_calls_total",
	"mctl_agent_policy_denials_total",
	"mctl_agent_job_cost_usd_total",
	"mctl_agent_claude_result_errors_total",
	"mctl_agent_credential_domain",
	"mctl_work_context_requests_total",
	"mctl_work_context_bindings_total",
	"mctl_media_inflight",
	"mctl_media_gate_rejections_total",
}

// TestNew_RegistersAllMetrics verifies that Gather() returns a MetricFamily
// for each of the metric names defined in the design.
func TestNew_RegistersAllMetrics(t *testing.T) {
	reg := New()
	// Force each metric to be "used" so the registry includes them in Gather.
	// Prometheus lazy-registers some vec children until first use; we need the
	// family header to appear even with no observations.
	reg.HTTPRequestsTotal.WithLabelValues("GET", "/healthz", "200").Add(0)
	reg.AuthFailuresTotal.WithLabelValues("other", "local-dev").Add(0)
	reg.RateLimitEventsTotal.WithLabelValues("anon").Add(0)
	reg.ToolInvocationsTotal.WithLabelValues("list_dialogs", "ok", "user").Add(0)
	reg.ToolInvocationDuration.WithLabelValues("list_dialogs").Observe(0)
	reg.ToolCallErrorsTotal.WithLabelValues("search_messages", "scope_denied").Add(0)
	reg.TelegramClientPoolSize.Set(0)
	reg.TelegramPoolCapacity.Set(0)
	reg.TelegramClientErrorsTotal.Add(0)
	reg.TelegramFloodWaitEventsTotal.WithLabelValues("list_dialogs", "true").Add(0)
	reg.TelegramFloodWaitSeconds.WithLabelValues("messages.getHistory").Observe(0)
	reg.TelegramSponsoredTotal.WithLabelValues("get_messages", "returned").Add(0)
	reg.OAuthPendingAuthSize.Set(0)
	reg.OAuthClientRegistrationsTotal.WithLabelValues("accepted", "ok").Add(0)
	reg.LoginPhoneStepTotal.WithLabelValues("ok").Add(0)
	reg.LoginPhoneToCodeDuration.Observe(0)
	reg.LoginFlowTotal.WithLabelValues("qr", "ok").Add(0)
	reg.LoginFlowDuration.WithLabelValues("qr").Observe(0)
	reg.SessionsConnectedTotal.Add(0)
	reg.SessionsRevokedTotal.WithLabelValues("disconnect").Add(0)
	reg.SessionsActiveGauge.Set(0)
	reg.SessionsBorrowTotal.WithLabelValues("ok", "user").Add(0)
	reg.TelegramReplicaID.WithLabelValues("pod-0").Set(1)
	reg.BridgeActiveDaemons.Set(0)
	reg.BridgeCallsTotal.WithLabelValues("list_dialogs", "ok").Add(0)
	// The four agent families New() pre-creates — AgentJobCostUSDTotal,
	// AgentClaudeResultErrorsTotal, AgentJobsTotal and AgentPolicyDenialsTotal
	// — are deliberately absent from this list. Touching a family the
	// constructor already materializes would keep this test passing if that
	// pre-init were deleted, which is the opposite of the point. The list
	// therefore means exactly one thing: families this test has to force into
	// existence. TestNew_AgentCounterZeroBaseline and
	// TestNew_PolicyDenialsZeroBaseline pin the pre-init directly.
	reg.AgentCredentialDomain.WithLabelValues("test-domain").Set(1)

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	gathered := map[string]*dto.MetricFamily{}
	for _, mf := range mfs {
		gathered[mf.GetName()] = mf
	}
	for _, name := range expectedMetricNames {
		if _, ok := gathered[name]; !ok {
			t.Errorf("metric family %q not found in gathered output", name)
		}
	}
}

// TestSessionsBorrowTotal_AllLabelValues verifies that SessionsBorrowTotal
// accepts every result label value without panicking and that each
// produces an independent series in the gathered output.
func TestSessionsBorrowTotal_AllLabelValues(t *testing.T) {
	reg := New()
	results := []string{"ok", "expired_idle", "expired_absolute", "no_session", "flood_wait", "call_error", "error"}
	for _, r := range results {
		reg.SessionsBorrowTotal.WithLabelValues(r, "user").Inc()
	}

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var found *dto.MetricFamily
	for _, mf := range mfs {
		if mf.GetName() == "mctl_sessions_borrow_total" {
			found = mf
			break
		}
	}
	if found == nil {
		t.Fatal("mctl_sessions_borrow_total not found in gathered output")
	}
	if got := len(found.GetMetric()); got != len(results) {
		t.Errorf("expected %d metric series, got %d", len(results), got)
	}
}

// TestObserveLoginFlow verifies that every outcome is counted per method and
// that only successful flows land in the duration histogram.
func TestObserveLoginFlow(t *testing.T) {
	reg := New()
	reg.ObserveLoginFlow("qr", "ok", 40)
	reg.ObserveLoginFlow("qr", "expired", 300)
	reg.ObserveLoginFlow("code", "ok", 60)

	if got := testutil.ToFloat64(reg.LoginFlowTotal.WithLabelValues("qr", "ok")); got != 1 {
		t.Errorf("qr ok = %v, want 1", got)
	}
	if got := testutil.ToFloat64(reg.LoginFlowTotal.WithLabelValues("qr", "expired")); got != 1 {
		t.Errorf("qr expired = %v, want 1", got)
	}
	if got := testutil.ToFloat64(reg.LoginFlowTotal.WithLabelValues("code", "ok")); got != 1 {
		t.Errorf("code ok = %v, want 1", got)
	}
	if got := testutil.CollectAndCount(reg.LoginFlowDuration); got != 2 {
		t.Errorf("duration series = %d, want 2 (one per method, ok only)", got)
	}
	var h dto.Metric
	if err := reg.LoginFlowDuration.WithLabelValues("qr").(prometheus.Histogram).Write(&h); err != nil {
		t.Fatal(err)
	}
	if n := h.GetHistogram().GetSampleCount(); n != 1 {
		t.Errorf("qr duration samples = %d, want 1 (the expired flow must not count)", n)
	}
}

// TestObserveLoginPhoneStep verifies that the counter increments for every
// result and that the latency histogram is observed only for "ok".
func TestObserveLoginPhoneStep(t *testing.T) {
	reg := New()
	reg.ObserveLoginPhoneStep("ok", 3.2)
	reg.ObserveLoginPhoneStep("timeout", 90)
	reg.ObserveLoginPhoneStep("error", 1)

	if got := testutil.ToFloat64(reg.LoginPhoneStepTotal.WithLabelValues("ok")); got != 1 {
		t.Errorf("ok counter = %v, want 1", got)
	}
	if got := testutil.ToFloat64(reg.LoginPhoneStepTotal.WithLabelValues("timeout")); got != 1 {
		t.Errorf("timeout counter = %v, want 1", got)
	}
	if got := testutil.ToFloat64(reg.LoginPhoneStepTotal.WithLabelValues("error")); got != 1 {
		t.Errorf("error counter = %v, want 1", got)
	}

	// Only the single "ok" observation should land in the histogram.
	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var found bool
	for _, mf := range mfs {
		if mf.GetName() == "mctl_login_phone_to_code_duration_seconds" {
			found = true
			if got := mf.GetMetric()[0].GetHistogram().GetSampleCount(); got != 1 {
				t.Errorf("histogram sample count = %d, want 1 (ok only)", got)
			}
		}
	}
	if !found {
		t.Error("mctl_login_phone_to_code_duration_seconds not found in gathered output")
	}
}

// TestReplicaIDGauge verifies the mctl_telegram_replica_id info gauge:
// setting the gauge for two distinct replica_id labels produces two distinct
// time-series each with value 1.
func TestReplicaIDGauge(t *testing.T) {
	reg := New()

	reg.TelegramReplicaID.WithLabelValues("pod-0").Set(1)
	reg.TelegramReplicaID.WithLabelValues("pod-1").Set(1)

	const expected = `
# HELP mctl_telegram_replica_id Info gauge (always 1) identifying this replica. Label replica_id is sourced from REPLICA_ID / POD_NAME env vars.
# TYPE mctl_telegram_replica_id gauge
mctl_telegram_replica_id{replica_id="pod-0"} 1
mctl_telegram_replica_id{replica_id="pod-1"} 1
`
	if err := testutil.CollectAndCompare(reg.TelegramReplicaID, strings.NewReader(expected)); err != nil {
		t.Errorf("CollectAndCompare: %v", err)
	}
}

// TestNew_RegistersIssue580Metrics locks in the type and label-name set of
// each of the four families this proposal adds. Deleting one of these names
// from New()'s MustRegister block, or renaming a label, must fail this test.
func TestNew_RegistersIssue580Metrics(t *testing.T) {
	reg := New()
	reg.AgentPolicyDenialsTotal.WithLabelValues("mode_off", "propose_reply").Inc()
	reg.AgentJobCostUSDTotal.WithLabelValues("success").Add(0.01)
	reg.AgentClaudeResultErrorsTotal.WithLabelValues("usage_limit").Inc()
	reg.AgentCredentialDomain.WithLabelValues("acct-a").Set(1)

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	gathered := map[string]*dto.MetricFamily{}
	for _, mf := range mfs {
		gathered[mf.GetName()] = mf
	}

	cases := []struct {
		name       string
		wantType   dto.MetricType
		wantLabels []string
	}{
		{"mctl_agent_policy_denials_total", dto.MetricType_COUNTER, []string{"reason", "surface"}},
		{"mctl_agent_job_cost_usd_total", dto.MetricType_COUNTER, []string{"result"}},
		{"mctl_agent_claude_result_errors_total", dto.MetricType_COUNTER, []string{"class"}},
		{"mctl_agent_credential_domain", dto.MetricType_GAUGE, []string{"domain_id"}},
	}
	for _, c := range cases {
		mf, ok := gathered[c.name]
		if !ok {
			t.Fatalf("metric family %q not found in gathered output", c.name)
		}
		if mf.GetType() != c.wantType {
			t.Errorf("%s: type = %v, want %v", c.name, mf.GetType(), c.wantType)
		}
		if len(mf.GetMetric()) == 0 {
			t.Fatalf("%s: no series gathered", c.name)
		}
		gotLabels := map[string]bool{}
		for _, lp := range mf.GetMetric()[0].GetLabel() {
			gotLabels[lp.GetName()] = true
		}
		if len(gotLabels) != len(c.wantLabels) {
			t.Errorf("%s: label set = %v, want %v", c.name, gotLabels, c.wantLabels)
		}
		for _, want := range c.wantLabels {
			if !gotLabels[want] {
				t.Errorf("%s: missing label %q, got %v", c.name, want, gotLabels)
			}
		}
	}
}

// TestNew_RegistersToolCallErrorsTotal pins the type and label-name set of
// mctl_tool_call_errors_total (mctl-telegram#696): a COUNTER labeled by
// exactly {tool, reason}. Renaming a label or the family itself must fail
// this test.
func TestNew_RegistersToolCallErrorsTotal(t *testing.T) {
	reg := New()
	reg.ToolCallErrorsTotal.WithLabelValues("search_messages", "scope_denied").Inc()

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var mf *dto.MetricFamily
	for _, m := range mfs {
		if m.GetName() == "mctl_tool_call_errors_total" {
			mf = m
			break
		}
	}
	if mf == nil {
		t.Fatal("metric family mctl_tool_call_errors_total not found in gathered output")
	}
	if mf.GetType() != dto.MetricType_COUNTER {
		t.Errorf("type = %v, want COUNTER", mf.GetType())
	}
	if len(mf.GetMetric()) == 0 {
		t.Fatal("no series gathered")
	}
	wantLabels := map[string]bool{"tool": true, "reason": true}
	gotLabels := map[string]bool{}
	for _, lp := range mf.GetMetric()[0].GetLabel() {
		gotLabels[lp.GetName()] = true
	}
	if len(gotLabels) != len(wantLabels) {
		t.Errorf("label set = %v, want %v", gotLabels, wantLabels)
	}
	for want := range wantLabels {
		if !gotLabels[want] {
			t.Errorf("missing label %q, got %v", want, gotLabels)
		}
	}
}

// TestNew_AgentCounterZeroBaseline pins the issue #591 fix: the two agent
// counters whose alerts key off increase() must have every child present at
// zero on a registry that has done no work at all. A child created lazily on
// first increment produces a first observed sample that is already non-zero,
// which increase() treats as the baseline and reports as 0 — so the alert
// misses the first, and possibly only, occurrence it exists for.
//
// Asserts on the parsed MetricFamily rather than an exposition dump so a
// renamed label value fails here rather than silently passing a substring
// match.
func TestNew_AgentCounterZeroBaseline(t *testing.T) {
	reg := New()

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	gathered := map[string]*dto.MetricFamily{}
	for _, mf := range mfs {
		gathered[mf.GetName()] = mf
	}

	cases := []struct {
		family string
		label  string
		want   []string
	}{
		{
			family: "mctl_agent_claude_result_errors_total",
			label:  "class",
			want:   []string{ClaudeResultClassUsageLimit, ClaudeResultClassOther},
		},
		{
			family: "mctl_agent_job_cost_usd_total",
			label:  "result",
			want:   []string{JobCostResultSuccess, JobCostResultError},
		},
		{
			// The denominator of MctlAgentJobCostHigh. Lazy here means the
			// first completed job after a restart reads as zero completions,
			// the ratio becomes +Inf, and the rule fires on ordinary spend.
			family: "mctl_agent_jobs_total",
			label:  "status",
			want:   jobStatuses,
		},
	}

	for _, tc := range cases {
		mf, ok := gathered[tc.family]
		if !ok {
			t.Errorf("%s: family absent from a freshly constructed registry — its children are still created lazily", tc.family)
			continue
		}
		if got := len(mf.GetMetric()); got != len(tc.want) {
			t.Errorf("%s: %d children, want %d", tc.family, got, len(tc.want))
		}
		seen := map[string]float64{}
		for _, m := range mf.GetMetric() {
			for _, lp := range m.GetLabel() {
				if lp.GetName() == tc.label {
					seen[lp.GetValue()] = m.GetCounter().GetValue()
				}
			}
		}
		for _, want := range tc.want {
			v, ok := seen[want]
			if !ok {
				t.Errorf("%s{%s=%q}: missing, have %v", tc.family, tc.label, want, seen)
				continue
			}
			if v != 0 {
				t.Errorf("%s{%s=%q} = %v, want 0", tc.family, tc.label, want, v)
			}
		}
	}
}

// TestNew_PolicyDenialsZeroBaseline pins the full 168-series baseline for
// AgentPolicyDenialsTotal. This counter was originally left lazy because
// MctlAgentPolicyDenialRateHigh carries a "> 4" floor that a single first
// denial could not clear. That is true and beside the point: if the first FIVE
// denials for one reason land between two scrapes, the series is first observed
// at 5, every later sample reads 5, and increase() over the window is 0 — so
// the rule misses its own documented "at least 5 denials" case, in exactly the
// burst scenario it exists for.
func TestNew_PolicyDenialsZeroBaseline(t *testing.T) {
	reg := New()

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var mf *dto.MetricFamily
	for _, f := range mfs {
		if f.GetName() == "mctl_agent_policy_denials_total" {
			mf = f
			break
		}
	}
	if mf == nil {
		t.Fatal("mctl_agent_policy_denials_total absent from a freshly constructed registry")
	}

	want := len(policyDenyReasons) * len(policySurfaces)
	if want != 196 {
		t.Fatalf("label space is %d x %d = %d, want the documented 196 — update the bound in the struct comment and the rule comments if this is deliberate",
			len(policyDenyReasons), len(policySurfaces), want)
	}
	if got := len(mf.GetMetric()); got != want {
		t.Fatalf("%d children, want %d", got, want)
	}
	for _, m := range mf.GetMetric() {
		if v := m.GetCounter().GetValue(); v != 0 {
			t.Fatalf("child %v = %v, want 0", m.GetLabel(), v)
		}
	}
}

// TestPolicySurfacesCoverEveryConstant closes the one gap the other drift
// guards leave. policyDenyReasons is pinned by TestDenyCodesMatchMetricsList
// and jobStatuses by TestJobStatusesMatchMetricsSlice, both against a source of
// truth in another package. policySurfaces has no such counterpart: the
// constants live in this file, so there is nothing external to compare against.
//
// TestNew_PolicyDenialsZeroBaseline's `want != 108` check is not a substitute.
// It derives `want` from the slice, so it fires when a surface is added TO the
// slice — forcing the documented bound to be updated, which is useful — and is
// silent in the case that actually matters: a new PolicySurface* constant
// declared, used at a call site, and never added here. Its 18 children would go
// back to being created lazily on first use, which is the regression #591
// exists to fix, and every other test would still pass at 108.
//
// Scanning the source is already an idiom here — docs/runbook_test.go regexes
// this same file for mctl_[a-z_]+ metric names.
func TestPolicySurfacesCoverEveryConstant(t *testing.T) {
	// Every .go file in the package, not just metrics.go: PolicySurface* is
	// only conventionally declared there, and a guard that assumes the
	// convention fails the moment someone follows a different one.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	var src []byte
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		src = append(src, b...)
	}

	// `[^"]+` rather than `[a-z_]+`, and an optional type between the name and
	// the `=`. A narrow pattern goes vacuous in exactly the direction this test
	// exists to catch: `PolicySurfaceFooV2 = "foo_v2"` (digit) or
	// `PolicySurfaceFoo string = "foo"` would simply not match, never reach
	// `declared`, and pass both loops while its 18 denial children went back to
	// lazy creation. A value that is not a valid label is a different problem,
	// and better seen as a failure here than as silence.
	matches := regexp.MustCompile(`PolicySurface\w+\s+(?:\w+\s+)?=\s+"([^"]+)"`).FindAllStringSubmatch(string(src), -1)

	// The count itself is the tripwire. `> 0` only fires when EVERY constant
	// stops matching — a whole-block rewrite — while the realistic failure is
	// one new constant in a slightly different style beside five that still
	// match.
	if len(matches) != len(policySurfaces) {
		t.Fatalf("matched %d PolicySurface* declarations but policySurfaces has %d entries — either a constant is written in a style this regex does not match, or the slice and the declarations have drifted", len(matches), len(policySurfaces))
	}

	declared := map[string]bool{}
	for _, m := range matches {
		declared[m[1]] = true
	}
	inSlice := map[string]bool{}
	for _, s := range policySurfaces {
		inSlice[s] = true
	}

	for value := range declared {
		if !inSlice[value] {
			t.Errorf("PolicySurface constant %q is declared but missing from policySurfaces — its %d denial children would be created lazily", value, len(policyDenyReasons))
		}
	}
	for value := range inSlice {
		if !declared[value] {
			t.Errorf("policySurfaces contains %q, which is not a declared PolicySurface* constant", value)
		}
	}
}

// TestNew_RegistersBotUpdatesMetric locks in the name and label set of the
// receiver's counter (issue-619). It is the mechanism behind "unknown chat and
// unknown callback are counted, not logged with contents", so renaming a label
// silently turns that guarantee into nothing.
func TestNew_RegistersBotUpdatesMetric(t *testing.T) {
	reg := New()
	reg.BotUpdatesTotal.WithLabelValues("message", "unknown_chat").Inc()
	reg.BotUpdatesTotal.WithLabelValues("callback_query", "no_handler").Inc()

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	var mf *dto.MetricFamily
	for _, f := range mfs {
		if f.GetName() == "mctl_bot_updates_total" {
			mf = f
		}
	}
	if mf == nil {
		t.Fatal("mctl_bot_updates_total is not registered")
	}
	if mf.GetType() != dto.MetricType_COUNTER {
		t.Errorf("type = %v, want COUNTER", mf.GetType())
	}
	for _, m := range mf.GetMetric() {
		var names []string
		for _, l := range m.GetLabel() {
			names = append(names, l.GetName())
		}
		if len(names) != 2 || names[0] != "kind" || names[1] != "outcome" {
			t.Errorf("labels = %v, want [kind outcome]", names)
		}
	}
}

// TestNew_WorkContextCountersZeroBaseline pins the issue-443 pre-init: both
// work-context families exist at zero for their whole closed label space on
// a freshly constructed registry, so deleting the priming loops in New()
// fails here instead of leaving the series absent until first use.
func TestNew_WorkContextCountersZeroBaseline(t *testing.T) {
	reg := New()
	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	want := map[string]int{
		"mctl_work_context_requests_total": len(workContextRoutes) * len(workContextOutcomes),
		"mctl_work_context_bindings_total": len(workContextBindingResults),
	}
	for name, n := range want {
		var mf *dto.MetricFamily
		for _, f := range mfs {
			if f.GetName() == name {
				mf = f
				break
			}
		}
		if mf == nil {
			t.Fatalf("%s absent from a freshly constructed registry", name)
		}
		if got := len(mf.GetMetric()); got != n {
			t.Fatalf("%s: %d children, want %d", name, got, n)
		}
		for _, m := range mf.GetMetric() {
			if v := m.GetCounter().GetValue(); v != 0 {
				t.Fatalf("%s child %v = %v, want 0", name, m.GetLabel(), v)
			}
		}
	}
}

// TestNew_MediaGateRejectionsZeroBaseline pins that every gated tool's
// rejection series exists at 0 before any rejection (issue #705), so
// increase() sees the first burst and dashboards read 0 rather than no data.
func TestNew_MediaGateRejectionsZeroBaseline(t *testing.T) {
	reg := New()
	if got := testutil.CollectAndCount(reg.MediaGateRejectionsTotal); got != len(mediaGateTools) {
		t.Fatalf("mctl_media_gate_rejections_total series = %d, want %d", got, len(mediaGateTools))
	}
	for _, tool := range mediaGateTools {
		if got := testutil.ToFloat64(reg.MediaGateRejectionsTotal.WithLabelValues(tool)); got != 0 {
			t.Errorf("rejections{tool=%q} = %v, want 0", tool, got)
		}
	}
}

// TestNew_MediaInflightStartsAtZero pins mctl_media_inflight's starting value
// at 0 on a fresh registry — the gauge the runbook sizes the pod memory limit
// from (issue #705) must never read "no data" before the first media
// operation acquires a slot.
func TestNew_MediaInflightStartsAtZero(t *testing.T) {
	reg := New()
	if got := testutil.ToFloat64(reg.MediaInflight); got != 0 {
		t.Errorf("MediaInflight on a fresh registry = %v, want 0", got)
	}
}

func TestHumanInputMetrics(t *testing.T) {
	r := New()
	r.CountHumanInputEvent(HumanInputEventDelivered, "ok")
	r.ObserveHumanInputDeliverLatency(2 * time.Second)
	r.ObserveHumanInputRespondLatency(time.Minute)
	if got := testutil.ToFloat64(r.HumanInputTelegramEventsTotal.WithLabelValues(HumanInputEventDelivered, "ok")); got != 1 {
		t.Fatalf("delivered ok = %v, want 1", got)
	}
	var nilReg *Registry
	nilReg.CountHumanInputEvent(HumanInputEventDelivered, "ok") // nil-safe
	nilReg.ObserveHumanInputDeliverLatency(time.Second)
	nilReg.ObserveHumanInputRespondLatency(time.Second)
}

// TestCountLoginLogOut verifies the logout counter is labeled by reason and
// outcome.
func TestCountLoginLogOut(t *testing.T) {
	reg := New()
	reg.CountLoginLogOut("superseded", "ok")
	reg.CountLoginLogOut("superseded", "error")
	reg.CountLoginLogOut("unsaved", "ok")
	for _, l := range [][2]string{{"superseded", "ok"}, {"superseded", "error"}, {"unsaved", "ok"}} {
		if got := testutil.ToFloat64(reg.LoginLogOutTotal.WithLabelValues(l[0], l[1])); got != 1 {
			t.Errorf("%s/%s = %v, want 1", l[0], l[1], got)
		}
	}
}

// TestNew_LoginSignalsZeroBaseline pins the series count of the #960
// login-path counters on a fresh registry: every closed label combination
// exists at 0, so increase() sees the first rejection or root request.
func TestNew_LoginSignalsZeroBaseline(t *testing.T) {
	reg := New()
	checks := []struct {
		name string
		c    prometheus.Collector
		want int
	}{
		{"mctl_login_flow_started_total", reg.LoginFlowStartedTotal, len(loginFlowMethods)},
		{"mctl_login_flow_total", reg.LoginFlowTotal, len(loginFlowMethods) * len(loginFlowResults)},
		{"mctl_login_callback_rejected_total", reg.LoginCallbackRejectedTotal, len(loginCallbackRoutes) * len(loginCallbackReasons)},
		{"mctl_root_mcp_requests_total", reg.RootMCPRequestsTotal, len(rootMCPMethods) * len(rootMCPUAFamilies)},
	}
	for _, c := range checks {
		if got := testutil.CollectAndCount(c.c); got != c.want {
			t.Errorf("%s series = %d, want %d", c.name, got, c.want)
		}
	}
	if got := testutil.ToFloat64(reg.LoginCallbackRejectedTotal.WithLabelValues("connect_done", "unknown_state")); got != 0 {
		t.Errorf("rejected{connect_done,unknown_state} = %v, want 0", got)
	}
}

// TestTrafficClass pins the closed traffic set: anything that is not
// explicitly the canary is user traffic, including a missing class and an
// unknown value, so a call the server cannot place stays inside the SLI.
func TestTrafficClass(t *testing.T) {
	ctx := context.Background()
	if got := TrafficFrom(ctx); got != TrafficUser {
		t.Errorf("TrafficFrom(empty ctx) = %q, want user", got)
	}
	if got := TrafficFrom(WithTraffic(ctx, TrafficCanary)); got != TrafficCanary {
		t.Errorf("TrafficFrom(canary) = %q, want canary", got)
	}
	if got := TrafficFrom(WithTraffic(ctx, "probe")); got != TrafficUser {
		t.Errorf("TrafficFrom(unknown) = %q, want user", got)
	}
}

// TestNew_RegistersUsageLedgerMetrics pins the family names, types and label
// sets of the managed-tier usage ledger metrics (#1092).
func TestNew_RegistersUsageLedgerMetrics(t *testing.T) {
	reg := New()
	reg.AgentUsageCostUSDTotal.WithLabelValues("claude", "m").Add(0.01)
	reg.AgentUsageTokensTotal.WithLabelValues("input", "m").Add(1)
	reg.AgentManagedAccounts.Set(1)
	reg.AgentUsageHeldUSD.Set(0.5)
	reg.AgentUsageHeldRows.Set(1)

	mfs, err := reg.Prometheus.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	gathered := map[string]*dto.MetricFamily{}
	for _, mf := range mfs {
		gathered[mf.GetName()] = mf
	}
	cases := []struct {
		name       string
		wantType   dto.MetricType
		wantLabels []string
	}{
		{"mctl_agent_usage_cost_usd_total", dto.MetricType_COUNTER, []string{"runner", "model"}},
		{"mctl_agent_usage_tokens_total", dto.MetricType_COUNTER, []string{"direction", "model"}},
		{"mctl_agent_budget_exhausted_total", dto.MetricType_COUNTER, []string{"scope"}},
		{"mctl_agent_budget_deferred_total", dto.MetricType_COUNTER, []string{"scope"}},
		{"mctl_agent_managed_accounts", dto.MetricType_GAUGE, nil},
		{"mctl_agent_usage_held_usd", dto.MetricType_GAUGE, nil},
		{"mctl_agent_usage_held_rows", dto.MetricType_GAUGE, nil},
	}
	for _, c := range cases {
		mf, ok := gathered[c.name]
		if !ok {
			t.Fatalf("metric family %q not found", c.name)
		}
		if mf.GetType() != c.wantType {
			t.Errorf("%s: type = %v, want %v", c.name, mf.GetType(), c.wantType)
		}
		got := map[string]bool{}
		for _, lp := range mf.GetMetric()[0].GetLabel() {
			got[lp.GetName()] = true
		}
		if len(got) != len(c.wantLabels) {
			t.Errorf("%s: labels = %v, want %v", c.name, got, c.wantLabels)
		}
		for _, l := range c.wantLabels {
			if !got[l] {
				t.Errorf("%s: missing label %q", c.name, l)
			}
		}
	}
	// The exhaustion counters are pre-created at zero for every scope.
	if n := len(gathered["mctl_agent_budget_exhausted_total"].GetMetric()); n != len(BudgetScopes) {
		t.Errorf("exhausted series = %d, want %d", n, len(BudgetScopes))
	}
	if UsageRunner("claude") != "claude" || UsageRunner("x") != "other" {
		t.Error("UsageRunner clamp wrong")
	}
}

// boundedLabelNames are label names whose values are drawn from a closed set
// (enums, route patterns, tool names, model ids). A label not in this set, and
// not in reviewedIdentifierLabels, fails TestMetricLabelNamesAreAllowlisted.
var boundedLabelNames = map[string]bool{
	"source": true, "basis": true, "class": true, "client": true, "completeness": true, "coverage": true, "direction": true, "event": true,
	"identity_kind": true, "kind": true, "method": true, "model": true,
	"op": true, "outcome": true, "phase": true, "returned": true, "usage": true, "problem": true, "provider": true,
	"reason": true, "result": true, "route": true, "runner": true,
	"scope": true, "server": true, "stage": true, "status": true, "status_code": true,
	"surface": true, "tool": true, "traffic": true, "ua_family": true, "waited": true,
}

// reviewedIdentifierLabels are labels that carry an identifier rather than an
// enum. Each is pinned to the single metric it was reviewed on, so reusing the
// same label name on a new metric still fails. user_id is the internal
// users.id surrogate key, never a Telegram id, handle or phone number
// (mctl-telegram#560). Metric labels are an egress path into shared,
// long-retained storage: do not add a Telegram id, handle or phone number.
var reviewedIdentifierLabels = map[string]string{
	"user_id":    "mctl_bridge_connections_total",
	"replica_id": "mctl_telegram_replica_id",
	"domain_id":  "mctl_agent_credential_domain",
}

var variableLabelsRE = regexp.MustCompile(`fqName: "([^"]+)".*variableLabels: \{([^}]*)\}`)

// TestMetricLabelNamesAreAllowlisted fails when any registered collector
// carries a label name that has not been reviewed. Labels are read from the
// collector descriptors, so vectors with no children yet are covered too. A
// descriptor that cannot be parsed is a failure, never "no labels".
func TestMetricLabelNamesAreAllowlisted(t *testing.T) {
	reg := New()
	ch := make(chan *prometheus.Desc, 1024)
	reg.Prometheus.Describe(ch)
	close(ch)

	seen := 0
	for d := range ch {
		seen++
		m := variableLabelsRE.FindStringSubmatch(d.String())
		if m == nil {
			t.Errorf("cannot parse descriptor %q: label set unknown, not assumed empty", d.String())
			continue
		}
		name := m[1]
		if m[2] == "" {
			continue
		}
		for _, l := range strings.Split(m[2], ",") {
			l = strings.TrimSpace(l)
			if boundedLabelNames[l] {
				continue
			}
			if owner, ok := reviewedIdentifierLabels[l]; ok && owner == name {
				continue
			}
			t.Errorf("metric %s has unreviewed label %q: labels must be bounded enums; "+
				"never a Telegram id, handle or phone number (see AGENTS.md, Safety rules). "+
				"Add it to boundedLabelNames only if its values are a closed set", name, l)
		}
	}
	if seen == 0 {
		t.Fatal("no collector descriptors observed: cannot verify labels")
	}
}

// The CIMD counters are exported at zero for every label combination, so
// an absent series means an older release, never "no refusals"
// (mctl-telegram#1675).
func TestOAuthCIMDSeriesExportedAtZero(t *testing.T) {
	reg := New()
	if n := testutil.CollectAndCount(reg.OAuthCIMDUnavailableTotal); n != 0 {
		t.Fatalf("before init: %d series", n)
	}
	reg.InitOAuthCIMDSeries([]string{"/oauth/token", "/oauth/authorize"}, []string{"document_fetch", "jwks_fetch"}, []string{"token_refresh"})
	if n := testutil.CollectAndCount(reg.OAuthCIMDUnavailableTotal); n != 4 {
		t.Fatalf("unavailable series = %d, want 4", n)
	}
	if n := testutil.CollectAndCount(reg.OAuthCIMDStaleServedTotal); n != 1 {
		t.Fatalf("stale series = %d, want 1", n)
	}
	if got := testutil.ToFloat64(reg.OAuthCIMDUnavailableTotal.WithLabelValues("/oauth/token", "jwks_fetch")); got != 0 {
		t.Fatalf("initial value %v, want 0", got)
	}
	reg.CountOAuthCIMDUnavailable("/oauth/token", "document_fetch")
	if got := testutil.ToFloat64(reg.OAuthCIMDUnavailableTotal.WithLabelValues("/oauth/token", "document_fetch")); got != 1 {
		t.Fatalf("after one refusal %v, want 1", got)
	}
}

func TestConnectStageLabels(t *testing.T) {
	r := New()
	r.CountConnectStage("chatgpt", "authorize", "unrecognized")
	r.CountConnectStage("raw-client", "authorize", "")
	r.CountConnectStage("claude", "unrecognized", "")
	if n := testutil.CollectAndCount(r.connectStageTotal); n != 36 {
		t.Fatalf("got %d client and stage combinations", n)
	}
	if n := testutil.ToFloat64(r.connectStageTotal.WithLabelValues("chatgpt", "authorize", "unattributed")); n != 1 {
		t.Fatal("missing authorize event")
	}
}
