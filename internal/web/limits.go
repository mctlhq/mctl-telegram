package web

import (
	_ "embed"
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
		DownloadCap:     humanBytes(f.MediaMaxBytes),
		UploadCap:       humanBytes(f.MediaUploadBytes),
		BulkCap:         humanBytes(f.BulkMediaBytes),
		BulkItems:       mcpapp.BulkMediaFetchCap,
		LocalDownload:   humanBytes(telegram.DefaultMediaDownloadMaxBytes),
		LocalUpload:     humanBytes(telegram.DefaultMediaUploadMaxBytes),
		IdleLifetime:    humanDuration(db.IdleSessionTTL),
		MaximumLifetime: humanDuration(db.AbsoluteSessionTTL),
	})
}
