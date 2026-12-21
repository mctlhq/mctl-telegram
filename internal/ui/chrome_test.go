package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func render(t *testing.T, name, page string, data Data) string {
	t.Helper()
	var b bytes.Buffer
	if err := New(name, page).ExecuteTemplate(&b, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return b.String()
}

func TestFullChrome(t *testing.T) {
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head>` +
		`<body>{{template "ui_topbar" .}}<main class="mctl-site-container"><h1>T</h1></main>{{template "ui_footer" .}}{{template "ui_script" .}}</body></html>`
	// CanonicalPath "/" because the SoftwareApplication block (with the
	// organization id asserted below) is the landing page only.
	out := render(t, "full", page, Data{Title: "T", NavActive: "docs", PublicBaseURL: "https://tg.mctl.ai", CanonicalPath: "/"})

	for _, s := range []string{
		// Shared public-site shell (site.css): full-bleed header and footer,
		// their content in the one container the page content uses.
		`<header class="mx-head">`,
		`class="mx-logo"`,
		`<footer class="mx-foot">`,
		`<a href="/privacy">Privacy</a>`,
		// The pin comes from DesignVersion, so a bump is one edit in chrome.go.
		"ui.mctl.ai/" + DesignVersion + "/mctl.css",
		// global.css and site.css are pinned as a set with mctl.css.
		"ui.mctl.ai/" + DesignVersion + "/global.css",
		"ui.mctl.ai/" + PublicKitVersion + "/ecosystem.css",
		"ui.mctl.ai/" + DesignVersion + "/site.css",
		"family=Onest:wght@300;400;500;600;700;800",
		"Instrument+Serif",
		"JetBrains+Mono",
		"ui.mctl.ai/brand/favicon-telegram.svg",
		"https://tg.mctl.ai",
		`<nav class="mx-sub-bar" aria-label="Telegram">`,
		`<a href="/docs" aria-current="page">Docs</a>`,
		"#e25a3c",
		// Self-hosted Umami page-view counter on public content pages.
		AnalyticsScript,
		// Ecosystem cross-links and Schema.org metadata.
		`class="mx-logo" href="https://mctl.ai/"`,
		`<a href="https://academy.mctl.ai/">Academy</a>`,
		`<a href="https://alice.mctl.ai/en/">Alice</a>`,
		`<a href="https://jf.mctl.ai/">Job Feed</a>`,
		`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`,
		`<link rel="icon" href="/favicon.ico" sizes="any">`,
		"og.png?v=3",
		`type="application/ld+json"`,
		`"https://mctl.ai/#organization"`,
	} {
		if !strings.Contains(out, s) {
			t.Errorf("full page missing %q", s)
		}
	}
	for _, bad := range []string{
		"family=Geist", "'Geist'", "#00e5ff",
		"accent-swatch", "accent-picker", "data-pick",
		// No theme switch: the theme follows the system.
		"data-mx-theme", "mx-switch", "mx-tools", "theme-toggle",
		// The platform and its docs are not advertised in the shared chrome.
		"https://docs.mctl.ai", "https://mctl.ai/platform", "https://mctl.ai/approach",
	} {
		if strings.Contains(out, bad) {
			t.Errorf("full page still has stale chrome %q", bad)
		}
	}
}

func TestStylesheetIsVersionPinned(t *testing.T) {
	// The floating https://ui.mctl.ai/mctl.css has no version in it and a four
	// hour cache, so a token change upstream restyles this page with no commit
	// here and nothing to roll back to. The pinned path is served immutable and
	// mctl-design's CI refuses to edit a published version directory, so an
	// upgrade becomes an edit made here on purpose (mctl-design#78).
	//
	// Asserting the shape, not the exact version: a bump stays a one-line
	// change, while a revert to the floating URL fails here.
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head><body></body></html>`
	out := render(t, "pin", page, Data{Title: "T", PublicBaseURL: "https://tg.mctl.ai"})

	pinned := regexp.MustCompile(`https://ui\.mctl\.ai/\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?/mctl\.css`)
	if !pinned.MatchString(out) {
		t.Error("the design-system stylesheet must be version-pinned")
	}
	if strings.Contains(out, `"https://ui.mctl.ai/mctl.css"`) {
		t.Error("the floating (unversioned) stylesheet URL is back")
	}
	if !strings.Contains(out, `"https://ui.mctl.ai/`+DesignVersion+`/mctl.css"`) {
		t.Errorf("the stylesheet must be pinned to DesignVersion %s", DesignVersion)
	}
}

// The inline token subset names the upstream version it mirrors. That line is
// prose, so a bump of DesignVersion that forgets to refresh the subset fails
// here instead of drifting silently.
func TestTokensCSSMirrorNamesPinnedVersion(t *testing.T) {
	if want := "Mirrors @mctlhq/css " + DesignVersion + " "; !strings.Contains(tokensCSS, want) {
		t.Fatalf("assets/tokens.css header must contain %q (refresh the subset with the pin)", want)
	}
}

func TestLiteChromeHasNoExternalDeps(t *testing.T) {
	page := `<!doctype html><html lang="en" class="mx-site"><head>{{template "ui_head_lite" .}}</head>` +
		`<body>{{template "ui_topbar_lite" .}}<div class="mctl-site-container"></div>{{template "ui_footer_lite" .}}</body></html>`
	out := render(t, "lite", page, Data{Title: "L"})

	for _, bad := range []string{"mctl.css", "fonts.googleapis.com", "<script", "stats.mctl.ai", "mailto:", `href="/favicon.svg"`, "accent-swatch", "accent-picker"} {
		if strings.Contains(out, bad) {
			t.Errorf("lite (strict-CSP) page must not contain %q", bad)
		}
	}
	if !strings.Contains(out, "ui.mctl.ai/brand/favicon-telegram.svg") {
		t.Error("lite page missing CDN favicon")
	}
	for _, s := range []string{`<header class="mx-head">`, `class="mx-sub-name"`, `<footer class="mx-foot">`, `<a href="https://mctl.ai/contact/">Support</a>`} {
		if !strings.Contains(out, s) {
			t.Errorf("lite page missing %q", s)
		}
	}
	// No external CSS here, so both sheets must be inlined.
	for _, s := range []string{".mctl-site-container {", ".mx-head {", ".mx-button {", ".mx-card {"} {
		if !strings.Contains(out, s) {
			t.Errorf("lite page must inline the shared sheets; missing %q", s)
		}
	}
	if !strings.Contains(out, "'Onest'") {
		t.Error("lite fallback tokens must use Onest")
	}
	if !strings.Contains(out, "#e25a3c") {
		t.Error("lite fallback tokens must default to terracotta")
	}
	for _, bad := range []string{"'Geist'", "#00e5ff"} {
		if strings.Contains(out, bad) {
			t.Errorf("lite fallback still has stale design token %q", bad)
		}
	}
	// The lite pages have no external CSS, so the inlined tokens must carry the
	// 0.14 site-shell roles and the AA palette the shared components read.
	for _, s := range []string{
		"--surface-fg-subtle: #7d828b", "--surface-fg-subtle: #656a73",
		"--accent-fg:", "--accent-text:", "--status-bad-text:", "--status-warn-soft:",
		"--site-header-height:", "--site-wordmark-size:", "--site-grid-line:",
		"--text-hero-size:", "--text-section-size:",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("lite fallback tokens missing %q", s)
		}
	}
}

// The theme follows the system only, live: no stored choice is read, and the
// pages without script get the light palette from the media query.
func TestThemeFollowsSystemOnly(t *testing.T) {
	for _, s := range []string{
		"matchMedia('(prefers-color-scheme: dark)')",
		"addEventListener?.('change', apply)",
	} {
		if !strings.Contains(prepaintJS, s) {
			t.Errorf("prepaint.js missing %q", s)
		}
	}
	for name, js := range map[string]string{"prepaint.js": prepaintJS, "toggle.js": toggleJS} {
		for _, bad := range []string{"mctl-theme'", "getItem", "setItem", "data-mx-theme"} {
			if strings.Contains(js, bad) {
				t.Errorf("%s must not keep a theme choice: found %q", name, bad)
			}
		}
	}
	i := strings.Index(tokensCSS, "@media (prefers-color-scheme: light) {")
	if i < 0 || !strings.Contains(tokensCSS[i:], ":root:not([data-theme]), [data-theme='light'] {") {
		t.Error("inline tokens must switch to light on the system preference without a script")
	}
}

// Primary buttons must take their ink from --accent-fg, which flips with the
// theme; a fixed dark ink fails AA on the light theme's accent.
func TestButtonsUseAccentFg(t *testing.T) {
	for name, css := range map[string]string{"components": componentsCSS, "auth": AuthCSS} {
		if strings.Contains(css, "#0a0b0d") {
			t.Errorf("%s CSS hard-codes #0a0b0d; use var(--accent-fg)", name)
		}
	}
	if !strings.Contains(componentsCSS, ".btn, .cta-btn { background: var(--accent); color: var(--accent-fg); border-color: var(--accent); }") {
		t.Error("shared primary button must use --accent-fg")
	}
}

// Accent discipline (@mctlhq/css 0.20.2): the accent is for the primary
// button and the h1 highlight. Inline code, secondary buttons, step numbers,
// table keys and the active nav link must not take it.
func TestAccentKeptForPrimaryAction(t *testing.T) {
	rule := func(sel string) string {
		i := strings.Index(componentsCSS, sel+" {")
		if i < 0 {
			t.Fatalf("rule %q not found", sel)
		}
		return componentsCSS[i : i+strings.Index(componentsCSS[i:], "}")]
	}
	for _, sel := range []string{
		"  code",
		"  .btn-secondary",
		"  .btn-secondary:hover",
		"  ol.steps > li::before",
		"  .tbl td:first-child code",
		"  .site-nav a.active",
		"  .pill-read",
		"  .badge.mcp",
	} {
		if r := rule(sel); strings.Contains(r, "var(--accent") {
			t.Errorf("%s must be neutral, got:\n%s", strings.TrimSpace(sel), r)
		}
	}
	for _, tok := range []string{"--code-fg: var(--surface-fg);", "--marker-fg:", "--link-underline:"} {
		if !strings.Contains(tokensCSS, tok) {
			t.Errorf("inline tokens must define %s for the strict-CSP pages", tok)
		}
	}
}

// Every public page has the shared MCTL bar, one row with this service's own
// sections, and one footer with this service's own links.
func TestPublicChromeHasSharedBarServiceRowAndOneFooter(t *testing.T) {
	render := func(name string) string {
		return render(t, "page_"+name, `{{template "`+name+`" .}}`, Data{ShowManage: true, NavActive: "manage"})
	}
	head, foot := render("ui_topbar"), render("ui_footer")
	if strings.Count(head, "<header") != 1 || strings.Count(head, `class="mx-sub"`) != 1 {
		t.Error("the public page has one mx-head and one mx-sub row")
	}
	for _, href := range []string{`href="/security"`, `href="/privacy"`, `href="/terms"`} {
		if strings.Contains(head, href) {
			t.Errorf("the bars must not link %s", href)
		}
		if strings.Count(foot, href) != 1 {
			t.Errorf("the footer must link %s once", href)
		}
	}
	if strings.Count(foot, "<nav") != 1 || strings.Contains(foot, `href="https://mctl.ai/`) {
		t.Error("the footer is one row of this service's links")
	}
	if !strings.Contains(head, `<a href="/telegram/connect/manage" aria-current="page">Manage</a>`) {
		t.Error("Manage must be current on its page")
	}
}

// The app name is MCTL: Telegram API ToS §2.3 bars "Telegram" from an app's
// name. Match delimited forms only, because the topbar and footer link to the
// github.com/mctlhq/mctl-telegram repository on purpose.
func TestChromeBrandIsMCTL(t *testing.T) {
	pages := map[string]string{
		"full": `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head>` +
			`<body>{{template "ui_topbar" .}}{{template "ui_footer" .}}</body></html>`,
		"lite": `<!doctype html><html lang="en" class="mx-site"><head>{{template "ui_head_lite" .}}</head>` +
			`<body>{{template "ui_topbar_lite" .}}{{template "ui_footer_lite" .}}</body></html>`,
	}
	for name, page := range pages {
		out := render(t, name, page, Data{Title: "T", PublicBaseURL: "https://tg.mctl.ai"})
		// The logo appears once. The footer keeps the plain copyright.
		mark := `class="mx-logo"`
		if n := strings.Count(out, mark); n != 1 {
			t.Errorf("%s page: expected one MCTL wordmark, found %d", name, n)
		}
		if strings.Contains(out, "© 2026 MCTL") {
			t.Errorf("%s page: footer must not carry a copyright line", name)
		}
		if name == "full" && !strings.Contains(out, `<meta property="og:site_name" content="MCTL Assistant">`) {
			t.Errorf("%s page: og:site_name must be MCTL Assistant", name)
		}
		for _, bad := range []string{`content="mctl-telegram"`, ">mctl-telegram<", "MCTL Telegram", `<span class="mark">`} {
			if strings.Contains(out, bad) {
				t.Errorf("%s page still has old brand %q", name, bad)
			}
		}
	}
}

// TestCtrlListColumnCanShrink guards the phone layout: a bare 1fr grid column
// has an auto minimum, so a <pre> snippet inside a ul.ctrl item widened the
// whole list to ~550px at a 375px viewport and clipped every item's text.
func TestCtrlListColumnCanShrink(t *testing.T) {
	i := strings.Index(componentsCSS, "ul.ctrl {")
	if i < 0 {
		t.Fatal("ul.ctrl rule not found")
	}
	rule := componentsCSS[i : i+strings.Index(componentsCSS[i:], "}")]
	if !strings.Contains(rule, "grid-template-columns: minmax(0, 1fr);") {
		t.Fatalf("ul.ctrl column must be minmax(0, 1fr); rule:\n%s", rule)
	}
}

// The mobile-menu checkbox must not be focusable on desktop, where nothing
// gives it meaning: display:none outside the mobile query.
func TestNavToggleHiddenOnDesktop(t *testing.T) {
	if !strings.Contains(componentsCSS, "  .nav-toggle { display: none; }") {
		t.Fatal(".nav-toggle must be display:none outside the mobile query")
	}
	m := strings.Index(componentsCSS, "@media (max-width: 767px)")
	if m < 0 || !strings.Contains(componentsCSS[m:], ".nav-toggle {\n      display: block;") {
		t.Fatal(".nav-toggle must be re-enabled (visually hidden) inside the mobile query")
	}
}

// The inlined site.css mirror must be the same version the content pages link
// from the CDN; otherwise strict-CSP pages and a CDN outage would lay out
// differently from the pinned sheet. The published file's first line names
// its version.
func TestSiteCSSMirrorMatchesPinnedVersion(t *testing.T) {
	first, _, found := strings.Cut(siteCSS, "\n")
	if !found {
		t.Fatalf("assets/site.css header line is missing its newline")
	}
	if want := "/* @mctlhq/css " + DesignVersion + " — site.css. */"; first != want {
		t.Fatalf("assets/site.css header = %q, want %q (refresh the mirror with the pin)", first, want)
	}
	if !strings.Contains(ComponentsCSS, siteCSS) {
		t.Fatal("ComponentsCSS (strict-CSP pages) must carry the site.css mirror")
	}
}

// Strict-CSP pages load no CDN sheet, so every token the site.css mirror reads
// without a fallback must be in the inline subset. 0.18.0 put the header on
// --mctl-z-index-nav; missing here, the open mobile menu drew under the page.
func TestSiteCSSTokensInInlineSubset(t *testing.T) {
	re := regexp.MustCompile(`var\((--[a-z0-9-]+)\)`)
	for _, m := range re.FindAllStringSubmatch(siteCSS, -1) {
		if !strings.Contains(tokensCSS, m[1]+":") {
			t.Errorf("site.css reads %s with no fallback, but tokens.css does not define it", m[1])
		}
	}
}

// The content box is 1400px plus a 20px gutter on each side, the same edge as
// mctl.ai and docs.mctl.ai. The old 920px .wrap (an 872px column) and the
// 100vw header/footer breakout it needed must not come back.
func TestNoLocalPageWrap(t *testing.T) {
	for _, bad := range []string{".wrap {", "100vw", ".topbar {", "max-width: 920px"} {
		if strings.Contains(componentsCSS, bad) {
			t.Errorf("components.css still has the pre-0.15 page box %q", bad)
		}
	}
	if !strings.Contains(tokensCSS, "--site-content-width: 1400px;") || !strings.Contains(tokensCSS, "--site-gutter: 20px;") {
		t.Error("fallback tokens must carry the 1400px content width and 20px gutter")
	}
	if !strings.Contains(tokensCSS, "--mctl-layout-prose-width: 720px;") {
		t.Error("fallback tokens must carry the 720px prose width site.css reads")
	}
}

func TestNoIndexRobotsTag(t *testing.T) {
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head><body></body></html>`

	withNoIndex := render(t, "noindex", page, Data{Title: "T", NoIndex: true})
	if !strings.Contains(withNoIndex, `<meta name="robots" content="noindex, follow">`) {
		t.Error("page with NoIndex: true must emit noindex robots tag")
	}

	withoutNoIndex := render(t, "indexed", page, Data{Title: "T", NoIndex: false})
	if strings.Contains(withoutNoIndex, `noindex`) {
		t.Error("page with NoIndex: false must not emit noindex robots tag")
	}
	if !strings.Contains(withoutNoIndex, `<meta name="robots" content="max-image-preview:large, max-snippet:-1, max-video-preview:-1">`) {
		t.Error("page with NoIndex: false must emit discover robots tag")
	}

	SetSiteNoIndex(true)
	t.Cleanup(func() { SetSiteNoIndex(false) })
	siteWide := render(t, "site-noindex", page, Data{Title: "T", NoIndex: false})
	if !strings.Contains(siteWide, `<meta name="robots" content="noindex, follow">`) {
		t.Error("SetSiteNoIndex(true) must emit noindex robots tag even when Data.NoIndex is false")
	}
}

// og:url names the page itself, the same URL as its canonical; a page with
// no canonical path is the site root, written with its trailing slash.
func TestOGURLFollowsCanonical(t *testing.T) {
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head><body></body></html>`
	for _, tc := range []struct{ path, want string }{
		{"/docs/local-bridge/quickstart", "https://tg.mctl.ai/docs/local-bridge/quickstart"},
		{"/", "https://tg.mctl.ai/"},
		{"", "https://tg.mctl.ai/"},
	} {
		out := render(t, "og", page, Data{Title: "T", PublicBaseURL: "https://tg.mctl.ai", CanonicalPath: tc.path})
		if want := `<meta property="og:url" content="` + tc.want + `">`; strings.Count(out, `property="og:url"`) != 1 || !strings.Contains(out, want) {
			t.Errorf("CanonicalPath %q: want %s", tc.path, want)
		}
	}
}

// The web fonts load with display=swap, so the system fallback is what first
// paints. Its glyph widths and line metrics must be matched to the web font,
// or the hero re-wraps on swap and the page below it jumps (mobile CLS 0.134
// on the home page, PageSpeed Insights 2026-11-18). The font stacks must name
// the metric-matched faces, and those faces must carry the overrides.
func TestFontFallbacksMatchMetrics(t *testing.T) {
	for _, s := range []string{
		"font-family: 'Onest Fallback';",
		"font-family: 'JetBrains Mono Fallback';",
		"--font-display: 'Onest', 'Onest Fallback',",
		"--font-mono: 'JetBrains Mono', 'JetBrains Mono Fallback',",
	} {
		if !strings.Contains(componentsCSS, s) {
			t.Errorf("components CSS missing %q", s)
		}
	}
	if n := strings.Count(componentsCSS, "size-adjust:"); n < 2 {
		t.Errorf("want size-adjust on both fallback faces, found %d", n)
	}
	if n := strings.Count(componentsCSS, "ascent-override:"); n < 2 {
		t.Errorf("want ascent-override on both fallback faces, found %d", n)
	}
}

// jsonLDBlocks returns the parsed JSON-LD objects in the rendered head, so a
// test fails on invalid JSON instead of passing on a substring match.
func jsonLDBlocks(t *testing.T, html string) []map[string]any {
	t.Helper()
	re := regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	var out []map[string]any
	for _, m := range re.FindAllStringSubmatch(html, -1) {
		var v map[string]any
		if err := json.Unmarshal([]byte(m[1]), &v); err != nil {
			t.Fatalf("JSON-LD does not parse: %v\n%s", err, m[1])
		}
		out = append(out, v)
	}
	return out
}

func TestJSONLDIsPageSpecific(t *testing.T) {
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head><body></body></html>`

	home := jsonLDBlocks(t, render(t, "home", page, Data{
		Title: "Home", PublicBaseURL: "https://tg.mctl.ai", CanonicalPath: "/",
	}))
	if len(home) != 1 || home[0]["@type"] != "SoftwareApplication" {
		t.Fatalf("home should carry one SoftwareApplication block, got %v", home)
	}

	inner := jsonLDBlocks(t, render(t, "inner", page, Data{
		Title: "MCTL — demo", Description: "A demo & walkthrough.",
		PublicBaseURL: "https://tg.mctl.ai", CanonicalPath: "/demo",
	}))
	if len(inner) != 1 {
		t.Fatalf("inner page should carry one JSON-LD block, got %d", len(inner))
	}
	if inner[0]["@type"] != "WebPage" {
		t.Errorf("inner page @type = %v, want WebPage (not the app markup repeated)", inner[0]["@type"])
	}
	if inner[0]["url"] != "https://tg.mctl.ai/demo" {
		t.Errorf("inner page url = %v, want its own canonical URL", inner[0]["url"])
	}
	if inner[0]["name"] != "MCTL — demo" {
		t.Errorf("inner page name = %v, want its title", inner[0]["name"])
	}
	if inner[0]["description"] != "A demo & walkthrough." {
		t.Errorf("inner page description = %v, want its own description", inner[0]["description"])
	}
}

func TestJSONLDWithoutCanonicalPathIsNotTheHomeBlock(t *testing.T) {
	page := `<!doctype html><html lang="en"><head>{{template "ui_head" .}}</head><body></body></html>`
	blocks := jsonLDBlocks(t, render(t, "nocanon", page, Data{
		Title: "Some page", PublicBaseURL: "https://tg.mctl.ai",
	}))
	if len(blocks) != 1 {
		t.Fatalf("want one JSON-LD block, got %d", len(blocks))
	}
	if blocks[0]["@type"] != "WebPage" {
		t.Errorf("@type = %v, want WebPage: a page with no canonical path is not the landing page", blocks[0]["@type"])
	}
	if _, has := blocks[0]["url"]; has {
		t.Errorf("url = %v, want it omitted rather than the site root", blocks[0]["url"])
	}
}

// The strict-CSP pages inline the shared sheet, so the mirror must be the
// version the content pages link, with every font served by this origin.
func TestEcosystemMirrorMatchesPinnedVersion(t *testing.T) {
	if want := "/* @mctlhq/css " + PublicKitVersion + " — ecosystem.css. */"; !strings.HasPrefix(ecosystemCSS, want) {
		t.Fatalf("assets/ecosystem.css must start with %q (refresh the mirror with the pin)", want)
	}
	urls := regexp.MustCompile(`url\(([^)]*)\)`).FindAllStringSubmatch(withFontURLs(onestCSS+ecosystemCSS), -1)
	if len(urls) != 5 {
		t.Errorf("found %d font URLs, want 5", len(urls))
	}
	for _, m := range urls {
		u := strings.Trim(m[1], "'")
		rec := get(t, http.MethodGet, u)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "font/woff2" || !strings.HasPrefix(rec.Body.String(), "wOF2") {
			t.Errorf("font %s: code %d, type %q", u, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}
