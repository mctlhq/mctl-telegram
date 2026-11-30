package docs

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRunbookAnchorsPresent(t *testing.T) {
	data, err := os.ReadFile("runbook.md")
	if err != nil {
		t.Fatalf("failed to read runbook.md: %v", err)
	}
	content := string(data)

	anchors := []string{
		"mctltelegramnearcapacity",
		"mctltelegramfloodwaitspike",
		"mctltelegramoauthpendingstuck",
		"jwtfailures",
		"telegramclienterrors",
		"ratelimitspike",
		"sloburnrate",
		"mctlagentmanagedglobalcaphit",
		"mctlagentmanagedspendhigh",
		"mctlagentmanagedpoolworkerdown",
	}

	for _, anchor := range anchors {
		want := `id="` + anchor + `"`
		if !strings.Contains(content, want) {
			t.Errorf("runbook.md missing anchor: %s", want)
		}
	}
}

func TestRunbookMetricNamesRegistered(t *testing.T) {
	runbookData, err := os.ReadFile("runbook.md")
	if err != nil {
		t.Fatalf("failed to read runbook.md: %v", err)
	}

	metricsSource := readGoSources(t, "../internal/metrics")

	re := regexp.MustCompile(`mctl_[a-z_]+`)
	names := re.FindAllString(string(runbookData), -1)

	seen := make(map[string]bool)
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if strings.Contains(metricsSource, baseSeriesName(name)) {
			continue
		}
		t.Errorf("metric name %q found in runbook.md but not in internal/metrics", name)
	}
}

// histogramSuffixes are the series Prometheus derives from a single registered
// histogram or summary. Only the base name appears in metrics.go, but a
// histogram_quantile query cannot be written without the _bucket series, so a
// correct runbook necessarily names one that the registry source never spells
// out. Stripping the suffix keeps the check on the registered metric.
var histogramSuffixes = []string{"_bucket", "_count", "_sum"}

// baseSeriesName maps a derived series back to the metric it belongs to.
// Names that carry no derived suffix are returned unchanged.
func baseSeriesName(name string) string {
	for _, suffix := range histogramSuffixes {
		if trimmed, ok := strings.CutSuffix(name, suffix); ok {
			return trimmed
		}
	}
	return name
}

// readGoSources concatenates the non-test Go files of dir, so a metric or
// env name is found whichever file of the package registers or reads it.
func readGoSources(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var b strings.Builder
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		data, err := os.ReadFile(dir + "/" + n)
		if err != nil {
			t.Fatalf("read %s/%s: %v", dir, n, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		t.Fatalf("no Go sources in %s", dir)
	}
	return b.String()
}

// The "Query one PA run" section exists, covers what an on-call engineer
// needs, and uses synthetic ids only: no standalone number of more than six
// digits, which is the shape of a Telegram or principal id.
func TestRunbookQueryOnePARun(t *testing.T) {
	data, err := os.ReadFile("runbook.md")
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	start := strings.Index(content, "\n## Query one PA run")
	if start < 0 {
		t.Fatal("runbook.md has no \"Query one PA run\" section")
	}
	section := content[start+1:]
	if next := strings.Index(section[3:], "\n## "); next >= 0 {
		section = section[:next+3]
	}
	for _, want := range []string{"job_id", "trace_id", "Tempo", "histogram_quantile(0.95", "PA_TRACE_SAMPLE_RATIO",
		"partial", "mctl_pa_trace_spans_dropped_total", "Kill switch", "Enablement preconditions"} {
		if !strings.Contains(section, want) {
			t.Errorf("\"Query one PA run\" does not mention %q", want)
		}
	}
	if m := regexp.MustCompile(`\b\d{7,}\b`).FindString(section); m != "" {
		t.Errorf("\"Query one PA run\" carries the long number %q; use a synthetic id of at most six digits", m)
	}
	if !strings.Contains(content, "`mctl_pa_trace_spans_dropped_total` | none |") {
		t.Error("the PA telemetry inventory does not list mctl_pa_trace_spans_dropped_total")
	}
}
