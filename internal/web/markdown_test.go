package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// productionAgentBlock is the block tg.mctl.ai serves, pinned literally: an
// edit to it fails here on purpose. Readers hash pages after stripping it, so
// it may change only when one of its endpoints changes.
const productionAgentBlock = "---\n" +
	"agent:\n" +
	"  instructions: Markdown copy of an MCTL Telegram MCP page. Connect the MCP endpoint and sign in with Telegram; access is read-only unless you grant sending.\n" +
	"  index: https://tg.mctl.ai/llms.txt\n" +
	"  mcp: https://tg.mctl.ai/mcp\n" +
	"  apps: https://mctl.ai/agents.json\n" +
	"---\n"

// agentBlockRe is the shape readers strip before hashing a page
// (mctlhq/mctl-academy#975), in its ReDoS-free form.
var agentBlockRe = regexp.MustCompile(`^---\nagent:\n(?:[ \t][^\n]*\n)+---\n`)

func TestAgentBlock_PinnedAndStrippable(t *testing.T) {
	for _, base := range []string{"https://tg.mctl.ai", "https://tg.mctl.ai/", ""} {
		if got := agentBlock(base, "/mcp"); got != productionAgentBlock {
			t.Errorf("agentBlock(%q) =\n%s\nwant\n%s", base, got, productionAgentBlock)
		}
	}
	block := productionAgentBlock
	if m := agentBlockRe.FindString(block + "\n# Page\n"); m != block {
		t.Errorf("the strip regex takes %q, want the whole block", m)
	}
	var top []string
	for _, line := range strings.Split(strings.TrimSuffix(block, "\n"), "\n")[1:] {
		if line != "---" && !strings.HasPrefix(line, " ") {
			top = append(top, line)
		}
	}
	if len(top) != 1 || top[0] != "agent:" {
		t.Errorf("top-level keys %q, want only agent:", top)
	}
	if regexp.MustCompile(`\d`).MatchString(regexp.MustCompile(`https://\S+`).ReplaceAllString(block, "")) {
		t.Error("the block holds a digit outside its URLs: no dates, versions or counts")
	}
}

// indexablePaths are the sitemap paths: the pages that must have a copy.
func indexablePaths(t *testing.T, mux http.Handler) []string {
	t.Helper()
	var out []string
	for _, u := range readSitemap(t, mux) {
		out = append(out, strings.TrimPrefix(u.Loc, publicTestBase))
	}
	return out
}

var rawTagRe = regexp.MustCompile(`<[a-zA-Z/][^>]*>`)

// prose drops code blocks and spans, where tags are legitimate samples.
func prose(md string) string {
	md = regexp.MustCompile("(?s)```.*?```").ReplaceAllString(md, "")
	return regexp.MustCompile("`[^`\n]*`").ReplaceAllString(md, "")
}

// Every indexable page has a copy that starts with the same block and then
// the page title, served with the agent headers.
func TestMarkdownCopies_EveryIndexablePage(t *testing.T) {
	mux := newPublicMux(t, true)
	paths := indexablePaths(t, mux)
	for _, want := range []string{"/", "/docs", "/security", "/docs/local-bridge/quickstart"} {
		found := false
		for _, p := range paths {
			found = found || p == want
		}
		if !found {
			t.Fatalf("%s is not indexable any more; revisit this test", want)
		}
	}
	block := agentBlock(publicTestBase, "/mcp")
	for _, p := range paths {
		mdPath := markdownPath(p)
		rec := get(t, mux, mdPath)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", mdPath, rec.Code)
			continue
		}
		h := rec.Header()
		for k, v := range map[string]string{
			"Content-Type": "text/markdown; charset=utf-8",
			"X-Robots-Tag": "noindex",
			"Link":         `</llms.txt>; rel="describedby"; type="text/plain"`,
		} {
			if got := h.Get(k); got != v {
				t.Errorf("%s: %s = %q, want %q", mdPath, k, got, v)
			}
		}
		body := rec.Body.String()
		if !strings.HasPrefix(body, block+"\n# ") {
			t.Errorf("%s does not start with the agent block, a blank line and the page title:\n%.400s", mdPath, body)
			continue
		}
		stripped := agentBlockRe.ReplaceAllString(body, "")
		if !strings.HasPrefix(stripped, "\n# ") {
			t.Errorf("%s: stripping the block leaves %.80q", mdPath, stripped)
		}
		if m := rawTagRe.FindString(prose(body)); m != "" {
			t.Errorf("%s carries raw HTML %q", mdPath, m)
		}
	}
}

// The block is byte-identical on every page.
func TestMarkdownCopies_BlockIdenticalAcrossPages(t *testing.T) {
	mux := newPublicMux(t, true)
	var first, firstPath string
	for _, p := range indexablePaths(t, mux) {
		body := get(t, mux, markdownPath(p)).Body.String()
		block := agentBlockRe.FindString(body)
		if block == "" {
			t.Errorf("%s: no agent block", markdownPath(p))
			continue
		}
		if first == "" {
			first, firstPath = block, markdownPath(p)
			continue
		}
		if block != first {
			t.Errorf("%s block differs from %s:\n%s\nvs\n%s", markdownPath(p), firstPath, block, first)
		}
	}
}

// normalizeText reduces HTML text and Markdown to comparable words: no link
// targets, emphasis, code marks or escapes.
func normalizeText(s string) string {
	s = regexp.MustCompile(`\]\([^)\s]*\)`).ReplaceAllString(s, "]")
	s = strings.NewReplacer("\\", "", "*", "", "`", "", "[", "", "]", "", "#", "").Replace(s)
	return collapse(s)
}

// visibleMain walks the page's <main> the way a reader sees it, collecting
// headings and paragraphs from the <h1> on (the copy drops an eyebrow above
// the title).
func visibleMain(t *testing.T, src []byte) (headings, paragraphs []string) {
	t.Helper()
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	main := findMain(doc)
	if main == nil {
		t.Fatal("no <main>")
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if skipped(n) {
			return
		}
		if n.Type == html.ElementNode {
			if _, ok := headingLevel[n.DataAtom]; ok {
				headings = append(headings, collapse(textOf(n)))
				return
			}
			if n.DataAtom == atom.P && len(headings) > 0 {
				paragraphs = append(paragraphs, collapse(textOf(n)))
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(main)
	return headings, paragraphs
}

// Each copy's headings and paragraph text match its HTML page: the copy is
// the page, not a separate text that can drift.
func TestMarkdownCopies_MatchHTMLPages(t *testing.T) {
	mux := newPublicMux(t, true)
	for _, p := range indexablePaths(t, mux) {
		page := get(t, mux, p)
		if page.Code != http.StatusOK {
			t.Fatalf("%s: status %d", p, page.Code)
		}
		md := get(t, mux, markdownPath(p)).Body.String()
		var mdHeadings []string
		for _, line := range strings.Split(md, "\n") {
			if regexp.MustCompile(`^#{1,6} `).MatchString(line) {
				mdHeadings = append(mdHeadings, normalizeText(line))
			}
		}
		normMD := normalizeText(md)
		headings, paragraphs := visibleMain(t, page.Body.Bytes())
		if len(headings) == 0 {
			t.Errorf("%s: no headings found", p)
		}
		hi := 0
		for _, h := range headings {
			want := normalizeText(h)
			if want == "" {
				continue
			}
			// In order: the copy keeps the page's outline.
			for hi < len(mdHeadings) && mdHeadings[hi] != want {
				hi++
			}
			if hi == len(mdHeadings) {
				t.Errorf("%s: heading %q missing or out of order in %s", p, want, markdownPath(p))
				hi = 0
			}
		}
		checked := 0
		for _, para := range paragraphs {
			want := normalizeText(para)
			if len(want) < 30 {
				continue
			}
			checked++
			if !strings.Contains(normMD, want) {
				t.Errorf("%s: paragraph missing from %s: %q", p, markdownPath(p), want)
			}
		}
		if checked == 0 && p != PathProductUpdates {
			t.Errorf("%s: no paragraph was compared", p)
		}
	}
}

func TestMarkdownCopy_DocsKeyText(t *testing.T) {
	mux := newPublicMux(t, true)
	md := get(t, mux, "/docs.md").Body.String()
	// The title's emphasis is styling and may change; its words may not.
	if !regexp.MustCompile(`(?m)^# Developer \*?reference\*?$`).MatchString(md) {
		t.Error("/docs.md does not open with the Developer reference title")
	}
	for _, want := range []string{
		"## Connect a client",
		"## Available tools",
		"`" + publicTestBase + "/mcp`",
		"| Tool | Mode | Scope required | Notes |",
		"| `list_dialogs` | read | `telegram:dialogs:read` |",
		"   ```\n   claude mcp add --transport http --scope user mctl " + publicTestBase + "/mcp\n   ```",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("/docs.md lacks %q", want)
		}
	}
	// The in-page table of contents is navigation and is dropped.
	if strings.Contains(md, "On this page") {
		t.Error("/docs.md carries the page navigation")
	}
}

// TestNegotiateOffer runs RFC 9110 proactive negotiation over the two
// offers, text/html and text/markdown; charset=utf-8. The cases are ported
// from the npm negotiator package's test/mediaType.js (the algorithm
// negotiateOffer ports), restated for these two offers, plus the cases
// raised in review.
func TestNegotiateOffer(t *testing.T) {
	const (
		none = -1
		htm  = 0
		md   = offerMarkdown
	)
	for _, c := range []struct {
		accept string
		want   int
	}{
		// negotiator: no header and */* accept everything; first offer wins.
		{"", htm},
		{"*/*", htm},
		{"*/*;q=0.8", htm},
		// negotiator: a single specific type.
		{"text/markdown", md},
		{"text/html", htm},
		{"application/json", none},
		{"application/json;q=0", none},
		// negotiator: q=0 excludes; a more specific q=0 beats a wildcard.
		{"text/markdown;q=0", none},
		{"*/*, text/markdown;q=0", htm},
		{"text/*, text/html;q=0", md},
		{"text/html;q=0, */*", md},
		// negotiator: type wildcard matches both; offer order breaks the tie.
		{"text/*", htm},
		{"text/*, application/json", htm},
		// negotiator: higher q wins regardless of position.
		{"text/html;q=0.5, text/markdown", md},
		{"text/markdown;q=0.5, text/html", htm},
		{"text/markdown, text/html;q=0.9", md},
		{"text/html, application/json;q=0.5, */*;q=0.1", htm},
		{"text/markdown;q=0.001", md},
		// negotiator: equal q, equal specificity: the range listed first wins.
		{"text/markdown, text/html", md},
		{"text/html, text/markdown", htm},
		{"text/markdown, text/html, */*", md},
		// negotiator: case-insensitive types.
		{"TEXT/MARKDOWN", md},
		{"Text/Html;Q=0.5, text/markdown", md},
		// negotiator: parameters must match the offer's.
		{"text/markdown;charset=utf-8", md},
		{"text/markdown;charset=UTF-8", md},
		{`text/markdown; charset="utf-8"`, md},
		{`text/markdown; charset="utf\-8"`, md},
		{"text/markdown;charset=iso-8859-1, text/html", htm},
		{"text/markdown;charset=iso-8859-1", none},
		{"text/markdown;variant=GFM, text/html", htm},
		{"text/markdown;variant=CommonMark, text/html", htm},
		{"text/markdown; level=1", none},
		// A parameter without a value is still a parameter the offer lacks.
		{"text/markdown;variant, text/html;q=0.5", htm},
		{"text/markdown;variant=, text/html;q=0.5", htm},
		{"text/markdown;charset=*, text/html;q=0.5", htm},
		{"text/markdown;charset, text/html;q=0.5", htm},
		// HTML is served as UTF-8 too, so a qualified HTML range matches it.
		{"text/html;charset=utf-8, text/markdown;q=0.9", htm},
		{"text/html;charset=utf-8;q=0.5, text/markdown", md},
		{"text/html;charset=iso-8859-1, text/markdown;q=0.5", md},
		// The most specific range decides, even with q=0: one of two
		// Markdown ranges refusing UTF-8 refuses the offer.
		{"text/markdown;charset=utf-8;q=0, text/markdown;q=1, text/html", htm},
		{"text/markdown;q=0, text/markdown;charset=utf-8", md},
		{"text/html, text/markdown;q=0", htm},
		{"text/markdown; charset=utf-8; q=0", none},
		{"text/markdown; q=0.000, */*", htm},
		// negotiator: quoted parameter values may hold commas and semicolons. A
		// text/html range with a parameter the offer lacks matches nothing.
		{`text/html; foo="x,text/markdown,y"`, none},
		{`text/html; foo="x,y", text/markdown`, md},
		{`text/html; foo="a\",text/markdown"`, none},
		{`text/markdown; p="a,b"; q=0`, none},
		{`text/markdown; q=1; ext="a;q=0"`, md},
		// An extension after the weight needs a value too.
		{"text/markdown;q=0.9;ext=1, text/html;q=0.5", md},
		{"text/markdown;q=0.9;ext, text/html;q=0.5", htm},
		// Malformed weights and look-alike types do not select the copy.
		{"text/markdown;q=bogus", none},
		{"text/markdown;q=NaN", none},
		// A media range is type "/" subtype tokens, no inner whitespace.
		{"text / markdown, text/html;q=0.5", htm},
		{"text/ markdown", none},
		{"text/markdown/x", none},
		{"  text/markdown  ;q=0.9", md},
		// Only RFC 9110 qvalues are weights.
		{`text/markdown;q="1", text/html;q=0.5`, htm},
		// A malformed range is ignored as a whole.
		{"text/markdown;q 1, text/html;q=0.5", htm},
		{"text/markdown;ignored, text/html;q=0.5", htm},
		{"text/markdown;q = 1, text/html;q=0.5", htm},
		{`text/markdown;charset="utf-8, text/html;q=0.5`, none},
		{"text/markdown;;q=0.9;, text/html;q=0.5", md},
		{"*/markdown, text/html;q=0.5", htm},
		// A repeated parameter name, case-insensitively, q included,
		// makes the range malformed.
		{"text/markdown;charset=iso-8859-1;charset=utf-8, text/html;q=0.5", htm},
		{"text/markdown;charset=utf-8;CHARSET=utf-8, text/html;q=0.5", htm},
		{"text/markdown;q=0.1;q=1, text/html;q=0.5", htm},
		{"text/markdown;q=1;Q=0, text/html;q=0.5", htm},
		{"text/markdown;charset=utf-8;q=1;charset=utf-8, text/html;q=0.5", htm},
		{"text/markdown;charset=iso-8859-1;charset=utf-8", none},
		{"text/markdown;\u00a0q=1, text/html;q=0.5", htm},
		{"\u00a0text/markdown, text/html;q=0.5", htm},
		{"text/markdown;\tq=0.9, text/html;q=0.5", md},
		{"text/markdown;q=1e0, text/html;q=0.5", htm},
		{"text/markdown;q=0.5000, text/html;q=0.4", htm},
		{"text/markdown;q=-1", none},
		{"text/markdown;q=1.001", none},
		{"text/markdown;q=1., text/html;q=0.5", md},
		{"text/markdown;q=0.999, text/html;q=0.998", md},
		{"text/markdown-extra", none},
		{"text/x-markdown, text/html", htm},
		{"text/html,application/xhtml+xml,*/*;q=0.8", htm},
		{"application/json, text/event-stream", none},
	} {
		if got := negotiateOffer(c.accept); got != c.want {
			t.Errorf("negotiateOffer(%q) = %d, want %d", c.accept, got, c.want)
		}
		if got := wantsMarkdown(c.accept); got != (c.want == md) {
			t.Errorf("wantsMarkdown(%q) = %v", c.accept, got)
		}
	}
}

func getAccept(t *testing.T, h http.Handler, method, path, accept string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNegotiation_PageURLs(t *testing.T) {
	mux := newPublicMux(t, true)
	for _, p := range indexablePaths(t, mux) {
		mdPath := markdownPath(p)
		copyBody := get(t, mux, mdPath).Body.String()

		md := getAccept(t, mux, http.MethodGet, p, "text/markdown")
		if ct := md.Header().Get("Content-Type"); ct != markdownContentType || md.Body.String() != copyBody {
			t.Errorf("%s with Accept: text/markdown: %q, body equal to %s: %v", p, ct, mdPath, md.Body.String() == copyBody)
		}
		if md.Header().Get("Vary") != "Accept" || md.Header().Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s markdown answer: Vary %q, X-Robots-Tag %q", p, md.Header().Get("Vary"), md.Header().Get("X-Robots-Tag"))
		}

		for _, accept := range []string{"", "text/html,application/xhtml+xml,*/*;q=0.8", "text/html, text/markdown;q=0"} {
			rec := getAccept(t, mux, http.MethodGet, p, accept)
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Errorf("%s Accept %q: Content-Type %q, want HTML", p, accept, rec.Header().Get("Content-Type"))
			}
			if rec.Header().Get("Vary") != "Accept" {
				t.Errorf("%s: HTML answer lacks Vary: Accept", p)
			}
			if want := `<` + mdPath + `>; rel="alternate"; type="text/markdown"`; rec.Header().Get("Link") != want {
				t.Errorf("%s: Link %q, want %q", p, rec.Header().Get("Link"), want)
			}
		}
	}
}

// "/" serves MCP as well: the negotiation sits inside the MCP wrapper, so
// MCP traffic never meets it and a Markdown request still gets the copy.
func TestNegotiation_RootKeepsMCP(t *testing.T) {
	mcp := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"mcp":true}`))
	})
	mux := chi.NewRouter()
	root := MountPublic(mux, PublicDeps{
		PublicBaseURL: publicTestBase, MCPPath: "/mcp", Platform: testPlatformFacts(),
		Root: func(landing http.Handler) http.Handler { return RootMCP(landing, mcp, nil) },
	})
	mux.Post("/", root.ServeHTTP)

	if rec := getAccept(t, mux, http.MethodPost, "/", "application/json, text/event-stream"); rec.Body.String() != `{"mcp":true}` || rec.Header().Get("Link") != "" {
		t.Errorf("POST /: body %q, Link %q", rec.Body.String(), rec.Header().Get("Link"))
	}
	if rec := getAccept(t, mux, http.MethodGet, "/", "text/event-stream"); rec.Body.String() != `{"mcp":true}` {
		t.Errorf("GET / event-stream went to %q", rec.Body.String())
	}
	if rec := getAccept(t, mux, http.MethodGet, "/", "text/markdown"); !strings.HasPrefix(rec.Body.String(), agentBlock(publicTestBase, "/mcp")) {
		t.Errorf("GET / Accept text/markdown: %.200q", rec.Body.String())
	}
	if rec := get(t, mux, "/index.md"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "\n# ") {
		t.Errorf("/index.md: %d", rec.Code)
	}
}

func TestMarkdownCopies_UnknownIs404(t *testing.T) {
	mux := SecurityHeaders(publicTestBase)(newPublicMux(t, true))
	for _, p := range []string{
		"/nope.md", "/privacy.md", "/terms.md", "/docs/nope.md",
		"/docs/local-bridge/nope.md", "/docs/local-bridge/quickstart/index.md", "/index.md.md",
	} {
		rec := get(t, mux, p)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "noindex" {
			t.Errorf("%s: X-Robots-Tag %q, want noindex", p, got)
		}
	}
}

// Copies are noindex, so the sitemap lists none of them.
func TestSitemap_NoMarkdownCopies(t *testing.T) {
	for _, u := range readSitemap(t, newPublicMux(t, true)) {
		if strings.HasSuffix(u.Loc, ".md") || strings.HasSuffix(u.Loc, ".txt") {
			t.Errorf("sitemap lists %s", u.Loc)
		}
	}
}

func TestHTMLToMarkdown_Conversions(t *testing.T) {
	src := `<html><body><nav>Top</nav><main>
	<p class="eyebrow">Eyebrow</p>
	<h1>Title <em>here</em></h1>
	<p>Read <a href="/privacy">the policy</a>, <a href="#x">jump</a>, <a href="javascript:alert(1)">js</a>,
	   <a href="//evil.example/x">proto</a>, <a href="data:text/html,x">data</a>, <a href="mailto:a@b.c">mail</a>,
	   <a href="https://ex.example/a b(c)">ext</a>.</p>
	<div aria-hidden="true">decor</div><div hidden>gone</div><button>Copy</button><form><p>form text</p></form>
	<script>alert(1)</script><style>p{}</style>
	<p>a*b_c [d] &lt;script&gt;x&lt;/script&gt; ` + "`tick`" + `</p>
	<p><code>a ` + "``" + ` b</code></p>
	<pre><code>x
` + "```" + `
y</code></pre>
	<ol><li><strong>Add it</strong><span>Paste.</span></li><li>Nested<ul><li>inner</li></ul></li></ol>
	<table><thead><tr><th>A</th><th>B|C</th></tr></thead><tbody><tr><td>1</td><td><code>x</code></td></tr></tbody></table>
	<dl><dt>Term</dt><dd>Def.</dd></dl>
	</main><footer>Foot</footer></body></html>`
	got, err := htmlToMarkdown([]byte(src), "https://tg.example.test", "/docs")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"# Title *here*",
		"Read [the policy](https://tg.example.test/privacy), jump, js, proto, data, [mail](mailto:a@b.c), [ext](https://ex.example/a%20b%28c%29).",
		`a\*b\_c \[d\] \<script>x\</script> ` + "\\`tick\\`",
		"```a `` b```",
		"````\nx\n```\ny\n````",
		"1. **Add it** Paste.\n2. Nested\n   - inner",
		"| A | B\\|C |\n| --- | --- |\n| 1 | `x` |",
		"**Term**",
		"Def.",
	}, "\n\n") + "\n"
	if got != want {
		t.Errorf("htmlToMarkdown =\n%s\nwant\n%s", got, want)
	}
}

func TestLLMSTxt(t *testing.T) {
	mux := newPublicMux(t, true)
	rec := get(t, mux, "/llms.txt")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("/llms.txt: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		"# MCTL Telegram MCP\n\n> ",
		"MCP endpoint: " + publicTestBase + "/mcp\n",
		"## Markdown copies",
		llmsStripSentence,
		"https://mctl.ai/agents.json",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/llms.txt lacks %q", want)
		}
	}
	// Built from the route table: every indexable page and its copy, and
	// nothing that is not indexable.
	for _, p := range indexablePaths(t, mux) {
		for _, u := range []string{publicTestBase + p + ")", publicTestBase + markdownPath(p) + ")"} {
			if !strings.Contains(body, "]("+u) {
				t.Errorf("/llms.txt does not list %s", strings.TrimSuffix(u, ")"))
			}
		}
	}
	for _, p := range []string{PathPrivacy, PathTerms} {
		if strings.Contains(body, publicTestBase+p) {
			t.Errorf("/llms.txt lists noindex page %s", p)
		}
	}
	// Every listed .md is served.
	for _, m := range regexp.MustCompile(`\(`+regexp.QuoteMeta(publicTestBase)+`(/[^)]*\.md)\)`).FindAllStringSubmatch(body, -1) {
		if rec := get(t, mux, m[1]); rec.Code != http.StatusOK {
			t.Errorf("/llms.txt lists %s, which answers %d", m[1], rec.Code)
		}
	}
}

// The access lines quote the site: each is a sentence of a page's copy.
func TestLLMSTxt_AccessQuotesPages(t *testing.T) {
	mux := newPublicMux(t, true)
	var all strings.Builder
	for _, p := range indexablePaths(t, mux) {
		all.WriteString(get(t, mux, markdownPath(p)).Body.String())
	}
	for _, line := range llmsAccess {
		if !strings.Contains(all.String(), line) {
			t.Errorf("no page says %q any more; update llmsAccess from the page", line)
		}
	}
}

// Several Accept fields are one list (RFC 9110 5.3).
func TestNegotiation_SplitAcceptFields(t *testing.T) {
	mux := newPublicMux(t, false)
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	req.Header.Add("Accept", "text/html;q=0.5")
	req.Header.Add("Accept", "text/markdown")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if ct := rec.Header().Get("Content-Type"); ct != markdownContentType {
		t.Errorf("two Accept fields, the second text/markdown: Content-Type %q", ct)
	}
}

func mdOf(t *testing.T, mainHTML, pagePath string) string {
	t.Helper()
	got, err := htmlToMarkdown([]byte("<html><body><main>"+mainHTML+"</main></body></html>"), "https://tg.example.test", pagePath)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Page text never turns into block syntax at the start of a line.
func TestHTMLToMarkdown_EscapesBlockSyntax(t *testing.T) {
	for in, want := range map[string]string{
		"<p>---</p>":                `\---`,
		"<p># not a title</p>":      `\# not a title`,
		"<p>1. not a list</p>":      `1\. not a list`,
		"<p>2) not a list</p>":      `2\) not a list`,
		"<p>> not a quote</p>":      `\> not a quote`,
		"<p>- not a list</p>":       `\- not a list`,
		"<p>+ not a list</p>":       `\+ not a list`,
		"<p>| a | b |</p>":          `\| a \| b \|`,
		"<p>===</p>":                `\===`,
		"<p>~~~</p>":                `\~~~`,
		"<ul><li>1. item</li></ul>": `- 1\. item`,
	} {
		got := strings.TrimSuffix(mdOf(t, in, "/"), "\n")
		if got != want && !(strings.HasPrefix(in, "<p>|") && got == `\| a | b |`) {
			t.Errorf("%s -> %q, want %q", in, got, want)
		}
	}
}

func TestHTMLToMarkdown_ListNesting(t *testing.T) {
	for in, want := range map[string]string{
		"<ul><li>Top<div><ul><li>inner</li></ul></div></li></ul>":                    "- Top\n  - inner",
		"<ol><li>Top<div><ol><li>a</li><li>b</li></ol></div></li><li>Next</li></ol>": "1. Top\n   1. a\n   2. b\n2. Next",
		"<ul><li><p>Para</p><p>Second</p></li></ul>":                                 "- Para\n\n  Second",
		"<ol><li>One<ul><li>x<ol><li>deep</li></ol></li></ul></li></ol>":             "1. One\n   - x\n     1. deep",
	} {
		if got := strings.TrimSuffix(mdOf(t, in, "/"), "\n"); got != want {
			t.Errorf("%s ->\n%s\nwant\n%s", in, got, want)
		}
	}
}

func TestHTMLToMarkdown_NoInputs(t *testing.T) {
	got := mdOf(t, `<p>Before <input type="hidden" name="csrf" value="SECRET1"><input hidden value="SECRET2"><input readonly value="SECRET3"><input type="text" value="SECRET4"> after</p>`, "/")
	if strings.Contains(got, "SECRET") {
		t.Errorf("an input value leaked into the copy: %q", got)
	}
}

func TestHTMLToMarkdown_Links(t *testing.T) {
	for href, want := range map[string]string{
		"owner":                      "https://tg.example.test/docs/local-bridge/owner",
		"../limits":                  "https://tg.example.test/docs/limits",
		"?tab=x":                     "https://tg.example.test/docs/local-bridge/quickstart?tab=x",
		"/security":                  "https://tg.example.test/security",
		"https://ex.example/a(b)<c>": "https://ex.example/a%28b%29%3Cc%3E",
		"https://ex.example/a b":     "https://ex.example/a%20b",
		`https://ex.example/a\b`:     "https://ex.example/a%5Cb",
		"mailto:support@mctl.ai":     "mailto:support@mctl.ai",
		"//evil.example/x":           "",
		`/\evil.example/x`:           "",
		"java\tscript:alert(1)":      "",
		"javascript:alert(1)":        "",
		"data:text/html,x":           "",
		"#section":                   "",
		"ftp://ex.example/f":         "",
	} {
		got := mdOf(t, `<p><a href="`+html.EscapeString(href)+`">text</a></p>`, "/docs/local-bridge/quickstart")
		wantMD := "text\n"
		if want != "" {
			wantMD = "[text](" + want + ")\n"
		}
		if got != wantMD {
			t.Errorf("href %q -> %q, want %q", href, got, wantMD)
		}
	}
}

// A page that fails to render fails llms.txt instead of a partial 200.
func TestLLMSTxt_RenderFailureIs500(t *testing.T) {
	broken := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	h := llmsTxtHandler(publicTestBase, "/mcp", []publicPage{{Path: PathLanding, Index: true, Page: broken}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", rec.Code)
	}
}

// Text a responsive layout renders twice is kept once; equal rules, lists
// and code samples side by side are content.
func TestHTMLToMarkdown_AdjacentDuplicates(t *testing.T) {
	got := mdOf(t, `<h2>A</h2><h2>A</h2><p>x</p><p>x</p><hr><hr><ul><li>i</li></ul><ul><li>i</li></ul><pre>c</pre><pre>c</pre>`, "/")
	want := "## A\n\nx\n\n---\n\n---\n\n- i\n\n<!-- -->\n\n- i\n\n```\nc\n```\n\n```\nc\n```\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A character reference written out as text, or formed by a query, stays as
// it is on the page.
func TestHTMLToMarkdown_Ampersands(t *testing.T) {
	got := mdOf(t, `<p>&amp;lt;b&amp;gt; <code>a &amp;&amp; b</code> <a href="/s?q&amp;copy;=1">s</a></p>`, "/")
	want := "\\&lt;b\\&gt; `a && b` [s](https://tg.example.test/s?q\\&copy;=1)\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Hidden parts of code samples stay out too.
func TestHTMLToMarkdown_HiddenInsideCode(t *testing.T) {
	got := mdOf(t, `<p><code>shown<span hidden>SECRET1</span></code></p><pre><code>a<span aria-hidden="true">SECRET2</span>
b<script>SECRET3</script></code></pre>`, "/")
	if strings.Contains(got, "SECRET") {
		t.Errorf("hidden text inside code leaked: %q", got)
	}
}

func TestHTMLToMarkdown_HiddenTableCell(t *testing.T) {
	got := mdOf(t, `<table><tr><th>A</th><th hidden>SECRET1</th></tr><tr><td>1</td><td hidden>SECRET2</td></tr><tr hidden><td>SECRET3</td></tr></table>`, "/")
	if strings.Contains(got, "SECRET") {
		t.Errorf("hidden table text leaked: %q", got)
	}
}

func TestMCPURL(t *testing.T) {
	for path, want := range map[string]string{
		"":     "https://tg.mctl.ai/mcp",
		"/":    "https://tg.mctl.ai/",
		"/mcp": "https://tg.mctl.ai/mcp",
	} {
		if got := mcpURL("https://tg.mctl.ai", path); got != want {
			t.Errorf("mcpURL(%q) = %q, want %q", path, got, want)
		}
	}
}
