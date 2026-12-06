package main

import (
	"log/slog"
	"net/http"
	"strings"
	"unicode"
)

// ChatGPT marks entities in its answers with private-use code points
// (U+E000 <label> U+E001, e.g. U+E000 "DIL0" U+E001). A user who copies the
// server URL from such an answer saves it with those invisible characters
// appended, so every MCP request goes to "/mcp" + U+E000 "DIL0" U+E001 ...
// and gets a 404, although OAuth (discovered at the origin) succeeded.
// Seen 2026-11-28 in a support report.
//
// canonicalMCPPath serves such a request as if it had been sent to the
// clean path. It only touches a path that is exactly mcpPath, or the
// protected-resource metadata alias for it, followed by a suffix made solely
// of invisible characters: private-use (Co), format (Cf: zero-width, BOM),
// non-ASCII white space, and short ASCII labels enclosed in a U+E000 ... U+E001
// pair. The suffix must contain at least one such invisible rune, so "/mcpx",
// "/mcp/x" or "/mcp " are left alone and still 404.
func canonicalMCPPath(mcpPath string, next http.Handler) http.Handler {
	if strings.Trim(mcpPath, "/") == "" {
		return next
	}
	targets := []string{"/.well-known/oauth-protected-resource" + mcpPath, mcpPath}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, target := range targets {
			suffix, ok := strings.CutPrefix(r.URL.Path, target)
			if !ok || suffix == "" || !invisibleSuffix(suffix) {
				continue
			}
			slog.Warn("mcp path: served a path with an invisible suffix as the clean path",
				"method", r.Method, "path", target, "suffix_runes", len([]rune(suffix)))
			r2 := r.Clone(r.Context())
			r2.URL.Path = target
			r2.URL.RawPath = ""
			r2.RequestURI = r2.URL.RequestURI()
			r = r2
			break
		}
		next.ServeHTTP(w, r)
	})
}

const (
	entityOpen  = '\ue000'
	entityClose = '\ue001'
	// longest ASCII label accepted between the entity markers
	maxEntityLabel = 16
)

func invisibleSuffix(s string) bool {
	sawInvisible := false
	inEntity := false
	label := 0
	for _, r := range s {
		switch {
		case r == entityOpen:
			if inEntity {
				return false
			}
			inEntity, label, sawInvisible = true, 0, true
		case r == entityClose:
			if !inEntity {
				return false
			}
			inEntity = false
		case inEntity && r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			label++
			if label > maxEntityLabel {
				return false
			}
		case unicode.Is(unicode.Co, r) || unicode.Is(unicode.Cf, r):
			sawInvisible = true
		case r > unicode.MaxASCII && unicode.IsSpace(r):
			sawInvisible = true
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			// ASCII white space from a paste: allowed, but not enough on its own
		default:
			return false
		}
	}
	return sawInvisible && !inEntity
}
