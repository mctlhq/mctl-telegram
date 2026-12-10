package main

import (
	"strings"
	"testing"
	"time"
)

func paEnv(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"AGENT_API_BASE_URL": "http://127.0.0.1:1/api/agent/v1", "AGENT_API_TOKEN": "pool-token",
		"AGENT_CREDENTIAL_DOMAIN_ID": "test-domain", "AGENT_RUNNER": "openai", "AGENT_WORKER_PA": "true",
		"AGENT_PA_BASE_URL": "http://127.0.0.1:1",
		"AGENT_MODEL":       "m", "AGENT_OPENAI_BASE_URL": "http://127.0.0.1:1", "AGENT_OPENAI_API_KEY": "k",
		"MODEL_INPUT_USD_PER_MTOK": "1", "MODEL_OUTPUT_USD_PER_MTOK": "2",
		"AGENT_OPENAI_MAX_OUTPUT_TOKENS": "1024", "AGENT_HEALTH_ADDR": "127.0.0.1:0",
	} {
		t.Setenv(k, v)
	}
}

// TestRun_PAModeFailsClosedPerSetting: each PA-mode setting is broken one
// at a time and run() refuses to start, naming it.
func TestRun_PAModeFailsClosedPerSetting(t *testing.T) {
	for _, tc := range []struct{ key, val, want string }{
		{"AGENT_WORKER_PA", "yes", "AGENT_WORKER_PA"},
		{"AGENT_RUNNER", "claude", "AGENT_RUNNER=openai"},
		{"AGENT_RUNNER", "", "AGENT_RUNNER=openai"},
		{"AGENT_PA_BASE_URL", "", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "ftp://example.org", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "https://example.org/api/agent/v1", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "https://user:pw@example.org", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "https://example.org?x=1", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "http://tg.example.org", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "http://mctl-telegram.svc.example.org", "AGENT_PA_BASE_URL"},
		{"AGENT_PA_BASE_URL", "http://10.0.0.7:8080", "AGENT_PA_BASE_URL"},
		{"AGENT_MODEL", "", "AGENT_MODEL"},
		{"AGENT_OPENAI_API_KEY", "", "AGENT_OPENAI_API_KEY"},
		{"MODEL_INPUT_USD_PER_MTOK", "0", "MODEL_INPUT_USD_PER_MTOK"},
		{"MODEL_OUTPUT_USD_PER_MTOK", "0", "MODEL_OUTPUT_USD_PER_MTOK"},
		{"AGENT_OPENAI_MAX_OUTPUT_TOKENS", "", "AGENT_OPENAI_MAX_OUTPUT_TOKENS"},
		{"AGENT_OPENAI_EXTRA_BODY", `{"model":"other"}`, "AGENT_OPENAI_EXTRA_BODY"},
		{"AGENT_WORKER_CONCURRENCY", "0", "AGENT_WORKER_CONCURRENCY"},
	} {
		t.Run(tc.key+"="+tc.val, func(t *testing.T) {
			paEnv(t)
			t.Setenv(tc.key, tc.val)
			// A setting that is not refused starts the worker, which never
			// returns: that is a failure, reported instead of a hang.
			done := make(chan error, 1)
			go func() { done <- run() }()
			var err error
			select {
			case err = <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("run() started instead of refusing %s", tc.key)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v want an error naming %s", err, tc.want)
			}
		})
	}
}

func TestPAWorkerFromEnv(t *testing.T) {
	paEnv(t)
	t.Setenv("AGENT_PA_BASE_URL", "https://example.org/")
	w, err := paWorkerFromEnv("openai", "pool-token", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.BaseURL != "https://example.org/" || w.PoolToken != "pool-token" || w.Health == nil ||
		w.Prices.InputUSDPerMTok != 1 || w.Prices.OutputUSDPerMTok != 2 || w.Concurrency != 1 {
		t.Fatalf("worker = %+v", w)
	}
}

// TestValidatePABaseURL_PlainHTTP: http only to cluster-local or loopback
// hosts, which carry the credential no further than the cluster.
func TestValidatePABaseURL_PlainHTTP(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://tg.example.org":                                    true,
		"http://mctl-telegram.mctl-telegram.svc":                    true,
		"http://mctl-telegram.mctl-telegram.svc.cluster.local:8080": true,
		"http://localhost:8080":                                     true,
		"http://127.0.0.1:1":                                        true,
		"http://[::1]:1":                                            true,
		"http://tg.example.org":                                     false,
		"http://svc.example.org":                                    false,
		"http://example.svc.evil.org":                               false,
		// The suffix is a whole label: a host that merely ends in "svc"
		// is not cluster-local (#1343, mutant HasSuffix(host, "svc")).
		"http://evilsvc":                    false,
		"http://x.notsvc":                   false,
		"http://x.notsvc.cluster.local":     false,
		"http://evilsvc.cluster.local:8080": false,
		"http://10.0.0.7":                   false,
	} {
		if err := validatePABaseURL(raw); (err == nil) != ok {
			t.Errorf("%s: err = %v, want ok %v", raw, err, ok)
		}
	}
}

// TestPAWorkerFromEnv_Streaming: the worker streams only when
// AGENT_PA_STREAMING says true, and a value that cannot be read refuses to
// start instead of picking a side.
func TestPAWorkerFromEnv_Streaming(t *testing.T) {
	for _, tc := range []struct {
		val  string
		want bool
		bad  bool
	}{{"", false, false}, {"false", false, false}, {"true", true, false}, {"maybe", false, true}} {
		t.Run("value="+tc.val, func(t *testing.T) {
			paEnv(t)
			t.Setenv("AGENT_PA_BASE_URL", "https://example.org/")
			t.Setenv("AGENT_PA_STREAMING", tc.val)
			w, err := paWorkerFromEnv("openai", "pool-token", nil)
			if tc.bad {
				if err == nil || !strings.Contains(err.Error(), "AGENT_PA_STREAMING") {
					t.Fatalf("err = %v, want one naming AGENT_PA_STREAMING", err)
				}
				return
			}
			if err != nil || w.Streaming != tc.want {
				t.Fatalf("streaming = %v, %v; want %v", w, err, tc.want)
			}
		})
	}
}

// TestPAWorkerFromEnv_PricingTelemetry: MODEL_PRICE_SOURCE and
// MODEL_PRICING_BASIS label the cost telemetry; unset keeps today's startup,
// and an invalid value refuses to start.
func TestPAWorkerFromEnv_PricingTelemetry(t *testing.T) {
	paEnv(t)
	t.Setenv("AGENT_PA_BASE_URL", "https://example.org/")
	w, err := paWorkerFromEnv("openai", "pool-token", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.Prices.Source != "env" || w.Prices.Basis != "token" || w.ModelName != "m" {
		t.Fatalf("defaults: %+v model %q", w.Prices, w.ModelName)
	}
	t.Setenv("MODEL_PRICE_SOURCE", "nebius-list-2026-11")
	t.Setenv("MODEL_PRICING_BASIS", "Subscription")
	w, err = paWorkerFromEnv("openai", "pool-token", nil)
	if err != nil || w.Prices.Source != "nebius-list-2026-11" || w.Prices.Basis != "subscription" {
		t.Fatalf("set: %+v, %v", w, err)
	}
	for _, tc := range []struct{ key, val string }{
		{"MODEL_PRICE_SOURCE", "has space"},
		{"MODEL_PRICE_SOURCE", strings.Repeat("a", 65)},
		{"MODEL_PRICING_BASIS", "actual"},
		{"MODEL_PRICING_BASIS", "free"},
	} {
		paEnv(t)
		t.Setenv("AGENT_PA_BASE_URL", "https://example.org/")
		t.Setenv("MODEL_PRICE_SOURCE", "")
		t.Setenv("MODEL_PRICING_BASIS", "")
		t.Setenv(tc.key, tc.val)
		if _, err := paWorkerFromEnv("openai", "pool-token", nil); err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s=%q: err = %v", tc.key, tc.val, err)
		}
	}
}
