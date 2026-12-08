package web

import (
	_ "embed"
	"fmt"
	"net/http"
	"strings"

	"github.com/mctlhq/mctl-telegram/internal/audit"
	"github.com/mctlhq/mctl-telegram/internal/db"
	mcpapp "github.com/mctlhq/mctl-telegram/internal/mcp"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
	"github.com/mctlhq/mctl-telegram/internal/ui"
)

//go:embed limits.html
var limitsHTML string

var limitsTmpl = ui.New("limits", limitsHTML)

type limitsData struct {
	ui.Data
	PlatformFacts
	PeerRefill      string
	PeerFloodPause  string
	DownloadCap     string
	UploadCap       string
	BulkCap         string
	BulkItems       int
	LocalDownload   string
	LocalUpload     string
	IdleLifetime    string
	MaximumLifetime string
}

// Limits renders the usage limits of this deployment at /limits.
func Limits(publicBaseURL string, showManage bool, f PlatformFacts) http.HandlerFunc {
	return chromePage(limitsTmpl, "limits", limitsData{
		Data: ui.Data{
			Title:         "MCTL — usage limits",
			Description:   "Telegram MCP call rates, per-chat budgets, media size caps, and hosted session lifetimes.",
			PublicBaseURL: strings.TrimRight(publicBaseURL, "/"),
			ShowManage:    showManage,
			CanonicalPath: PathLimits,
		},
		PlatformFacts:   f,
		PeerRefill:      humanDuration(f.PeerWindow),
		PeerFloodPause:  humanDuration(audit.PeerFloodHold),
		DownloadCap:     usageByteCap(f.MediaMaxBytes),
		UploadCap:       usageByteCap(f.MediaUploadBytes),
		BulkCap:         fmt.Sprintf("%d bytes", f.BulkMediaBytes),
		BulkItems:       mcpapp.BulkMediaFetchCap,
		LocalDownload:   usageByteCap(telegram.DefaultMediaDownloadMaxBytes),
		LocalUpload:     usageByteCap(telegram.DefaultMediaUploadMaxBytes),
		IdleLifetime:    humanDuration(db.IdleSessionTTL),
		MaximumLifetime: humanDuration(db.AbsoluteSessionTTL),
	})
}

func usageByteCap(n int64) string {
	if n <= 0 {
		return "Disabled by configuration"
	}
	return fmt.Sprintf("%d bytes", n)
}
