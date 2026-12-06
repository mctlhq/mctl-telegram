package mcpui

import (
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestAudienceResource(t *testing.T) {
	r := AudienceResource()
	if r.URI != AudienceResourceURI || r.MIMEType != MIMEType {
		t.Fatalf("resource = %+v", r)
	}
	tc, ok := Contents(AudienceResourceURI)[0].(mcplib.TextResourceContents)
	if !ok || tc.Text != audienceHTML || !strings.Contains(tc.Text, "get_connect_audience_report") {
		t.Fatal("audience contents do not match the embedded document")
	}
	assertCSPEmpty(t, tc.Meta)
	for _, bad := range []string{
		"innerHTML", "insertAdjacentHTML", "outerHTML", "document.write", "eval(",
		"new Function", "fetch(", "XMLHttpRequest", "import(", "http://", "https://",
	} {
		if strings.Contains(audienceHTML, bad) {
			t.Errorf("audience.html must not contain %q", bad)
		}
	}
}
