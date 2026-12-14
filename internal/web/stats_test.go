package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/ui"
)

// fakeStatsSource is read by the test while the sampler goroutine calls it,
// so the call counter is atomic and the result fields are guarded by mu.
type fakeStatsSource struct {
	mu    sync.Mutex
	stats db.PublicStats
	err   error
	calls atomic.Int64
}

func (f *fakeStatsSource) PublicStatsQuery(context.Context, []int64) (db.PublicStats, error) {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats, f.err
}

func (f *fakeStatsSource) set(stats db.PublicStats, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stats, f.err = stats, err
}

func TestStatsJSON_EmptyCacheIs503NotZeros(t *testing.T) {
	cache := &StatsCache{}
	rec := httptest.NewRecorder()
	StatsJSON(cache).ServeHTTP(rec, httptest.NewRequest("GET", "/api/stats", nil))
	if rec.Code != 503 {
		t.Fatalf("empty cache: status %d, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("empty cache: Retry-After missing")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("empty cache: Access-Control-Allow-Origin = %q, want * so a cross-origin page can read the 503", got)
	}
	if strings.Contains(rec.Body.String(), `"tool_calls_total"`) {
		t.Errorf("empty cache must not serve a zero-filled body, got %s", rec.Body.String())
	}
}

func TestStatsJSON_ServesSnapshotCacheable(t *testing.T) {
	cache := &StatsCache{}
	at := time.Date(2026, 11, 1, 12, 30, 0, 0, time.UTC)
	cache.Set(StatsSnapshot{AccountsTotal: 97, ToolCallsTotal: 57339, ActiveUsers30d: 50, SessionsConnected: 60, UpdatedAt: at})
	rec := httptest.NewRecorder()
	StatsJSON(cache).ServeHTTP(rec, httptest.NewRequest("GET", "/api/stats", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
		t.Errorf("Cache-Control = %q", cc)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("json: %v", err)
	}
	for k, want := range map[string]float64{"accounts_total": 97, "tool_calls_total": 57339, "active_users_30d": 50, "sessions_connected": 60} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	if got["updated_at"] != "2026-11-01T12:30:00Z" {
		t.Errorf("updated_at = %v", got["updated_at"])
	}
	if len(got) != 5 {
		t.Errorf("body has %d keys, want exactly 5 aggregate fields: %v", len(got), got)
	}
}

func TestSampleStats_KeepsPreviousOnError(t *testing.T) {
	cache := &StatsCache{}
	src := &fakeStatsSource{stats: db.PublicStats{AccountsTotal: 1, ToolCallsTotal: 2, ActiveUsers30d: 3, SessionsConnected: 4}}
	now := func() time.Time { return time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC) }
	if err := SampleStats(context.Background(), src, cache, nil, now); err != nil {
		t.Fatal(err)
	}
	first, ok := cache.Get()
	if !ok || first.ToolCallsTotal != 2 {
		t.Fatalf("first sample not stored: %+v ok=%v", first, ok)
	}
	src.set(db.PublicStats{}, errors.New("db down"))
	if err := SampleStats(context.Background(), src, cache, nil, now); err == nil {
		t.Fatal("expected error from failing source")
	}
	after, ok := cache.Get()
	if !ok || after != first {
		t.Errorf("failed sample must leave the previous snapshot: got %+v ok=%v", after, ok)
	}
}

func TestStartStatsSampler_DisabledAndCancelled(t *testing.T) {
	// every <= 0: nothing runs, the cache stays empty, no goroutine starts.
	cache := &StatsCache{}
	src := &fakeStatsSource{stats: db.PublicStats{AccountsTotal: 1}}
	StartStatsSampler(context.Background(), src, cache, nil, 0)
	time.Sleep(20 * time.Millisecond)
	if _, ok := cache.Get(); ok || src.calls.Load() != 0 {
		t.Fatalf("disabled sampler must not sample: ok=%v calls=%d", ok, src.calls.Load())
	}

	// Enabled: samples immediately, then stops ticking once ctx is cancelled.
	cache = &StatsCache{}
	src = &fakeStatsSource{stats: db.PublicStats{AccountsTotal: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	StartStatsSampler(ctx, src, cache, nil, 5*time.Millisecond)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, ok := cache.Get(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sampler never filled the cache")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	time.Sleep(30 * time.Millisecond)
	n := src.calls.Load()
	time.Sleep(50 * time.Millisecond)
	if got := src.calls.Load(); got != n {
		t.Errorf("sampler kept running after cancel: %d -> %d calls", n, got)
	}
}

func TestLanding_StatsStripOnlyWhenSampled(t *testing.T) {
	cache := &StatsCache{}
	h := Landing("https://tg.mctl.ai", "/mcp", "https://tg.mctl.ai", true, WithStats(cache))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `id="stats"`) {
		t.Fatal("strip rendered before any sample exists")
	}

	cache.Set(StatsSnapshot{AccountsTotal: 97, ToolCallsTotal: 57339, ActiveUsers30d: 50, SessionsConnected: 60,
		UpdatedAt: time.Date(2026, 11, 1, 12, 30, 0, 0, time.UTC)})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	for _, must := range []string{
		`id="stats"`,
		`data-stat="tool_calls_total">57k<`,
		`data-stat="accounts_total">97<`,
		`data-stat="active_users_30d">50<`,
		`data-stat="sessions_connected">60<`,
		`datetime="2026-11-01T12:30:00Z"`,
		`12:30 UTC`,
		`src="` + ui.AssetURL("landing.js") + `"`,
	} {
		if !strings.Contains(body, must) {
			t.Errorf("landing with stats missing %q", must)
		}
	}
	// The hero actions: Copy MCP URL is the primary control, Connect in
	// Claude is gone from the actions row.
	if !strings.Contains(body, `<button class="cta-btn" type="button" id="copy-mcp-url"`) {
		t.Error("Copy MCP URL is not the primary hero button")
	}
	if strings.Contains(body, `href="#claude">Connect in Claude</a>`) {
		t.Error("Connect in Claude button still in the hero actions")
	}

	// Without the option the page is unchanged: no strip even with a cache.
	plain := httptest.NewRecorder()
	Landing("https://tg.mctl.ai", "/mcp", "https://tg.mctl.ai", true).ServeHTTP(plain, httptest.NewRequest("GET", "/", nil))
	if strings.Contains(plain.Body.String(), `id="stats"`) {
		t.Error("strip rendered without WithStats")
	}
}

// The refresh logic moved out of the page into /assets/landing.<hash>.js; the
// served file, not the HTML, must carry it.
func TestLandingScript_RefreshesStatsFromAPI(t *testing.T) {
	rec := httptest.NewRecorder()
	ui.AssetHandler().ServeHTTP(rec, httptest.NewRequest("GET", ui.AssetURL("landing.js"), nil))
	if rec.Code != 200 {
		t.Fatalf("landing.js: status %d", rec.Code)
	}
	for _, must := range []string{`fetch('/api/stats'`, `data-stat`, `stats-updated`, `copy-mcp-url`, `connect-tabs`} {
		if !strings.Contains(rec.Body.String(), must) {
			t.Errorf("landing.js lost %q", must)
		}
	}
}

// The tool-call counter is shown in full thousands by the server and by the
// refresh script, and no stat value may wrap on a narrow screen.
func TestLanding_ToolCallsCompactAndNoWrap(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1k", 1999: "1k", 176662: "176k", 1234567: "1234k"} {
		if got := ui.FormatCompact(n); got != want {
			t.Errorf("FormatCompact(%d) = %q, want %q", n, got, want)
		}
	}
	rec := httptest.NewRecorder()
	ui.AssetHandler().ServeHTTP(rec, httptest.NewRequest("GET", ui.AssetURL("landing.js"), nil))
	for _, must := range []string{
		`n >= 1000 ? Math.floor(n / 1000) + 'k' : String(n)`,
		`key === 'tool_calls_total' ? compact(v) : fmt(v)`,
	} {
		if !strings.Contains(rec.Body.String(), must) {
			t.Errorf("landing.js refresh missing %q", must)
		}
	}
	page := httptest.NewRecorder()
	Landing("https://tg.mctl.ai", "/mcp", "https://tg.mctl.ai", true).ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	_, rule, found := strings.Cut(page.Body.String(), ".stat__value {")
	rule, _, _ = strings.Cut(rule, "}")
	if !found || !strings.Contains(rule, "white-space: nowrap;") {
		t.Errorf(".stat__value must not wrap; rule: %q", rule)
	}
}

func TestFormatCount(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 7: "7", 97: "97", 999: "999", 1000: "1,000", 57339: "57,339", 1234567: "1,234,567", -1234: "-1,234"} {
		if got := ui.FormatCount(n); got != want {
			t.Errorf("FormatCount(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestStatsJSON_CORSIsSimpleRequest pins the cross-origin contract: both the
// snapshot and the warming-up answer carry a literal "*" (the body is
// deployment-wide counts only) and no Vary: Origin, so the public cache
// holds one copy regardless of the caller's origin.
func TestStatsJSON_CORSIsSimpleRequest(t *testing.T) {
	warm := &StatsCache{}
	warm.Set(StatsSnapshot{AccountsTotal: 1, UpdatedAt: time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)})
	for _, tc := range []struct {
		name  string
		cache *StatsCache
		want  int
	}{
		{"snapshot", warm, 200},
		{"warming up", &StatsCache{}, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/stats", nil)
			req.Header.Set("Origin", "https://example.test")
			rec := httptest.NewRecorder()
			StatsJSON(tc.cache).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d", rec.Code, tc.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
			}
			for _, v := range rec.Header().Values("Vary") {
				if strings.Contains(strings.ToLower(v), "origin") {
					t.Errorf("Vary = %q must not name Origin: the answer is origin-independent", v)
				}
			}
		})
	}
}
