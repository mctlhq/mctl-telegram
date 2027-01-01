package web

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/mctlhq/mctl-telegram/internal/ui"
)

//go:embed client_guide.html
var clientGuideHTML string

var clientGuideTmpl = ui.New("client-guide", clientGuideHTML)

func clientGuide(d PublicDeps, path string) http.HandlerFunc {
	base := strings.TrimRight(d.PublicBaseURL, "/")
	name, description := "Claude", "Add a Telegram MCP server to Claude, connect your chats with a QR code or phone and verify read access with one tool call."
	if path == PathChatGPT {
		name, description = "ChatGPT", "Set up Telegram MCP in ChatGPT on the web. Check workspace permissions, configure OAuth and test your custom app with a read-only request."
	}
	return chromePage(clientGuideTmpl, "client-guide", struct {
		ui.Data
		Client, MCPURL string
	}{
		Data: ui.Data{Title: "MCTL — Connect Telegram to " + name + " with MCP", Description: description,
			PublicBaseURL: base, CanonicalPath: path, ShowManage: d.ShowManage, NavActive: "docs"},
		Client: name, MCPURL: base + "/" + strings.TrimLeft(d.MCPPath, "/"),
	})
}
