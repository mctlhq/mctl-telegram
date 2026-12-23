package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// llmsAccess is how access works, in the site's own words: each line is a
// sentence of a public page's Markdown copy (TestLLMSTxt_AccessQuotesPages
// fails when a page stops saying it).
var llmsAccess = []string{
	"**Sign in with Telegram** in the browser window your client opens (Telegram's own OpenID Connect login).",
	"Every newly connected account starts read-only (`send_enabled=false`) unless its owner chooses *Read + send* on the permissions step while connecting.",
	"In read-only mode `send_message` and `send_media` return a preview and nothing is delivered, and the other write tools refuse with an error.",
	"A connection sees only the tools its scopes allow: `tools/list` is filtered by the token, and a call to any other tool is refused as an unknown tool.",
}

// llmsStripSentence is the spec's sentence on the agent block.
const llmsStripSentence = "Each copy starts with the same short front-matter block whose only key is `agent`; strip it before comparing page versions."

// pageMeta reads a rendered page's <title> (without the "MCTL — " brand
// prefix) and meta description.
func pageMeta(src []byte) (title, description string) {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return "", ""
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if title == "" {
					title = collapse(textOf(n))
				}
			case atom.Meta:
				if name, _ := attr(n, "name"); name == "description" && description == "" {
					description, _ = attr(n, "content")
					description = collapse(description)
				}
			case atom.Body:
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if t, ok := strings.CutPrefix(title, "MCTL —"); ok {
		title = strings.TrimSpace(t)
		// "MCTL — usage limits" reads as "MCTL usage limits".
		if title != "" && strings.ToLower(title[:1]) == title[:1] {
			title = "MCTL " + title
		}
	}
	return title, description
}

// llmsTxtHandler serves /llms.txt from the public route table: the indexable
// pages and their Markdown copies, so the index cannot list a page that is
// not served or miss one that is.
func llmsTxtHandler(publicBaseURL, mcpPath string, pages []publicPage) http.HandlerFunc {
	cache := newCopyCache()
	return func(w http.ResponseWriter, r *http.Request) {
		text, err := cache.get(r, func(r *http.Request) (string, error) {
			text, err := llmsTxt(r, publicBaseURL, mcpPath, pages)
			if err != nil {
				// Here, not below: once per build, not once per request.
				slog.WarnContext(r.Context(), "llms.txt render failed", "err", err)
			}
			return text, err
		})
		if err != nil {
			http.Error(w, "render llms.txt", http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(text))
	}
}

// llmsTxt builds the index. A page that fails to render fails it: a partial
// llms.txt served as 200 would read as complete.
func llmsTxt(r *http.Request, publicBaseURL, mcpPath string, pages []publicPage) (string, error) {
	base := siteBase(publicBaseURL)
	// The summary is the home page's own meta description.
	var summary string
	var list strings.Builder
	var copies []string
	for _, p := range pages {
		if !p.Index || p.Page == nil {
			continue
		}
		src, err := renderPage(r, p.Page, p.Path)
		if err != nil {
			return "", err
		}
		title, description := pageMeta(src)
		if title == "" {
			title = p.Path
		}
		if p.Path == PathLanding {
			summary = description
		}
		line := "- [" + title + "](" + base + p.Path + ")"
		if description != "" {
			line += ": " + description
		}
		list.WriteString(line + "\n")
		copies = append(copies, "- ["+title+"]("+base+markdownPath(p.Path)+")")
	}
	var b strings.Builder
	b.WriteString("# MCTL Telegram MCP\n\n")
	if summary != "" {
		b.WriteString("> " + summary + "\n\n")
	}
	b.WriteString("MCP endpoint: " + mcpURL(publicBaseURL, mcpPath) + "\n\n")
	b.WriteString("## Access\n\n")
	for _, line := range llmsAccess {
		b.WriteString("- " + line + "\n")
	}
	b.WriteString("\n## Pages\n\n")
	b.WriteString(list.String())
	b.WriteString("\n## Markdown copies\n\n")
	for _, c := range copies {
		b.WriteString(c + "\n")
	}
	b.WriteString("\nEvery page above also answers `Accept: text/markdown` with its Markdown copy. " + llmsStripSentence + "\n")
	b.WriteString("\n## MCTL apps\n\n")
	b.WriteString("- [agents.json](" + agentsDirectoryURL + ")\n")
	return b.String(), nil
}
