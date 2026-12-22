package web

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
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

// splitUnquoted splits s on sep wherever sep is outside a quoted string
// (RFC 9110 5.6.4: a quoted-string may hold commas and semicolons, and a
// backslash quotes the next character).
func splitUnquoted(s string, sep byte) []string {
	var out []string
	inQuote, escaped, last := false, false, 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case escaped:
			escaped = false
		case inQuote && ch == '\\':
			escaped = true
		case ch == '"':
			inQuote = !inQuote
		case !inQuote && ch == sep:
			out = append(out, s[last:i])
			last = i + 1
		}
	}
	return append(out, s[last:])
}

// unquoteParam decodes a parameter value that may be a quoted-string
// (RFC 9110 5.6.4), quoted pairs included.
func unquoteParam(v string) string {
	if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
		return v
	}
	var b strings.Builder
	for i := 1; i < len(v)-1; i++ {
		if v[i] == '\\' && i+1 < len(v)-1 {
			i++
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

// markdownRangeOK reports whether the parameters of a text/markdown range
// are ones a copy satisfies. Before the weight, every media-type parameter
// must hold: charset UTF-8 (the only one copies are served in) and variant
// GFM (what the converter writes, tables included); an unknown parameter is
// a constraint the copy cannot promise, so it refuses. A weight of zero, or
// one that does not parse, refuses too; extension parameters after the
// weight are ignored.
func markdownRangeOK(params []string) bool {
	afterQ := false
	for _, p := range params {
		k, v, hasValue := strings.Cut(strings.TrimSpace(p), "=")
		k = strings.ToLower(strings.TrimSpace(k))
		v = unquoteParam(strings.TrimSpace(v))
		if k == "q" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || !(f > 0) {
				return false
			}
			afterQ = true
			continue
		}
		if afterQ || (k == "" && !hasValue) {
			continue
		}
		switch {
		case k == "charset" && (strings.EqualFold(v, "utf-8") || strings.EqualFold(v, "utf8")):
		case k == "variant" && strings.EqualFold(v, "GFM"):
		default:
			return false
		}
	}
	return true
}

// wantsMarkdown reports whether an Accept header lists exactly the range
// text/markdown, with parameters a copy satisfies (markdownRangeOK) and a
// q above zero (RFC 9110 12.4.2). Wildcards and look-alike types
// (text/markdown-extra) do not count, so a browser's */* keeps getting HTML.
// Commas and semicolons inside quoted parameter values are not separators.
func wantsMarkdown(accept string) bool {
	for _, part := range splitUnquoted(accept, ',') {
		params := splitUnquoted(part, ';')
		if strings.EqualFold(strings.TrimSpace(params[0]), "text/markdown") && markdownRangeOK(params[1:]) {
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
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && wantsMarkdown(strings.Join(r.Header.Values("Accept"), ",")) {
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
	return htmlToMarkdown(src, base, pagePath)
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
	if skipped(n) {
		return ""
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
	page *url.URL // the page's own URL; relative links resolve against it
}

// linkDestEscaper percent-encodes what would end or break a Markdown link
// destination.
var linkDestEscaper = strings.NewReplacer(
	"(", "%28", ")", "%29", "<", "%3C", ">", "%3E", `\`, "%5C",
	" ", "%20", "\t", "%09", "\n", "%0A", "\r", "%0D", "\f", "%0C", "\v", "%0B",
)

// linkTarget resolves href against the page URL and keeps only http(s),
// mailto and same-site links; anything else (javascript:, data:, a
// scheme-relative //host, in-page anchors) keeps its words and drops the
// link.
func (c *converter) linkTarget(href string) string {
	// Browsers drop tabs and newlines inside URLs and read \ as /.
	href = strings.TrimSpace(strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(href))
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	if norm := strings.ReplaceAll(href, `\`, "/"); strings.HasPrefix(norm, "//") {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
	case "":
		u = c.page.ResolveReference(u)
	default:
		return ""
	}
	return linkDestEscaper.Replace(u.String())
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

var orderedMarker = regexp.MustCompile(`^(\d{1,9})([.)])`)

// escapeLineStart keeps paragraph text from reading as block syntax: a
// heading, quote, list marker, thematic break, setext underline, table or
// fence at the start of the line. (*, _ and ` are escaped everywhere.)
func escapeLineStart(t string) string {
	if t == "" {
		return t
	}
	if strings.ContainsRune("#>+-=|~", rune(t[0])) {
		return `\` + t
	}
	return orderedMarker.ReplaceAllString(t, `$1\$2`)
}

// blocks renders a node as a list of Markdown blocks.
func (c *converter) blocks(n *html.Node) []string {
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
		return c.list(n)
	case atom.Table:
		return c.table(n)
	case atom.Blockquote:
		var out []string
		for _, b := range c.container(n) {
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
	return c.container(n)
}

// paragraph is one run of inline content as a Markdown paragraph.
func (c *converter) paragraph(nodes []*html.Node) string {
	return escapeLineStart(collapse(c.inlineNodes(nodes)))
}

// container renders mixed content: runs of inline children become one
// paragraph, block children render on their own.
func (c *converter) container(n *html.Node) []string {
	var out []string
	var run []*html.Node
	flush := func() {
		if t := c.paragraph(run); t != "" {
			out = append(out, t)
		}
		run = run[:0]
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if isBlock(ch) {
			flush()
			out = append(out, c.blocks(ch)...)
			continue
		}
		run = append(run, ch)
	}
	flush()
	return out
}

// list renders a list. An item's first paragraph follows its marker; the
// rest of the item (nested lists, code, a list wrapped in a <div>) renders
// as blocks indented to the item's content column, so it stays inside the
// item at any depth (CommonMark: the width of the marker plus one space).
func (c *converter) list(n *html.Node) []string {
	ordered := n.DataAtom == atom.Ol
	var items []string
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
		parts := c.container(li)
		if len(parts) == 0 {
			continue
		}
		pad := strings.Repeat(" ", len(marker)+1)
		head, rest := parts[0], parts[1:]
		if !isParagraph(head) {
			// The item opens with a block: keep the marker line empty.
			head, rest = "", parts
		}
		lines := []string{marker + " " + indentLines(head, pad)}
		if head == "" {
			lines[0] = marker
		}
		for _, b := range rest {
			if isParagraph(b) {
				// A blank line, so it is a paragraph of its own rather
				// than a lazy continuation of the one above.
				lines = append(lines, "")
			}
			lines = append(lines, pad+indentLines(b, pad))
		}
		items = append(items, strings.Join(lines, "\n"))
	}
	if len(items) == 0 {
		return nil
	}
	return []string{strings.Join(items, "\n")}
}

// isParagraph reports whether a rendered block is plain paragraph text
// rather than a list, code block, table, heading or quote.
func isParagraph(b string) bool {
	return !(strings.HasPrefix(b, "```") || strings.HasPrefix(b, "|") || strings.HasPrefix(b, "#") ||
		strings.HasPrefix(b, "- ") || b == "-" || orderedMarker.MatchString(b) || strings.HasPrefix(b, ">") ||
		b == "---")
}

// indentLines indents every line of b after the first.
func indentLines(b, pad string) string {
	lines := strings.Split(b, "\n")
	for j := 1; j < len(lines); j++ {
		if lines[j] != "" {
			lines[j] = pad + lines[j]
		}
	}
	return strings.Join(lines, "\n")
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
				if cell.Type != html.ElementNode || (cell.DataAtom != atom.Td && cell.DataAtom != atom.Th) || skipped(cell) {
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
// Links resolve against base+pagePath, the page's own URL.
func htmlToMarkdown(src []byte, base, pagePath string) (string, error) {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return "", err
	}
	main := findMain(doc)
	if main == nil {
		return "", fmt.Errorf("page has no <main>")
	}
	page, err := url.Parse(base + pagePath)
	if err != nil {
		return "", err
	}
	c := &converter{page: page}
	blocks := c.container(main)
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
