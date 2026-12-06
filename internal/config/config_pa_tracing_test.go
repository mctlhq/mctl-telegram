package config

import "testing"

// TestLoadPA_Tracing: tracing is off and the ratio is 1 by default, both are
// read only when PA_ENABLED, and an unusable value refuses to start.
func TestLoadPA_Tracing(t *testing.T) {
	enable := func(t *testing.T) {
		t.Setenv("PA_ENABLED", "true")
		setPAServerSecrets(t)
		t.Setenv("PA_BOT_TOKEN", testPABotToken)
		t.Setenv("PA_WEBHOOK_SECRET", testPASecret)
		t.Setenv("PA_WEBHOOK_URL", testPAWebhookURL)
		t.Setenv("TELEGRAM_LOGIN_BOT_TOKEN", testLoginBotToken)
	}
	t.Run("defaults", func(t *testing.T) {
		enable(t)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PATracingEnabled || cfg.PATraceSampleRatio != 1 {
			t.Fatalf("defaults = %v/%v", cfg.PATracingEnabled, cfg.PATraceSampleRatio)
		}
	})
	t.Run("set", func(t *testing.T) {
		enable(t)
		t.Setenv("PA_TRACING_ENABLED", "true")
		t.Setenv("PA_TRACE_SAMPLE_RATIO", "0.25")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.PATracingEnabled || cfg.PATraceSampleRatio != 0.25 {
			t.Fatalf("set = %v/%v", cfg.PATracingEnabled, cfg.PATraceSampleRatio)
		}
	})
	t.Run("bounds", func(t *testing.T) {
		for _, v := range []string{"0", "1"} {
			enable(t)
			t.Setenv("PA_TRACE_SAMPLE_RATIO", v)
			if _, err := Load(); err != nil {
				t.Fatalf("ratio %s refused: %v", v, err)
			}
		}
	})
	t.Run("refused", func(t *testing.T) {
		for _, tc := range []struct{ key, val string }{
			{"PA_TRACE_SAMPLE_RATIO", "-0.1"},
			{"PA_TRACE_SAMPLE_RATIO", "1.5"},
			{"PA_TRACE_SAMPLE_RATIO", "NaN"},
			{"PA_TRACE_SAMPLE_RATIO", "half"},
			{"PA_TRACING_ENABLED", "sometimes"},
		} {
			enable(t)
			t.Setenv(tc.key, tc.val)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%s accepted", tc.key, tc.val)
			}
		}
	})
	t.Run("off with PA", func(t *testing.T) {
		t.Setenv("PA_ENABLED", "false")
		t.Setenv("PA_TRACING_ENABLED", "true")
		t.Setenv("PA_TRACE_SAMPLE_RATIO", "bad")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PATracingEnabled {
			t.Fatal("tracing read with PA off")
		}
	})
}
