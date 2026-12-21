// Package ui holds the shared visual chrome (design tokens, topbar, footer,
// theme scripts) for every human-facing mctl-telegram page, so the look is
// defined once instead of copy-pasted per page. It lives in its own package
// because both internal/web and internal/oauth render pages and web
// deliberately avoids importing oauth.
//
// The look follows the shared public site shell of mctl.ai (mctl-design):
// one mx-head shared by every MCTL site, one mx-sub row with this service's
// own sections (ui_sections), and one mx-foot. The layout boxes
// (container, hero, section, card grid, reading column) are the shared
// .mctl-site-* classes from @mctlhq/css site.css.
//
// Page markup: the header and footer sit directly in <body>, and the page
// content sits in <main class="mctl-site-container ...">. Long-form pages
// put their content in .mctl-site-prose (the 720px reading width).
//
// Two tiers are provided:
//   - "full"  — content pages (landing, docs, security, privacy). Loads
//     ui.mctl.ai/<version>/{mctl,global,site}.css + Google Fonts as progressive
//     enhancement. The theme follows the system, live; there is no switch.
//     The theme and menu scripts are same-origin files (see assets.go), so
//     the page CSP needs no 'unsafe-inline' for scripts. Also carries the
//     self-hosted Umami page-view counter (AnalyticsScript).
//     The mobile nav menu is CSS-only and works without JS.
//   - "lite"  — sign-in, OAuth and manage pages served under a strict CSP
//     (default-src 'none'; style-src 'unsafe-inline'; font-src 'self';
//     img-src https://ui.mctl.ai). No external CSS/JS: the same header, footer,
//     palette and layout from inlined copies of the shared sheets, with the
//     fonts served by this origin (the theme follows the system through a
//     media query). The tab icon is the only CDN fetch (favicon-telegram.svg).
package ui

import (
	_ "embed"
	"html/template"
	"strconv"
	"strings"
	"sync/atomic"
)

//go:embed assets/tokens.css
var tokensCSS string

//go:embed assets/components.css
var componentsCSS string

// siteCSS mirrors ui.mctl.ai/<DesignVersion>/site.css verbatim (its first line
// names the version). It is the only layout source on the strict-CSP pages and
// the fallback on content pages when the CDN is unreachable; there the CDN
// copy is linked after it and wins.
//
//go:embed assets/site.css
var siteCSS string

// ecosystemCSS mirrors ui.mctl.ai/<PublicKitVersion>/ecosystem.css verbatim for
// the strict-CSP pages; content pages link the CDN copy.
//
//go:embed assets/ecosystem.css
var ecosystemCSS string

// onestCSS declares the two faces ecosystem.css expects its host to provide.
// Content pages get them from Google Fonts.
const onestCSS = `
  @font-face {
    font-family: 'Onest'; font-weight: 100 900; font-display: swap;
    src: url('./onest-cyrillic-wght-normal.woff2') format('woff2');
    unicode-range: U+0301,U+0400-045F,U+0490-0491,U+04B0-04B1,U+2116;
  }
  @font-face {
    font-family: 'Onest'; font-weight: 100 900; font-display: swap;
    src: url('./onest-latin-wght-normal.woff2') format('woff2');
    unicode-range: U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD;
  }
  @font-face {
    font-family: 'JetBrains Mono'; font-weight: 100 800; font-display: swap;
    src: url('./jetbrains-mono-latin-wght-normal.woff2') format('woff2');
  }
`

//go:embed assets/prepaint.js
var prepaintJS string

//go:embed assets/toggle.js
var toggleJS string

// Data is the common template data every page provides for the shared chrome.
// Pages embed it anonymously in their own data struct so page-specific fields
// (e.g. MCPURL) sit alongside these.
type Data struct {
	Title         string // <title> text
	Description   string // social-share / meta description; falls back to a default when empty
	NavActive     string // "docs" | "platforms" | "assistants" | "examples" | "demo" | "manage" highlight a header link; "home" | "security" | "privacy" | "terms" | "" highlight none (those pages are linked from the footer and the landing hero)
	PublicBaseURL string // shown in the footer, and used as the og:image origin
	ShowManage    bool   // set true only when /telegram/connect/manage is mounted (local-jwt auth mode)
	CanonicalPath string // when set, emits <link rel="canonical"> at PublicBaseURL+CanonicalPath; og:url is the same URL, or the site root when unset
	NoIndex       bool   // when set, emits <meta name="robots" content="noindex, follow">
}

// FaviconLink is the shared tab icon pointing at the design-CDN terracotta T
// badge. Content pages and strict-CSP OAuth heads both concatenate this so the
// URL lives in one place. Those CSP pages must allow https://ui.mctl.ai on img-src.
const FaviconLink = `<link rel="icon" type="image/svg+xml" href="https://ui.mctl.ai/brand/favicon-telegram.svg?v=9dc770313d10">`

// AnalyticsScript is the self-hosted Umami tracker (stats.mctl.ai). It belongs
// to the full chrome only, i.e. public content pages, which send no CSP. The
// lite chrome used by OAuth, connect and manage pages must never carry it:
// those pages show codes, tokens and account data, and their strict CSP
// (default-src 'none') would block it anyway. data-domains keeps preview and
// local runs out of the numbers; the website ID is public by design.
const AnalyticsScript = `<script defer src="https://stats.mctl.ai/insights.js" data-website-id="d4fa9d69-8b07-4d27-98e6-0b611eeaa707" data-domains="tg.mctl.ai"></script>`

// DesignVersion is the published @mctlhq/css version every full-chrome page
// loads. mctl.css, global.css and site.css are pinned together as a set;
// tokens.css mirrors the same version's values and site.css is mirrored
// verbatim, for the strict-CSP pages and as a fallback when the CDN is
// unreachable.
const DesignVersion = "0.23.0"

// PublicKitVersion is the shared public-site sheet (ecosystem.css), independent
// of the dashboard sheets above. Refresh assets/ecosystem.css with it.
const PublicKitVersion = "0.26.0"

// Shared template defines. CSS/JS are concatenated in as literal template text
// (they contain no {{ }} actions), so there is no escaping concern.
var defs = `
{{define "ui_head"}}<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
{{if or .NoIndex siteNoIndex}}<meta name="robots" content="noindex, follow">
{{else}}<meta name="robots" content="max-image-preview:large, max-snippet:-1, max-video-preview:-1">
{{end}}<title>{{.Title}}</title>
<meta name="description" content="{{if .Description}}{{.Description}}{{else}}Connect Telegram to Claude, ChatGPT, and AI agents via MCP. Search chat history, summarize unread channels, and draft replies safely.{{end}}">
{{if .CanonicalPath}}<link rel="canonical" href="{{.PublicBaseURL}}{{.CanonicalPath}}">
{{end}}` + FaviconLink + `
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<meta property="og:type" content="website">
<meta property="og:site_name" content="MCTL Assistant">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{if .Description}}{{.Description}}{{else}}Connect Telegram to Claude, ChatGPT, and AI agents via MCP. Search chat history, summarize unread channels, and draft replies safely.{{end}}">
<meta property="og:url" content="{{.PublicBaseURL}}{{if .CanonicalPath}}{{.CanonicalPath}}{{else}}/{{end}}">
<meta property="og:image" content="{{.PublicBaseURL}}/og.png?v=3">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:type" content="image/png">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{if .Description}}{{.Description}}{{else}}Connect Telegram to Claude, ChatGPT, and AI agents via MCP. Search chat history, summarize unread channels, and draft replies safely.{{end}}">
<meta name="twitter:image" content="{{.PublicBaseURL}}/og.png?v=3">
{{if eq .CanonicalPath "/"}}<script type="application/ld+json">
{
  "@context": "https://schema.org",
  "@type": "SoftwareApplication",
  "name": "MCTL Assistant",
  "applicationCategory": "DeveloperApplication",
  "operatingSystem": "Cloud",
  "url": "{{.PublicBaseURL}}",
  "description": "Connect Telegram to Claude, ChatGPT, or any AI assistant via MCP",
  "provider": {
    "@type": "Organization",
    "@id": "https://mctl.ai/#organization",
    "name": "MCTL",
    "url": "https://mctl.ai"
  }
}
</script>{{else}}<script type="application/ld+json">
{
  "@context": "https://schema.org",
  "@type": "WebPage",
  "name": "{{.Title}}",
  {{if .CanonicalPath}}"url": "{{.PublicBaseURL}}{{.CanonicalPath}}",
  {{end}}  "description": "{{if .Description}}{{.Description}}{{else}}Connect Telegram to Claude, ChatGPT, or any AI assistant via MCP{{end}}",
  "isPartOf": {
    "@type": "WebSite",
    "name": "MCTL Assistant",
    "url": "{{.PublicBaseURL}}"
  }
}
</script>{{end}}
<style>` + tokensCSS + siteCSS + `</style>
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Onest:wght@300;400;500;600;700;800&family=Instrument+Serif:ital@0;1&family=JetBrains+Mono:wght@400;500;600;700&display=swap" rel="stylesheet">
<link rel="stylesheet" href="https://ui.mctl.ai/` + DesignVersion + `/mctl.css">
<link rel="stylesheet" href="https://ui.mctl.ai/` + DesignVersion + `/global.css">
<link rel="stylesheet" href="https://ui.mctl.ai/` + DesignVersion + `/site.css">
<link rel="stylesheet" href="https://ui.mctl.ai/` + PublicKitVersion + `/ecosystem.css">
<script src="{{asset "prepaint.js"}}"></script>
` + AnalyticsScript + `
<style>` + componentsCSS + `</style>{{end}}

{{define "ui_topbar"}}` + topbarHTML + `
{{template "ui_sections" .}}{{end}}

{{define "ui_sections"}}<div class="mx-sub">
  <nav class="mx-sub-bar" aria-label="Telegram">
    <a class="mx-sub-name" href="/">Telegram</a>
    <div class="mx-sub-links">
      <a href="/docs"{{if eq .NavActive "docs"}} aria-current="page"{{end}}>Docs</a>
      <a href="/platforms"{{if eq .NavActive "platforms"}} aria-current="page"{{end}}>Platforms</a>
      {{if assistantsMounted}}<a href="/assistants"{{if eq .NavActive "assistants"}} aria-current="page"{{end}}>Assistants</a>{{end}}
      <a href="/examples"{{if eq .NavActive "examples"}} aria-current="page"{{end}}>Examples</a>
      <a href="/demo"{{if eq .NavActive "demo"}} aria-current="page"{{end}}>Demo</a>
      {{if .ShowManage}}<a href="/telegram/connect/manage"{{if eq .NavActive "manage"}} aria-current="page"{{end}}>Manage</a>{{end}}
    </div>
  </nav>
</div>{{end}}

{{define "ui_footer"}}` + footerHTML + `{{end}}

{{define "ui_script"}}<script defer src="{{asset "toggle.js"}}"></script>{{end}}

{{define "ui_head_lite"}}<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
` + FaviconLink + `
<style>` + TokensCSS + ComponentsCSS + `</style>{{end}}

{{define "ui_topbar_lite"}}` + topbarLiteHTML + `{{end}}

{{define "ui_footer_lite"}}` + footerLiteHTML + `{{end}}

{{define "ui_topbar_manage"}}{{with manageChrome}}{{template "ui_topbar" .}}{{end}}{{end}}
`

// topbarHTML is the bar shared by every MCTL site and footerHTML this service's
// one footer. The Apps menu is a native popover, so neither needs a script.
const topbarHTML = `<header class="mx-head">
  <div class="mx-bar" id="mx-bar">
    <a class="mx-logo" href="https://mctl.ai/" aria-label="MCTL home"><span>M</span>CTL</a>
    <nav class="mx-links" aria-label="MCTL">
      <button type="button" popovertarget="mx-apps" class="mx-wide">Apps <svg width="16" height="16" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg></button>
      <a class="mx-fallback" href="#mx-apps">Menu</a>
      <div id="mx-apps" class="mx-picker" popover="auto">
        <a class="mx-fallback" href="#mx-bar">Close menu</a>
        <a href="https://tg.mctl.ai/" aria-current="true">Telegram</a>
<a href="https://alice.mctl.ai/en/">Alice</a>
<a href="https://jf.mctl.ai/">Job Feed</a>
<a href="https://academy.mctl.ai/">Academy</a>
      </div>
    </nav>
    <button type="button" popovertarget="mx-apps" class="mx-menu" aria-label="MCTL menu"><svg width="22" height="22" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7h18M3 12h18M3 17h18"/></svg></button>
  </div>
</header>`

const footerHTML = `<footer class="mx-foot">
  <nav aria-label="Telegram footer">
    <a href="https://github.com/mctlhq/mctl-telegram">GitHub</a>
    <a href="mailto:support@mctl.ai">Support</a>
    <a href="/privacy">Privacy</a>
    <a href="/terms">Terms</a>
    <a href="/security">Security</a>
    <a href="/limits">Usage limits</a>
  </nav>
  <div class="mx-legal">
    <p>Unofficial Telegram connector by MCTL. Not affiliated with Telegram, Anthropic or OpenAI.</p>
  </div>
</footer>`

// topbarLiteHTML is the header of the sign-in steps: the shared bar and the
// service's name, without the section links that would lead out of the flow.
const topbarLiteHTML = topbarHTML + `
<div class="mx-sub">
  <nav class="mx-sub-bar" aria-label="Telegram">
    <a class="mx-sub-name" href="/">Telegram</a>
  </nav>
</div>`

// footerLiteHTML links the contact form instead of the support address.
// Cloudflare rewrites mailto links and restores them with a script, which the
// strict CSP blocks, leaving a link to a 404.
var footerLiteHTML = strings.Replace(footerHTML, "mailto:support@mctl.ai", "https://mctl.ai/contact/", 1)

// Exported building blocks for strict-CSP pages (OAuth flow) that compose their
// HTML as plain strings under a CSP that forbids external CSS/JS. TokensCSS +
// ComponentsCSS go inside one <style>; ComponentsCSS carries the site.css and
// ecosystem.css mirrors first, so the .mctl-site-* and .mx-* classes work there
// too. The page sets class="mx-site" on <html>.
// TopbarLite/FooterLite are the markup; the page puts them directly in <body>
// around <div class="mctl-site-container"><main class="auth-main">...</main></div>.
// The theme follows the system through the tokens' media query (no script).
var (
	TokensCSS     = tokensCSS
	ComponentsCSS = siteCSS + withFontURLs(onestCSS+ecosystemCSS) + componentsCSS
	TopbarLite    = topbarLiteHTML
	FooterLite    = footerLiteHTML
)

// AuthCSS styles the sign-in card, step indicator and form fields on top of
// TokensCSS + ComponentsCSS. The card, buttons and address row are the shared
// .mx-card, .mx-button and .mx-endpoint; only what is particular to these pages
// is set here. The step indicator is .flow-steps (not the shared numbered
// ol.steps) to avoid clashing with the component CSS inlined alongside it.
const AuthCSS = `
  /* Doubled :root: tokens.css sets these on :root:not([data-theme]). */
  :root:root.mx-site {
    --surface-card: var(--mx-card);
    --accent: var(--mx-mark);
    --accent-fg: var(--mx-paper);
    --accent-text: var(--mx-accent);
  }
  body { min-height: 100dvh; display: flex; flex-direction: column; }
  body > .mctl-site-container { flex: 1 0 auto; }
  .auth-main { max-width: 36rem; margin: clamp(1.5rem, 4vw, 3.5rem) 0; }
  .card h1 { margin: 0 0 1rem; font: 400 clamp(1.5rem, 2.4vw, 2rem)/1.2 var(--mx-display); letter-spacing: -.045em; }
  .card h2 { margin: 2rem 0 .5rem; padding: 0; border: 0; font: 400 1.25rem/1.3 var(--mx-display); letter-spacing: -.03em; }
  .card h3 { margin: 1.5rem 0 .5rem; font: 500 1.0625rem/1.4 var(--mx-display); letter-spacing: -.025em; }
  .card p { margin: 8px 0; }
  .card .mx-button { margin-top: 1rem; white-space: normal; }
  .card .mx-endpoint .mx-button { margin-top: 0; }
  .card .btn-danger { border-color: var(--danger); background: var(--danger); }
  input[type="text"], input[type="tel"], input[type="password"] {
    width: 100%; min-height: 44px; box-sizing: border-box; margin-top: 6px; padding: 10px 12px;
    font-family: var(--font-mono); font-size: 16px;
    background: var(--surface-card); color: var(--text);
    border: 1px solid var(--border-strong); border-radius: 6px;
  }
  .mx-endpoint input[type="text"] {
    flex: 1; min-width: 0; min-height: 36px; margin: 0; padding: 0; border: 0; background: none;
    font-size: .875rem; text-overflow: ellipsis;
  }
  .mx-endpoint:focus-within { border-color: var(--border-strong); }
  label { display: block; margin-top: 14px; font-size: 14px; color: var(--text-dim); }
  .flow-steps { display: flex; list-style: none; padding: 0; margin: 0 0 26px; gap: 0; }
  .flow-steps li { flex: 1; text-align: center; font: 500 .75rem/1.5 var(--mx-mono); text-transform: uppercase; letter-spacing: .06em; padding: 10px 4px; border-bottom: 2px solid var(--border); color: var(--text-dim); }
  .flow-steps li.active { border-bottom-color: var(--accent); color: var(--accent-text); font-weight: 600; }
  .error { background: var(--status-bad-soft); border: 1px solid color-mix(in srgb, var(--danger) 45%, transparent); border-radius: 6px; padding: 10px 12px; font-size: 14px; color: var(--status-bad-text); margin: 12px 0; }
  .meta { font-size: 14px; color: var(--text-dim); margin-top: 18px; }
  .url { font-family: var(--font-mono); font-size: 13px; word-break: break-all; color: var(--text); }
`

// assistantsMounted records whether the server mounted /assistants (it only
// does with AGENT_ENABLED), so the header and footer link to it only where it
// exists. It is set once at startup, before any page renders, and read at
// render time, so every page picks it up without each handler carrying it.
var assistantsMounted atomic.Bool

// SetAssistantsMounted tells the shared chrome whether /assistants is served.
func SetAssistantsMounted(on bool) { assistantsMounted.Store(on) }

// siteNoIndex marks every shared-chrome page non-indexable when the whole
// deployment (e.g. a preview tier) must stay out of search engines.
var siteNoIndex atomic.Bool

// SetSiteNoIndex tells the shared chrome to emit <meta name="robots" content="noindex, follow">
// on all content pages regardless of per-page Data.NoIndex.
func SetSiteNoIndex(on bool) { siteNoIndex.Store(on) }

// base carries the shared defines; pages clone it and add their own body.
var base = template.Must(template.New("ui").Funcs(template.FuncMap{
	"assistantsMounted": assistantsMounted.Load,
	"siteNoIndex":       siteNoIndex.Load,
	"fmtCount":          FormatCount,
	"fmtCompact":        FormatCompact,
	"asset":             AssetURL,
	"manageChrome":      func() Data { return Data{ShowManage: true, NavActive: "manage"} },
}).Parse(defs))

// FormatCount renders an integer with comma thousands separators ("57,339").
// Pages use it through the fmtCount template func; the landing page's
// refresh script applies the same grouping so a refreshed value looks like
// the server-rendered one.
func FormatCount(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) > 3 {
		var b strings.Builder
		head := len(s) % 3
		if head > 0 {
			b.WriteString(s[:head])
		}
		for i := head; i < len(s); i += 3 {
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			b.WriteString(s[i : i+3])
		}
		s = b.String()
	}
	if neg {
		return "-" + s
	}
	return s
}

// FormatCompact renders a count of a thousand or more as full thousands,
// rounded down ("176662" is "176k"), and a smaller one as is. The landing
// page's refresh script does the same for the value it rewrites.
func FormatCompact(n int64) string {
	if n >= 1000 {
		return strconv.FormatInt(n/1000, 10) + "k"
	}
	return strconv.FormatInt(n, 10)
}

// New returns a template named name whose body is page and which can reference
// the shared {{template "ui_*"}} defines. Execute it with ExecuteTemplate(w, name, data).
func New(name, page string) *template.Template {
	return template.Must(template.Must(base.Clone()).New(name).Parse(page))
}
