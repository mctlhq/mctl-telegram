package web

import (
	"bytes"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Markdown copies of the public pages, for AI agents.
//
// Every indexable page of the route table (publicPages) has a copy at
// markdownPath(page): /index.md for "/", <path>.md for the rest. A copy is
// converted per request from the page's own rendered HTML, so it can never
// say something the page does not. A page URL asked for with
// Accept: text/markdown answers with the copy; the HTML answer carries
// Vary: Accept and a Link to the copy.
//
// Each copy starts with agentBlock. Keep that block STABLE. Some readers hash
// whole pages, so a block that changes (a date, a version, a count, the page's
// own URL) makes every page look changed although its text did not. The block
// is byte-identical on every page, holds only fixed endpoints, and changes
// only when one of them changes. Its only top-level key is `agent`, a mapping:
// readers strip exactly that shape before hashing (mctlhq/mctl-academy#975),
// so another top-level key would keep the block in their hash.

// agentsDirectoryURL is the MCTL-wide directory of agent-facing apps.
const agentsDirectoryURL = "https://mctl.ai/agents.json"

// markdownContentType is what every Markdown copy is served as.
const markdownContentType = "text/markdown; charset=utf-8"

// markdownCSP: a copy is text, never a document to run or frame.
const markdownCSP = "default-src 'none'; frame-ancestors 'none'; sandbox"

// llmsTxtPath is the agent index; every copy points to it.
const llmsTxtPath = "/llms.txt"

// llmsDescribedBy is the Link header every copy carries.
const llmsDescribedBy = `<` + llmsTxtPath + `>; rel="describedby"; type="text/plain"`

// siteBase is the public origin without a trailing slash; empty means
// production, as in RobotsTxt and sitemapHandler.
func siteBase(publicBaseURL string) string {
	base := strings.TrimRight(publicBaseURL, "/")
	if base == "" {
		base = "https://tg.mctl.ai"
	}
	return base
}

// mcpURL is the deployment's MCP endpoint.
func mcpURL(publicBaseURL, mcpPath string) string {
	if strings.Trim(mcpPath, "/") == "" {
		mcpPath = "/mcp"
	}
	return siteBase(publicBaseURL) + "/" + strings.TrimLeft(mcpPath, "/")
}

// agentBlock is the front matter every Markdown copy starts with; the page
// follows after one blank line. It takes only deployment-wide endpoints,
// never anything about the page; see the stability rule above.
func agentBlock(publicBaseURL, mcpPath string) string {
	return "---\n" +
		"agent:\n" +
		"  instructions: Markdown copy of an MCTL Telegram MCP page. Connect the MCP endpoint and sign in with Telegram; access is read-only unless you grant sending.\n" +
		"  index: " + siteBase(publicBaseURL) + llmsTxtPath + "\n" +
		"  mcp: " + mcpURL(publicBaseURL, mcpPath) + "\n" +
		"  apps: " + agentsDirectoryURL + "\n" +
		"---\n"
}

// markdownPath is the URL of a page's Markdown copy.
func markdownPath(pagePath string) string {
	if pagePath == PathLanding {
		return "/index.md"
	}
	return strings.TrimRight(pagePath, "/") + ".md"
}

// wantsMarkdown reports whether an Accept header lists exactly the range
// text/markdown with a q above zero. A q=0 among its parameters refuses it
// (RFC 9110 12.4.2), wherever it stands; wildcards and look-alike types
// (text/markdown-extra) do not count, so a browser's */* keeps getting HTML.
func wantsMarkdown(accept string) bool {
	for _, part := range strings.Split(accept, ",") {
		params := strings.Split(part, ";")
		if !strings.EqualFold(strings.TrimSpace(params[0]), "text/markdown") {
			continue
		}
		q := 1.0
		for _, p := range params[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
				continue
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				f = 0
			}
			q = f
		}
		if q > 0 {
			return true
		}
	}
	return false
}

// negotiateMarkdown serves a page's HTML, or its Markdown copy to a GET or
// HEAD that asks for text/markdown. The HTML answer names the copy.
func negotiateMarkdown(page, mdCopy http.Handler, mdPath string) http.Handler {
	link := `<` + mdPath + `>; rel="alternate"; type="text/markdown"`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && wantsMarkdown(r.Header.Get("Accept")) {
			mdCopy.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Add("Vary", "Accept")
		h.Add("Link", link)
		page.ServeHTTP(w, r)
	})
}

// bufferedResponse captures a page handler's answer in memory.
type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

func (b *bufferedResponse) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}

// renderPage runs a page handler for its own path and returns the HTML it
// serves to a browser.
func renderPage(r *http.Request, page http.Handler, pagePath string) ([]byte, error) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, pagePath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html")
	rec := &bufferedResponse{header: http.Header{}}
	page.ServeHTTP(rec, req)
	if rec.status != http.StatusOK {
		return nil, fmt.Errorf("render %s: status %d", pagePath, rec.status)
	}
	if ct := rec.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		return nil, fmt.Errorf("render %s: content type %q", pagePath, ct)
	}
	return rec.body.Bytes(), nil
}

// pageMarkdown renders the page and converts it, without the agent block.
func pageMarkdown(r *http.Request, page http.Handler, pagePath, base string) (string, error) {
	src, err := renderPage(r, page, pagePath)
	if err != nil {
		return "", err
	}
	return htmlToMarkdown(src, base)
}

// markdownCopy serves the Markdown copy of the page at pagePath.
func markdownCopy(page http.Handler, pagePath, publicBaseURL, mcpPath string) http.Handler {
	block := agentBlock(publicBaseURL, mcpPath)
	base := siteBase(publicBaseURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Robots-Tag", markdownNoIndex)
		h.Set("Cache-Control", "no-store")
		h.Add("Vary", "Accept")
		md, err := pageMarkdown(r, page, pagePath, base)
		if err != nil {
			http.Error(w, "render markdown copy", http.StatusInternalServerError)
			return
		}
		h.Set("Content-Type", markdownContentType)
		h.Set("Content-Security-Policy", markdownCSP)
		h.Set("Link", llmsDescribedBy)
		_, _ = w.Write([]byte(block + "\n" + md))
	})
}

// ---- HTML to Markdown ------------------------------------------------------

// skipTags carry no reading text outside a browser: scripts, controls,
// navigation and media.
var skipTags = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Template: true, atom.Noscript: true,
	atom.Svg: true, atom.Canvas: true, atom.Button: true, atom.Input: true,
	atom.Textarea: true, atom.Select: true, atom.Form: true, atom.Dialog: true,
	atom.Nav: true, atom.Img: true, atom.Video: true, atom.Audio: true,
	atom.Iframe: true, atom.Object: true, atom.Embed: true,
}

var blockTags = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true,
	atom.Main: true, atom.Details: true, atom.Summary: true, atom.Ul: true,
	atom.Ol: true, atom.Li: true, atom.H1: true, atom.H2: true, atom.H3: true,
	atom.H4: true, atom.H5: true, atom.H6: true, atom.Pre: true,
	atom.Blockquote: true, atom.Table: true, atom.Tr: true, atom.Dl: true,
	atom.Dt: true, atom.Dd: true, atom.Figure: true, atom.Figcaption: true,
	atom.Aside: true, atom.Header: true, atom.Footer: true, atom.Hr: true,
	atom.Fieldset: true, atom.Label: true,
}

var headingLevel = map[atom.Atom]int{
	atom.H1: 1, atom.H2: 2, atom.H3: 3, atom.H4: 4, atom.H5: 5, atom.H6: 6,
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// hiddenNode is an element a reader never sees.
func hiddenNode(n *html.Node) bool {
	if _, ok := attr(n, "hidden"); ok {
		return true
	}
	if _, ok := attr(n, "inert"); ok {
		return true
	}
	if v, _ := attr(n, "aria-hidden"); v == "true" {
		return true
	}
	v, _ := attr(n, "style")
	return strings.Contains(strings.ReplaceAll(v, " ", ""), "display:none")
}

func skipped(n *html.Node) bool {
	return n.Type == html.ElementNode && (skipTags[n.DataAtom] || hiddenNode(n))
}

func isBlock(n *html.Node) bool {
	return n.Type == html.ElementNode && blockTags[n.DataAtom]
}

var spaceRun = regexp.MustCompile(`[ \t\r\n\f]+`)

func collapse(s string) string { return strings.TrimSpace(spaceRun.ReplaceAllString(s, " ")) }

// mdSpecial escapes page text that Markdown would read as syntax, and < so
// that no text can become raw HTML in a renderer.
var mdSpecial = strings.NewReplacer(`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `<`, `\<`)

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.DataAtom == atom.Br {
			b.WriteString("\n")
			continue
		}
		b.WriteString(textOf(c))
	}
	return b.String()
}

// longestBacktickRun is the length of the longest run of ` in s.
func longestBacktickRun(s string) int {
	longest, run := 0, 0
	for _, r := range s {
		if r == '`' {
			run++
			longest = max(longest, run)
			continue
		}
		run = 0
	}
	return longest
}

// codeSpan wraps s in a code span one backtick longer than any run inside.
func codeSpan(s string) string {
	s = collapse(s)
	if s == "" {
		return ""
	}
	fence := strings.Repeat("`", longestBacktickRun(s)+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

// codeBlock fences code with at least three backticks and one more than any
// run inside.
func codeBlock(code string) string {
	fence := strings.Repeat("`", max(3, longestBacktickRun(code)+1))
	return fence + "\n" + code + "\n" + fence
}

// converter turns the <main> of a rendered page into Markdown blocks.
type converter struct {
	base string // origin that site-relative links resolve against
}

// linkTarget keeps only http(s), mailto and site-relative links ("/x", not
// "//x"); anything else (javascript:, data:, in-page anchors) keeps its
// words and drops the link.
func (c *converter) linkTarget(href string) string {
	href = strings.TrimSpace(href)
	lower := strings.ToLower(href)
	switch {
	case strings.HasPrefix(href, "/") && !strings.HasPrefix(href, "//") && !strings.HasPrefix(href, `/\`):
		href = c.base + href
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "mailto:"):
	default:
		return ""
	}
	return strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E").Replace(href)
}

// inline renders a node as inline Markdown.
func (c *converter) inline(n *html.Node) string {
	if n.Type == html.TextNode {
		return mdSpecial.Replace(n.Data)
	}
	if n.Type != html.ElementNode || skipped(n) {
		return ""
	}
	switch n.DataAtom {
	case atom.Br:
		return " "
	case atom.Code, atom.Kbd, atom.Samp:
		return codeSpan(textOf(n))
	case atom.Strong, atom.B:
		if t := collapse(c.inlineChildren(n)); t != "" {
			return "**" + t + "**"
		}
		return ""
	case atom.Em, atom.I:
		if t := collapse(c.inlineChildren(n)); t != "" {
			return "*" + t + "*"
		}
		return ""
	case atom.A:
		t := collapse(c.inlineChildren(n))
		href, _ := attr(n, "href")
		if u := c.linkTarget(href); t != "" && u != "" {
			return "[" + t + "](" + u + ")"
		}
		return t
	}
	return c.inlineChildren(n)
}

func (c *converter) inlineChildren(n *html.Node) string {
	var nodes []*html.Node
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		nodes = append(nodes, ch)
	}
	return c.inlineNodes(nodes)
}

// inlineNodes joins the inline rendering of nodes. Two elements side by side
// (a label and its value) render as separate words in the browser through
// CSS; a space keeps them apart here too.
func (c *converter) inlineNodes(nodes []*html.Node) string {
	var b strings.Builder
	prevElement := false
	for _, ch := range nodes {
		part := c.inline(ch)
		if part == "" {
			continue
		}
		element := ch.Type == html.ElementNode
		if element && prevElement && b.Len() > 0 {
			out := b.String()
			if !strings.HasSuffix(out, " ") && !strings.ContainsAny(part[:1], " .,;:!?)") {
				b.WriteString(" ")
			}
		}
		b.WriteString(part)
		prevElement = element
	}
	return b.String()
}

func hasBlockChild(n *html.Node) bool {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if isBlock(ch) && !skipped(ch) {
			return true
		}
	}
	return false
}

// blocks renders a node as a list of Markdown blocks.
func (c *converter) blocks(n *html.Node, depth int) []string {
	if n.Type != html.ElementNode || skipped(n) {
		return nil
	}
	if lvl, ok := headingLevel[n.DataAtom]; ok {
		if t := collapse(c.inlineChildren(n)); t != "" {
			return []string{strings.Repeat("#", lvl) + " " + t}
		}
		return nil
	}
	switch n.DataAtom {
	case atom.Hr:
		return []string{"---"}
	case atom.Pre:
		code := strings.Trim(textOf(n), "\n")
		if strings.TrimSpace(code) == "" {
			return nil
		}
		return []string{codeBlock(code)}
	case atom.Ul, atom.Ol:
		return c.list(n, depth)
	case atom.Table:
		return c.table(n)
	case atom.Blockquote:
		var out []string
		for _, b := range c.container(n, depth) {
			lines := strings.Split(b, "\n")
			for i, l := range lines {
				lines[i] = strings.TrimRight("> "+l, " ")
			}
			out = append(out, strings.Join(lines, "\n"))
		}
		return out
	case atom.Dt:
		if t := collapse(c.inlineChildren(n)); t != "" {
			return []string{"**" + t + "**"}
		}
		return nil
	}
	return c.container(n, depth)
}

// container renders mixed content: runs of inline children become one
// paragraph, block children render on their own.
func (c *converter) container(n *html.Node, depth int) []string {
	if !hasBlockChild(n) {
		if t := collapse(c.inlineChildren(n)); t != "" {
			return []string{t}
		}
		return nil
	}
	var out []string
	var run []*html.Node
	flush := func() {
		if t := collapse(c.inlineNodes(run)); t != "" {
			out = append(out, t)
		}
		run = run[:0]
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if isBlock(ch) {
			flush()
			out = append(out, c.blocks(ch, depth)...)
			continue
		}
		run = append(run, ch)
	}
	flush()
	return out
}

func (c *converter) list(n *html.Node, depth int) []string {
	indent := strings.Repeat("  ", depth)
	ordered := n.DataAtom == atom.Ol
	var lines []string
	i := 0
	for li := n.FirstChild; li != nil; li = li.NextSibling {
		if li.Type != html.ElementNode || li.DataAtom != atom.Li || skipped(li) {
			continue
		}
		i++
		marker := "-"
		if ordered {
			marker = strconv.Itoa(i) + "."
		}
		pad := indent + strings.Repeat(" ", len(marker)+1)
		var own []*html.Node
		var nested []string
		for ch := li.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type == html.ElementNode && (ch.DataAtom == atom.Ul || ch.DataAtom == atom.Ol) {
				nested = append(nested, c.list(ch, depth+1)...)
				continue
			}
			if ch.Type == html.ElementNode && ch.DataAtom == atom.Pre {
				// A code sample inside an item stays under the item.
				for _, b := range c.blocks(ch, depth) {
					nested = append(nested, pad+strings.ReplaceAll(b, "\n", "\n"+pad))
				}
				continue
			}
			own = append(own, ch)
		}
		text := collapse(c.inlineNodes(own))
		if text == "" && len(nested) == 0 {
			continue
		}
		lines = append(lines, indent+marker+" "+text)
		lines = append(lines, nested...)
	}
	if len(lines) == 0 {
		return nil
	}
	return []string{strings.Join(lines, "\n")}
}

func (c *converter) table(n *html.Node) []string {
	var rows [][]string
	headed := false
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type != html.ElementNode || skipped(ch) {
				continue
			}
			if ch.DataAtom != atom.Tr {
				walk(ch)
				continue
			}
			var cells []string
			th := false
			for cell := ch.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type != html.ElementNode || (cell.DataAtom != atom.Td && cell.DataAtom != atom.Th) {
					continue
				}
				th = th || cell.DataAtom == atom.Th
				cells = append(cells, strings.ReplaceAll(collapse(c.inlineChildren(cell)), "|", `\|`))
			}
			if len(rows) == 0 && th {
				headed = true
			}
			rows = append(rows, cells)
		}
	}
	walk(n)
	if len(rows) == 0 {
		return nil
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	line := func(cells []string) string {
		for len(cells) < width {
			cells = append(cells, "")
		}
		return "| " + strings.Join(cells, " | ") + " |"
	}
	var out []string
	if headed {
		out = append(out, line(rows[0]))
		rows = rows[1:]
	} else {
		out = append(out, line(nil))
	}
	sep := make([]string, width)
	for i := range sep {
		sep[i] = "---"
	}
	out = append(out, "| "+strings.Join(sep, " | ")+" |")
	for _, r := range rows {
		out = append(out, line(r))
	}
	return []string{strings.Join(out, "\n")}
}

func findMain(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == atom.Main {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if m := findMain(c); m != nil {
			return m
		}
	}
	return nil
}

// htmlToMarkdown converts the <main> element of a rendered page to Markdown.
// base is the origin site-relative links are resolved against.
func htmlToMarkdown(src []byte, base string) (string, error) {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return "", err
	}
	main := findMain(doc)
	if main == nil {
		return "", fmt.Errorf("page has no <main>")
	}
	c := &converter{base: base}
	blocks := c.container(main, 0)
	// The copy opens with the page title: an eyebrow above the <h1> is
	// decoration, not content.
	for i, b := range blocks {
		if strings.HasPrefix(b, "# ") {
			blocks = blocks[i:]
			break
		}
	}
	var out []string
	for _, b := range blocks {
		// Responsive layouts can render the same text twice in a row.
		if len(out) > 0 && out[len(out)-1] == b {
			continue
		}
		out = append(out, b)
	}
	return strings.Join(out, "\n\n") + "\n", nil
}
