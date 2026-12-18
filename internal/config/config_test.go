package config

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/productupdate"
)

func TestLoadProductUpdateFeedDir(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if cfg.ProductUpdateFeedDir != productupdate.FeedDir {
			t.Errorf("ProductUpdateFeedDir = %q, want default %q", cfg.ProductUpdateFeedDir, productupdate.FeedDir)
		}
	})
	t.Run("override", func(t *testing.T) {
		t.Setenv("PRODUCT_UPDATE_FEED_DIR", "/srv/product-updates")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		if cfg.ProductUpdateFeedDir != "/srv/product-updates" {
			t.Errorf("ProductUpdateFeedDir = %q, want override", cfg.ProductUpdateFeedDir)
		}
	})
}

func TestLoadDBPoolEnvVars(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantMaxOpen int
		wantMaxIdle int
	}{
		{
			name:        "DB_MAX_OPEN_CONNS set to 25",
			env:         map[string]string{"DB_MAX_OPEN_CONNS": "25"},
			wantMaxOpen: 25,
			wantMaxIdle: 0,
		},
		{
			name:        "DB_MAX_IDLE_CONNS set to 5",
			env:         map[string]string{"DB_MAX_IDLE_CONNS": "5"},
			wantMaxOpen: 0,
			wantMaxIdle: 5,
		},
		{
			name:        "both unset returns zero sentinel",
			env:         map[string]string{},
			wantMaxOpen: 0,
			wantMaxIdle: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.DBMaxOpenConns != tc.wantMaxOpen {
				t.Errorf("DBMaxOpenConns = %d, want %d", cfg.DBMaxOpenConns, tc.wantMaxOpen)
			}
			if cfg.DBMaxIdleConns != tc.wantMaxIdle {
				t.Errorf("DBMaxIdleConns = %d, want %d", cfg.DBMaxIdleConns, tc.wantMaxIdle)
			}
		})
	}
}

func TestLoadOAuthAllowImplicitClientDefaultsOff(t *testing.T) {
	t.Setenv("OAUTH_ALLOW_IMPLICIT_CLIENT", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.OAUTHAllowImplicitClient {
		t.Fatal("OAUTH_ALLOW_IMPLICIT_CLIENT must default to false")
	}
	if cfg.AllowSharedHMACLegacy {
		t.Fatal("AUTH_ALLOW_SHARED_HMAC_LEGACY must default to false")
	}
	if cfg.OAUTHRegisterRatePerMin != 10 {
		t.Fatalf("OAUTH_REGISTER_RATE_PER_MIN default = %d, want 10", cfg.OAUTHRegisterRatePerMin)
	}

	t.Setenv("OAUTH_ALLOW_IMPLICIT_CLIENT", "true")
	t.Setenv("AUTH_ALLOW_SHARED_HMAC_LEGACY", "true")
	t.Setenv("OAUTH_REGISTER_RATE_PER_MIN", "3")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if !cfg.OAUTHAllowImplicitClient {
		t.Fatal("OAUTH_ALLOW_IMPLICIT_CLIENT=true was ignored")
	}
	if !cfg.AllowSharedHMACLegacy {
		t.Fatal("AUTH_ALLOW_SHARED_HMAC_LEGACY=true was ignored")
	}
	if cfg.OAUTHRegisterRatePerMin != 3 {
		t.Fatalf("OAUTH_REGISTER_RATE_PER_MIN = %d, want 3", cfg.OAUTHRegisterRatePerMin)
	}
}

func TestLoadOAuthAllowedImplicitHosts(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want []string
	}{
		{
			name: "unset leaves the list empty so internal/oauth applies its default",
			env:  "",
			want: nil,
		},
		{
			name: "comma-separated hosts are split",
			env:  "claude.ai,chatgpt.com,antigravity.google",
			want: []string{"claude.ai", "chatgpt.com", "antigravity.google"},
		},
		{
			name: "surrounding whitespace is trimmed",
			env:  " claude.ai , antigravity.google ",
			want: []string{"claude.ai", "antigravity.google"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OAUTH_ALLOWED_IMPLICIT_HOSTS", tc.env)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if len(cfg.OAUTHAllowedImplicitHosts) != len(tc.want) {
				t.Fatalf("OAUTHAllowedImplicitHosts = %#v, want %#v", cfg.OAUTHAllowedImplicitHosts, tc.want)
			}
			for i, want := range tc.want {
				if cfg.OAUTHAllowedImplicitHosts[i] != want {
					t.Errorf("host[%d] = %q, want %q", i, cfg.OAUTHAllowedImplicitHosts[i], want)
				}
			}
		})
	}
}

func TestLoadOAuthDCRRedirectURIs(t *testing.T) {
	tests := []struct {
		name string
		env  string
		want []string
	}{
		{name: "unset leaves DCR registration unchanged", env: "", want: nil},
		{
			name: "comma-separated URIs are split and trimmed, never otherwise altered",
			env:  " https://portal.example.test/servers-callback , https://dash.example.test/a/oauth-callback/tg ",
			want: []string{"https://portal.example.test/servers-callback", "https://dash.example.test/a/oauth-callback/tg"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OAUTH_DCR_REDIRECT_URIS", tc.env)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if !reflect.DeepEqual(cfg.OAUTHDCRRedirectURIs, tc.want) {
				t.Fatalf("OAUTHDCRRedirectURIs = %#v, want %#v", cfg.OAUTHDCRRedirectURIs, tc.want)
			}
		})
	}
}

func TestLoadAPIRateLimitEnvVars(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantRate  float64
		wantBurst int
	}{
		{
			name:      "both unset disables the limiter",
			env:       map[string]string{},
			wantRate:  0,
			wantBurst: 0,
		},
		{
			name:      "rate and burst set",
			env:       map[string]string{"TG_API_RATE_PER_SEC": "25", "TG_API_RATE_BURST": "50"},
			wantRate:  25,
			wantBurst: 50,
		},
		{
			name:      "fractional rate parses",
			env:       map[string]string{"TG_API_RATE_PER_SEC": "0.5"},
			wantRate:  0.5,
			wantBurst: 0,
		},
		{
			name:      "garbage rate falls back to disabled",
			env:       map[string]string{"TG_API_RATE_PER_SEC": "notanumber"},
			wantRate:  0,
			wantBurst: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.TGAPIRatePerSec != tc.wantRate {
				t.Errorf("TGAPIRatePerSec = %v, want %v", cfg.TGAPIRatePerSec, tc.wantRate)
			}
			if cfg.TGAPIRateBurst != tc.wantBurst {
				t.Errorf("TGAPIRateBurst = %d, want %d", cfg.TGAPIRateBurst, tc.wantBurst)
			}
		})
	}
}

// TestLoadMediaUploadMaxBytes mirrors the download cap's coverage: default
// value and an env override, plus independence from MEDIA_DOWNLOAD_MAX_BYTES
// (the two caps must not accidentally share one knob).
func TestLoadMediaUploadMaxBytes(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want int64
	}{
		{
			name: "default is 20 MiB",
			env:  map[string]string{},
			want: 20971520,
		},
		{
			name: "env override",
			env:  map[string]string{"MEDIA_UPLOAD_MAX_BYTES": "1048576"},
			want: 1048576,
		},
		{
			name: "garbage value falls back to default",
			env:  map[string]string{"MEDIA_UPLOAD_MAX_BYTES": "notanumber"},
			want: 20971520,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.MediaUploadMaxBytes != tc.want {
				t.Errorf("MediaUploadMaxBytes = %d, want %d", cfg.MediaUploadMaxBytes, tc.want)
			}
		})
	}
}

// TestLoadMediaUploadMaxBytes_IndependentFromDownloadCap guards against the
// two caps being accidentally collapsed into one env var — see design.md's
// "Alternatives" section for why they are deliberately independent.
func TestLoadMediaUploadMaxBytes_IndependentFromDownloadCap(t *testing.T) {
	t.Setenv("MEDIA_DOWNLOAD_MAX_BYTES", "5000000")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.MediaDownloadMaxBytes != 5000000 {
		t.Errorf("MediaDownloadMaxBytes = %d, want 5000000", cfg.MediaDownloadMaxBytes)
	}
	if cfg.MediaUploadMaxBytes != 20971520 {
		t.Errorf("MediaUploadMaxBytes = %d, want unaffected default 20971520, got %d", cfg.MediaUploadMaxBytes, cfg.MediaUploadMaxBytes)
	}
}

// TestLoadBulkMediaByteCap (issue #705, T9) covers BULK_MEDIA_BYTE_CAP's
// default, an env override and the <= 0 fallback, mirroring
// TestLoadMediaUploadMaxBytes.
func TestLoadBulkMediaByteCap(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want int64
	}{
		{name: "default is 8 MiB", env: map[string]string{}, want: 8388608},
		{name: "env override", env: map[string]string{"BULK_MEDIA_BYTE_CAP": "1048576"}, want: 1048576},
		{name: "garbage value falls back to default", env: map[string]string{"BULK_MEDIA_BYTE_CAP": "notanumber"}, want: 8388608},
		{name: "zero falls back to the default", env: map[string]string{"BULK_MEDIA_BYTE_CAP": "0"}, want: 8388608},
		{name: "negative falls back to the default", env: map[string]string{"BULK_MEDIA_BYTE_CAP": "-1"}, want: 8388608},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.BulkMediaByteCap != tc.want {
				t.Errorf("BulkMediaByteCap = %d, want %d", cfg.BulkMediaByteCap, tc.want)
			}
		})
	}
}

// TestLoadMediaTextInlineCapBytes (issue #705, T9) covers
// MEDIA_TEXT_INLINE_CAP_BYTES's default and env override, including the 0
// ("always inline") special case.
func TestLoadMediaTextInlineCapBytes(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want int64
	}{
		{name: "default is 1 MiB", env: map[string]string{}, want: 1048576},
		{name: "env override", env: map[string]string{"MEDIA_TEXT_INLINE_CAP_BYTES": "2097152"}, want: 2097152},
		{name: "zero means always inline", env: map[string]string{"MEDIA_TEXT_INLINE_CAP_BYTES": "0"}, want: 0},
		{name: "negative falls back to the default", env: map[string]string{"MEDIA_TEXT_INLINE_CAP_BYTES": "-1"}, want: 1048576},
		{name: "garbage value falls back to default", env: map[string]string{"MEDIA_TEXT_INLINE_CAP_BYTES": "notanumber"}, want: 1048576},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.MediaTextInlineCapBytes != tc.want {
				t.Errorf("MediaTextInlineCapBytes = %d, want %d", cfg.MediaTextInlineCapBytes, tc.want)
			}
		})
	}
}

// TestLoadMediaMaxConcurrent (issue #705, T9) covers MEDIA_MAX_CONCURRENT's
// default and env override, including the 0 ("unlimited") special case.
func TestLoadMediaMaxConcurrent(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want int
	}{
		{name: "default is 2", env: map[string]string{}, want: 2},
		{name: "env override", env: map[string]string{"MEDIA_MAX_CONCURRENT": "5"}, want: 5},
		{name: "zero means unlimited", env: map[string]string{"MEDIA_MAX_CONCURRENT": "0"}, want: 0},
		{name: "negative falls back to the default", env: map[string]string{"MEDIA_MAX_CONCURRENT": "-1"}, want: 2},
		{name: "garbage value falls back to default", env: map[string]string{"MEDIA_MAX_CONCURRENT": "notanumber"}, want: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.MediaMaxConcurrent != tc.want {
				t.Errorf("MediaMaxConcurrent = %d, want %d", cfg.MediaMaxConcurrent, tc.want)
			}
		})
	}
}

// TestLoadMediaGateConfig_IndependentFromDownloadCap guards against issue
// #705's three new knobs being accidentally collapsed with
// MEDIA_DOWNLOAD_MAX_BYTES, mirroring
// TestLoadMediaUploadMaxBytes_IndependentFromDownloadCap.
func TestLoadMediaGateConfig_IndependentFromDownloadCap(t *testing.T) {
	t.Setenv("MEDIA_DOWNLOAD_MAX_BYTES", "5000000")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.BulkMediaByteCap != 8388608 {
		t.Errorf("BulkMediaByteCap = %d, want unaffected default 8388608", cfg.BulkMediaByteCap)
	}
	if cfg.MediaTextInlineCapBytes != 1048576 {
		t.Errorf("MediaTextInlineCapBytes = %d, want unaffected default 1048576", cfg.MediaTextInlineCapBytes)
	}
	if cfg.MediaMaxConcurrent != 2 {
		t.Errorf("MediaMaxConcurrent = %d, want unaffected default 2", cfg.MediaMaxConcurrent)
	}
}

// TestLoadAppsEnabled is T13: MCP_APPS_ENABLED defaults to false and parses
// "true", mirroring AGENT_ENABLED's envBool wiring.
func TestLoadAppsEnabled(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "default is false", env: map[string]string{}, want: false},
		{name: "true enables it", env: map[string]string{"MCP_APPS_ENABLED": "true"}, want: true},
		{name: "false stays off", env: map[string]string{"MCP_APPS_ENABLED": "false"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.AppsEnabled != tc.want {
				t.Errorf("AppsEnabled = %v, want %v", cfg.AppsEnabled, tc.want)
			}
		})
	}
}

func TestLoadAppsWorkspaceOnly(t *testing.T) {
	t.Setenv("MCP_APPS_ENABLED", "true")
	t.Setenv("MCP_APPS_WORKSPACE_ONLY", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AppsEnabled || !cfg.AppsWorkspaceOnly {
		t.Fatal("Workspace-only App configuration was not loaded")
	}
}

// TestLoadBroadcastContentEnabled: BROADCAST_CONTENT_ENABLED defaults to
// true, and "false" or any value that is not a true value switches broadcast
// channel content off (issue #851).
func TestLoadBroadcastContentEnabled(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "default is true", env: map[string]string{}, want: true},
		{name: "false switches it off", env: map[string]string{"BROADCAST_CONTENT_ENABLED": "false"}, want: false},
		{name: "true keeps it on", env: map[string]string{"BROADCAST_CONTENT_ENABLED": "true"}, want: true},
		{name: "empty is the default", env: map[string]string{"BROADCAST_CONTENT_ENABLED": ""}, want: true},
		{name: "an unrecognised value switches it off", env: map[string]string{"BROADCAST_CONTENT_ENABLED": "off"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.BroadcastContentEnabled != tc.want {
				t.Errorf("BroadcastContentEnabled = %v, want %v", cfg.BroadcastContentEnabled, tc.want)
			}
		})
	}
}

// TestLoadEnableAccessQR pins the web QR login (#901) off unless the flag is
// set, so a deployment that never heard of it does not offer it.
func TestLoadEnableAccessQR(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    bool
		appName string
	}{
		{name: "default is off", env: map[string]string{}, want: false},
		{name: "true turns it on", env: map[string]string{"ENABLE_ACCESS_QR_ENABLED": "true"}, want: true},
		{name: "false keeps it off", env: map[string]string{"ENABLE_ACCESS_QR_ENABLED": "false"}, want: false},
		{name: "app name is trimmed", env: map[string]string{"TELEGRAM_APP_NAME": "  Example App "}, appName: "Example App"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.EnableAccessQREnabled != tc.want {
				t.Errorf("EnableAccessQREnabled = %v, want %v", cfg.EnableAccessQREnabled, tc.want)
			}
			if cfg.TelegramAppName != tc.appName {
				t.Errorf("TelegramAppName = %q, want %q", cfg.TelegramAppName, tc.appName)
			}
		})
	}
}

func TestLoadToolFilter(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{
			name: "default is all",
			env:  map[string]string{},
			want: "all",
		},
		{
			name: "read-only accepted",
			env:  map[string]string{"MCP_TOOL_FILTER": "read-only"},
			want: "read-only",
		},
		{
			name: "all explicit",
			env:  map[string]string{"MCP_TOOL_FILTER": "all"},
			want: "all",
		},
		{
			name:    "invalid value rejected",
			env:     map[string]string{"MCP_TOOL_FILTER": "write-only"},
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), "MCP_TOOL_FILTER") {
					t.Errorf("error should mention MCP_TOOL_FILTER, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.ToolFilter != tc.want {
				t.Errorf("ToolFilter = %q, want %q", cfg.ToolFilter, tc.want)
			}
		})
	}
}

// TestLoad_RejectsRootMCPPath confirms MCP_PATH that trims to the empty
// string under strings.Trim(v, "/") — "/" or "//" — or that lacks a leading
// slash ("mcp") makes Load return an error naming MCP_PATH: a root path would
// shadow the landing page and the root MCP alias, and a relative one
// panics chi's Mount at startup. Unset, "/mcp" and "/v1/mcp" behave exactly
// as before.
func TestLoad_RejectsRootMCPPath(t *testing.T) {
	tests := []struct {
		name    string
		env     string // empty exercises the default (envOr treats "" as unset)
		want    string
		wantErr bool
	}{
		{name: "unset defaults to /mcp", env: "", want: "/mcp"},
		{name: "/mcp accepted", env: "/mcp", want: "/mcp"},
		{name: "mcp (no leading slash) rejected", env: "mcp", wantErr: true},
		{name: "v1/mcp (no leading slash) rejected", env: "v1/mcp", wantErr: true},
		{name: "/v1/mcp accepted", env: "/v1/mcp", want: "/v1/mcp"},
		{name: "root / rejected", env: "/", wantErr: true},
		{name: "root // rejected", env: "//", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Always set, so an MCP_PATH exported in the ambient environment
			// cannot leak into the "unset" case.
			t.Setenv("MCP_PATH", tc.env)
			cfg, err := Load()
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), "MCP_PATH") {
					t.Errorf("error should mention MCP_PATH, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.MCPPath != tc.want {
				t.Errorf("MCPPath = %q, want %q", cfg.MCPPath, tc.want)
			}
		})
	}
}

// TestLoadAgentProfileOwnerRequired covers a Codex finding on #307:
// AGENT_PROFILE_OWNER_TG_ID is documented as required whenever
// AGENT_PROFILE_PATH is set, but a missing or malformed value silently
// defaulted to 0 with no validation, so the profile loaded successfully
// while GET /recruiters/{peer} returned 403 for every account (owner id
// zero is explicitly forbidden there) — a seemingly enabled endpoint left
// permanently unusable with no loud failure anywhere.
func TestLoadAgentProfileOwnerRequired(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{
			name:    "profile path set without owner id fails",
			env:     map[string]string{"AGENT_PROFILE_PATH": "/tmp/profile.yaml"},
			wantErr: true,
		},
		{
			name:    "profile path set with zero owner id fails",
			env:     map[string]string{"AGENT_PROFILE_PATH": "/tmp/profile.yaml", "AGENT_PROFILE_OWNER_TG_ID": "0"},
			wantErr: true,
		},
		{
			name:    "profile path set with negative owner id fails",
			env:     map[string]string{"AGENT_PROFILE_PATH": "/tmp/profile.yaml", "AGENT_PROFILE_OWNER_TG_ID": "-5"},
			wantErr: true,
		},
		{
			name:    "profile path set with positive owner id succeeds",
			env:     map[string]string{"AGENT_PROFILE_PATH": "/tmp/profile.yaml", "AGENT_PROFILE_OWNER_TG_ID": "12345"},
			wantErr: false,
		},
		{
			name:    "owner id set without profile path is ignored",
			env:     map[string]string{"AGENT_PROFILE_OWNER_TG_ID": "12345"},
			wantErr: false,
		},
		{
			name:    "neither set succeeds",
			env:     map[string]string{},
			wantErr: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), "AGENT_PROFILE_OWNER_TG_ID") {
					t.Errorf("error should mention AGENT_PROFILE_OWNER_TG_ID, got: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
		})
	}
}

// TestLoadNonPositiveBulkMediaByteCapFallsBack pins that a non-positive
// BULK_MEDIA_BYTE_CAP (which would make fetch_media=true silently skip every
// item, since it has no "0 = unlimited" meaning) falls back to the 8 MiB
// default rather than being used as-is.
func TestLoadNonPositiveBulkMediaByteCapFallsBack(t *testing.T) {
	for _, val := range []string{"0", "-1"} {
		t.Run(val, func(t *testing.T) {
			t.Setenv("BULK_MEDIA_BYTE_CAP", val)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.BulkMediaByteCap != 8388608 {
				t.Errorf("BulkMediaByteCap = %d, want the 8388608 default for %q", cfg.BulkMediaByteCap, val)
			}
		})
	}
}

func TestLoginBotUsernameFromEnv(t *testing.T) {
	cases := []struct{ name, env, want string }{
		{"unset", "", ""},
		{"valid", "mctl_login_bot", "mctl_login_bot"},
		{"at prefix", "@MctlBot", "MctlBot"},
		{"too short", "bot", ""},
		{"no bot suffix", "mctl_login", ""},
		{"bad chars", "mctl-login-bot", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("TELEGRAM_LOGIN_BOT_USERNAME", c.env)
			if got := loginBotUsernameFromEnv(); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestLoadAgentTurnAndUnclaimedSettings(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentTurnQuiet != 0 || cfg.AgentTurnMaxWait != 15*time.Second || cfg.AgentTurnMaxMsgs != 10 ||
		cfg.AgentTurnMaxBytes != 16384 || cfg.AgentUnclaimedRouteAfter != 5*time.Minute {
		t.Errorf("defaults = %v %v %v %v %v", cfg.AgentTurnQuiet, cfg.AgentTurnMaxWait,
			cfg.AgentTurnMaxMsgs, cfg.AgentTurnMaxBytes, cfg.AgentUnclaimedRouteAfter)
	}
	for name, env := range map[string]map[string]string{
		"max wait not below unclaimed": {"AGENT_TURN_QUIET": "3s", "AGENT_TURN_MAX_WAIT": "5m"},
		"zero max msgs":                {"AGENT_TURN_QUIET": "3s", "AGENT_TURN_MAX_MSGS": "0"},
		"zero max bytes":               {"AGENT_TURN_QUIET": "3s", "AGENT_TURN_MAX_BYTES": "0"},
		"negative quiet":               {"AGENT_TURN_QUIET": "-1s"},
		"routing without threshold":    {"EVENTS_OPERATOR_ROUTING": "true", "AGENT_UNCLAIMED_ROUTE_AFTER": "0s"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("Load() accepted an invalid combination")
			}
		})
	}
	t.Run("valid override", func(t *testing.T) {
		t.Setenv("AGENT_TURN_QUIET", "3s")
		cfg, err := Load()
		if err != nil || cfg.AgentTurnQuiet != 3*time.Second {
			t.Fatalf("cfg=%v err=%v", cfg.AgentTurnQuiet, err)
		}
	})
}

func TestLoadManagedRuntime(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ManagedRuntimeEnabled || cfg.ManagedRuntimeMaxAccounts != 1 || cfg.ManagedMaxInflightPerAccount != 1 {
		t.Fatalf("defaults = %v %d %d", cfg.ManagedRuntimeEnabled, cfg.ManagedRuntimeMaxAccounts, cfg.ManagedMaxInflightPerAccount)
	}
	t.Setenv("MANAGED_RUNTIME_ENABLED", "true")
	// On, the runtime needs its own signing key (#1351); the refusal itself
	// is covered by TestLoadManagedRuntime_DedicatedKey.
	t.Setenv("AUTH_MODE", "local-jwt")
	t.Setenv("OAUTH_JWT_SIGNING_KEY", "managed-runtime-test-signing-key-0123456789")
	t.Setenv("MANAGED_RUNTIME_MAX_ACCOUNTS", "0")
	if cfg, err = Load(); err != nil || !cfg.ManagedRuntimeEnabled || cfg.ManagedRuntimeMaxAccounts != 0 {
		t.Fatalf("set = %+v, %v", cfg, err)
	}
	t.Setenv("MANAGED_RUNTIME_MAX_ACCOUNTS", "-1")
	if _, err := Load(); err == nil {
		t.Fatal("negative MANAGED_RUNTIME_MAX_ACCOUNTS must fail")
	}
	t.Setenv("MANAGED_RUNTIME_MAX_ACCOUNTS", "1")
	t.Setenv("MANAGED_MAX_INFLIGHT_PER_ACCOUNT", "0")
	if _, err := Load(); err == nil {
		t.Fatal("MANAGED_MAX_INFLIGHT_PER_ACCOUNT=0 must fail")
	}
}

func TestLoadManagedBudget(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ManagedMaxJobCostUSD != 0.50 || cfg.ManagedBudgetUSDPerAccountDay != 1.00 ||
		cfg.ManagedBudgetUSDPerAccountMonth != 15.00 || cfg.ManagedBudgetUSDGlobalDay != 20.00 {
		t.Fatalf("defaults = %v %v %v %v", cfg.ManagedMaxJobCostUSD, cfg.ManagedBudgetUSDPerAccountDay,
			cfg.ManagedBudgetUSDPerAccountMonth, cfg.ManagedBudgetUSDGlobalDay)
	}
	t.Setenv("MANAGED_BUDGET_USD_GLOBAL_DAY", "42.5")
	if cfg, err = Load(); err != nil || cfg.ManagedBudgetUSDGlobalDay != 42.5 {
		t.Fatalf("set = %v, %v", cfg.ManagedBudgetUSDGlobalDay, err)
	}
	for name, val := range map[string]string{
		"MANAGED_MAX_JOB_COST_USD":             "0",
		"MANAGED_BUDGET_USD_PER_ACCOUNT_DAY":   "-1",
		"MANAGED_BUDGET_USD_PER_ACCOUNT_MONTH": "0",
		"MANAGED_BUDGET_USD_GLOBAL_DAY":        "0",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, val)
			if _, err := Load(); err == nil {
				t.Fatalf("%s=%s must fail", name, val)
			}
		})
	}
	t.Run("per_job_above_cap", func(t *testing.T) {
		t.Setenv("MANAGED_MAX_JOB_COST_USD", "2")
		if _, err := Load(); err == nil {
			t.Fatal("a per-job cost above the account day cap must fail")
		}
	})
}

func TestLoad_ManagedClaimNotAfter(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ManagedClaimNotAfter.IsZero() {
		t.Fatalf("unset = %v, want zero", cfg.ManagedClaimNotAfter)
	}
	t.Setenv("MANAGED_CLAIM_NOT_AFTER", "2030-06-15T03:00:00+03:00")
	if cfg, err = Load(); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2030, 6, 15, 0, 0, 0, 0, time.UTC); !cfg.ManagedClaimNotAfter.Equal(want) {
		t.Fatalf("parsed = %v, want %v", cfg.ManagedClaimNotAfter, want)
	}
	// A cutoff that cannot be read must stop the server, not silently mean "none".
	t.Setenv("MANAGED_CLAIM_NOT_AFTER", "2030-06-15")
	if _, err := Load(); err == nil {
		t.Fatal("a malformed cutoff must fail")
	}
}

func TestLoadAgentLeadRetentionDefaultsTo90Days(t *testing.T) {
	t.Setenv("AGENT_LEAD_RETENTION_DAYS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.AgentLeadRetentionDays != 90 {
		t.Fatalf("AGENT_LEAD_RETENTION_DAYS default = %d, want 90", cfg.AgentLeadRetentionDays)
	}
}

func TestLoadWorkspaceProfileFailsClosed(t *testing.T) {
	t.Setenv("MCP_TOOL_FILTER", TelegramWorkspaceReadOnly)
	t.Setenv("MCP_APPS_ENABLED", "true")
	t.Setenv("ALLOW_SEND", "false")
	t.Setenv("AUTH_REQUIRED", "true")
	t.Setenv("AUTH_MODE", "local-jwt")
	t.Setenv("OAUTH_JWT_SIGNING_KEY", "synthetic-config-test-key")
	t.Setenv("OAUTH_JWT_AUDIENCE", "synthetic-workspace")
	t.Setenv("OAUTH_JWT_AUDIENCE_REQUIRED", "true")
	t.Setenv("TG_LOGIN_CLIENTS", "8511")
	t.Setenv("AUTO_APPROVE_CLIENTS", "false")

	if _, err := Load(); err != nil {
		t.Fatalf("isolated profile config: %v", err)
	}
	for key, bad := range map[string]string{
		"ALLOW_SEND":                  "true",
		"AUTH_REQUIRED":               "false",
		"MCP_APPS_ENABLED":            "false",
		"OAUTH_JWT_AUDIENCE_REQUIRED": "false",
		"TG_LOGIN_CLIENTS":            "8511,8512",
		"AUTO_APPROVE_CLIENTS":        "true",
		"TG_LOGIN_ADMINS":             "8512",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, bad)
			if _, err := Load(); err == nil {
				t.Fatal("unsafe config accepted")
			}
		})
	}
}

func TestLoadAppsPilot(t *testing.T) {
	t.Setenv("MCP_APPS_PILOT", "true")
	t.Setenv("MCP_APPS_ENABLED", "false")
	t.Setenv("AUTH_REQUIRED", "true")
	t.Setenv("AUTH_MODE", "local-jwt")
	t.Setenv("CANARY_TELEGRAM_IDS", "8511")
	c, err := Load()
	if err != nil || !c.AppsPilot {
		t.Fatalf("load Workspace pilot: %v", err)
	}
	for _, tc := range []struct{ variable, value string }{
		{"MCP_APPS_ENABLED", "true"},
		{"AUTH_REQUIRED", "false"},
		{"CANARY_TELEGRAM_IDS", ""},
	} {
		t.Run(tc.variable, func(t *testing.T) {
			t.Setenv(tc.variable, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("unsafe pilot configuration was accepted")
			}
		})
	}
}

func TestLoadNoIndex(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		want   bool
	}{
		{"default", nil, false},
		{"env preview", map[string]string{"ENV": "preview"}, true},
		{"app_env preview", map[string]string{"APP_ENV": "preview"}, true},
		{"env production", map[string]string{"ENV": "production", "APP_ENV": "production"}, false},
		{"explicit noindex true", map[string]string{"NOINDEX": "true"}, true},
		{"explicit noindex false overrides preview", map[string]string{"ENV": "preview", "NOINDEX": "false"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range []string{"ENV", "APP_ENV", "NOINDEX"} {
				t.Setenv(k, "")
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			c, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if c.NoIndex != tc.want {
				t.Errorf("NoIndex = %v, want %v", c.NoIndex, tc.want)
			}
		})
	}
}
