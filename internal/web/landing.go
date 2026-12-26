// Package web serves the human-facing landing page that explains how
// to connect MCTL to Claude, ChatGPT, and other MCP clients.
package web

import (
	_ "embed"
	"net/http"
	"net/url"
	"strings"

	"github.com/mctlhq/mctl-telegram/internal/ui"
)

//go:embed landing.html
var landingHTML string

//go:embed favicon.svg
var faviconSVG []byte

//go:embed favicon.ico
var faviconICO []byte

//go:embed apple-touch-icon.png
var appleTouchIconPNG []byte

// ogPNG is the 1200x630 share card drawn by mctl-design
// (scripts/build-brand-images.mjs, together with the icons above). It says
// MCTL Assistant and "unofficial client": Telegram API ToS 2.3 keeps
// "Telegram" out of a third-party app's name and asks that it not look
// official.
//
//go:embed og.png
var ogPNG []byte

// Favicon returns the SVG favicon at /favicon.svg.
func Favicon() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(faviconSVG)
	}
}

// FaviconICO returns the binary multi-resolution .ico favicon at /favicon.ico.
func FaviconICO() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(faviconICO)
	}
}

// AppleTouchIcon returns the 180x180 raster PNG for Apple devices at /apple-touch-icon.png.
func AppleTouchIcon() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(appleTouchIconPNG)
	}
}

// OGImage serves the social-share preview image referenced by the og:image and
// twitter:image meta tags at /og.png. PNG rather than SVG: major crawlers
// (Twitter/X, Facebook, LinkedIn, Slack) do not rasterize SVG for link
// previews, so an SVG og:image renders as a broken image everywhere.
func OGImage() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(ogPNG)
	}
}

var landingTmpl = ui.New("landing", landingHTML)

// landingData is shared by the landing and docs pages: it embeds the shared
// chrome data (Title, NavActive, PublicBaseURL) and adds the deployment URLs
// both templates render.
type landingData struct {
	ui.Data
	MCPURL       string
	WellKnownURL string
	AuthServer   string
	// BotAccessRequested shows the "Allow messages" sign-in hint (docs only)
	// while the telegram:bot_access scope is requested.
	BotAccessRequested bool
	// Stats is the latest public usage snapshot, or nil when none has been
	// sampled yet (or the sampler is disabled). The template renders the
	// stats strip only when it is non-nil; it never shows zeros.
	Stats *StatsSnapshot
	// PartnerURL is the AgentsPodium partner link with campaign tags, or ""
	// when the hosted-agent card is off. The template renders the card only
	// when it is set.
	PartnerURL string
}

// LandingOption adjusts Landing without widening its positional signature.
type LandingOption func(*landingConfig)

type landingConfig struct {
	stats      *StatsCache
	partnerURL string
}

// partnerHosts are the only hosts the hosted-agent card may link to.
var partnerHosts = map[string]bool{"agentspodium.com": true, "www.agentspodium.com": true}

// ValidPartnerURL reports whether raw is an https link on an AgentsPodium host.
func ValidPartnerURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && partnerHosts[u.Hostname()] && u.User == nil
}

// WithPartnerLink turns on the hosted-agent card and points it at raw, with
// campaign tags added (utm_source=mctl, utm_medium=referral,
// utm_campaign=hermes-integration, utm_content=landing) unless raw already
// sets them. A URL that is not https on an AgentsPodium host leaves the card
// off: the card must never link somewhere else by configuration accident.
func WithPartnerLink(raw string) LandingOption {
	return func(c *landingConfig) {
		if !ValidPartnerURL(raw) {
			return
		}
		u, _ := url.Parse(raw)
		q := u.Query()
		for k, v := range map[string]string{"utm_source": "mctl", "utm_medium": "referral", "utm_campaign": "hermes-integration", "utm_content": "landing"} {
			if q.Get(k) == "" {
				q.Set(k, v)
			}
		}
		u.RawQuery = q.Encode()
		c.partnerURL = u.String()
	}
}

// WithStats makes the landing page render the usage strip from cache. A nil
// cache, or one that has not been filled yet, renders the page without it.
func WithStats(cache *StatsCache) LandingOption {
	return func(c *landingConfig) { c.stats = cache }
}

// Landing renders the product landing page at PublicBaseURL/.
// MCPPath is rendered into the page so users see the exact URL
// to paste into a custom connector dialog in Claude or another MCP client.
//
// authServer is the issuer URL used by the OAuth flow. For the Telegram-native
// auth model this is the same as publicBaseURL — mctl-telegram is its own
// authorization server. The legacy "shared-hmac" mode points it at
// https://api.mctl.ai; main.go decides which one to pass in.
//
// showManage gates the "manage" nav/footer link: /telegram/connect/manage is
// only mounted in local-jwt mode, so main.go passes false for shared-hmac
// deployments to avoid a 404.
func Landing(publicBaseURL, mcpPath, authServer string, showManage bool, opts ...LandingOption) http.HandlerFunc {
	var lc landingConfig
	for _, o := range opts {
		o(&lc)
	}
	base := strings.TrimRight(publicBaseURL, "/")
	mcpPath = "/" + strings.TrimLeft(mcpPath, "/")
	if authServer == "" {
		authServer = base
	}
	data := landingData{
		Data: ui.Data{
			Title:         "MCTL — Connect Telegram to Claude, ChatGPT & AI via MCP",
			Description:   "Connect Telegram to Claude, ChatGPT, and AI agents via MCP. Search chat history, summarize unread channels, and draft replies safely.",
			NavActive:     "home",
			PublicBaseURL: base,
			ShowManage:    showManage,
			CanonicalPath: PathLanding,
		},
		MCPURL:       base + mcpPath,
		WellKnownURL: base + "/.well-known/oauth-protected-resource",
		AuthServer:   authServer,
		PartnerURL:   lc.partnerURL,
	}
	if lc.stats == nil {
		return chromePage(landingTmpl, "landing", data)
	}
	// The usage numbers change between requests, so the page data is copied
	// per request with the current snapshot attached; everything else in it
	// is immutable and shared.
	return func(w http.ResponseWriter, r *http.Request) {
		d := data
		if snap, ok := lc.stats.Get(); ok {
			d.Stats = &snap
		}
		chromePage(landingTmpl, "landing", d).ServeHTTP(w, r)
	}
}

// BrowserRedirect wraps an MCP Streamable-HTTP handler so that a plain
// browser navigation to /mcp (Accept: text/html, no JSON-RPC body) is
// bounced to the landing page instead of returning an empty SSE stream.
// MCP clients send Accept: application/json, text/event-stream — those
// fall through to the real handler unchanged.
func BrowserRedirect(next http.Handler, landingPath string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && isBrowserGet(r.Header.Get("Accept")) {
			http.Redirect(w, r, landingPath, http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RootMCP serves the bare origin both to people and to MCP clients that were
// configured with the origin instead of mcpPath ("https://tg.mctl.ai" rather
// than ".../mcp"). Such a client completes OAuth anyway, because discovery
// lives at the origin, and then fails on its first JSON-RPC call; ChatGPT
// reports that as "Authentication succeeded, action discovery failed". POST
// and DELETE, and a GET that asks for an event stream, go to the MCP handler;
// every other GET gets the landing page.
//
// mcp must be the same handler instance that serves mcpPath, so a session
// opened on one path stays valid on the other. The 401 challenge and the
// protected-resource metadata are already path-aware (auth.ResourceMetadata,
// protectedResource in cmd/server), so a client on the origin is told the
// resource is the origin and its token is accepted on both paths.
//
// count, when non-nil, is called once for every request served as MCP, with
// a bounded method (rootMCPMethod) and User-Agent family (UAFamily), so the
// alias's use is measurable (mctl_root_mcp_requests_total). Landing-page
// loads are not counted.
func RootMCP(landing, mcp http.Handler, count func(method, uaFamily string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// HEAD is the landing page too: uptime monitors probe the origin with
		// it, and sending it to the MCP handler answered 401.
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !wantsEventStream(r.Header.Get("Accept")) {
			landing.ServeHTTP(w, r)
			return
		}
		if count != nil {
			count(rootMCPMethod(r.Method), UAFamily(r.UserAgent()))
		}
		mcp.ServeHTTP(w, r)
	})
}

// rootMCPMethod bounds the method label of mctl_root_mcp_requests_total to
// GET, POST, DELETE and other.
func rootMCPMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodPost, http.MethodDelete:
		return m
	}
	return "other"
}

// UA family labels, the closed ua_family set of mctl_root_mcp_requests_total.
const (
	UAFamilyClaude     = "claude"
	UAFamilyChatGPT    = "chatgpt"
	UAFamilyPerplexity = "perplexity"
	UAFamilyCanary     = "canary"
	UAFamilyOther      = "other"
)

// UAFamily maps a User-Agent to a bounded family label. Matching is a
// case-insensitive substring test on tokens the connectors send (Claude-User,
// ChatGPT-User, openai-mcp, Perplexity-User) and on the canary's own
// mctl-telegram-canary/<version>; anything else, including an empty or
// spoofed value, is "other". It is a label for counting, never a trust
// decision.
func UAFamily(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "mctl-telegram-canary"):
		return UAFamilyCanary
	case strings.Contains(u, "claude"), strings.Contains(u, "anthropic"):
		return UAFamilyClaude
	case strings.Contains(u, "chatgpt"), strings.Contains(u, "openai"):
		return UAFamilyChatGPT
	case strings.Contains(u, "perplexity"):
		return UAFamilyPerplexity
	}
	return UAFamilyOther
}

// wantsEventStream reports whether a GET is an MCP client opening its
// Streamable-HTTP SSE stream rather than a page load: it accepts
// text/event-stream and does not ask for HTML.
func wantsEventStream(accept string) bool {
	a := strings.ToLower(accept)
	return strings.Contains(a, "text/event-stream") && !strings.Contains(a, "text/html")
}

func isBrowserGet(accept string) bool {
	if accept == "" {
		return false
	}
	a := strings.ToLower(accept)
	if !strings.Contains(a, "text/html") {
		return false
	}
	// MCP clients announce JSON and SSE explicitly — if either is present,
	// it's a real client and we must not redirect.
	if strings.Contains(a, "application/json") || strings.Contains(a, "text/event-stream") {
		return false
	}
	return true
}
