package mcpui

import (
	_ "embed"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

// AudienceResourceURI is the document behind get_connect_audience_report. It
// carries a revision so a host that cached an earlier document fetches the new
// one; bump it when the document changes after a release.
const AudienceResourceURI = "ui://mctl-telegram/audience-1.html"

//go:embed audience.html
var audienceHTML string

// AudienceResource is the MCP Apps resource for the sign-in audience report.
// The document holds no data of its own: figures arrive only through the
// scope-checked tool.
func AudienceResource() mcplib.Resource {
	return mcplib.Resource{
		URI: AudienceResourceURI, Name: "telegram-connect-audience", Title: "Sign-in audience",
		Description: "Monthly completed sign-ins by country and by browser language",
		MIMEType:    MIMEType, Meta: mcplib.NewMetaFromMap(uiResourceMeta()),
	}
}
