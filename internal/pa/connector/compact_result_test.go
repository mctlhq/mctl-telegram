package connector

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

type testMessage struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

type testPage struct {
	Messages     []testMessage `json:"messages"`
	Notice       string        `json:"notice"`
	NextBeforeID *int64        `json:"next_before_id,omitempty"`
	Sponsored    []string      `json:"sponsored,omitempty"`
}

// serverResult is the tools/call result as a server that answers with both
// forms sends it: indented JSON as text, and the value itself.
func serverResult(t *testing.T, v any) []byte {
	t.Helper()
	text, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	res := mcplib.NewToolResultText(string(text))
	res.StructuredContent = v
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// newestFirst is a page of n messages with descending ids from top.
func newestFirst(n int, top int64, text string) testPage {
	p := testPage{Notice: "untrusted", Sponsored: []string{"ad"}}
	for i := range int64(n) {
		p.Messages = append(p.Messages, testMessage{ID: top - i, Text: text})
	}
	cursor := top - int64(n) + 1
	p.NextBeforeID = &cursor
	return p
}

func decodePage(t *testing.T, b []byte) testPage {
	t.Helper()
	var p testPage
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("not a page: %v", err)
	}
	return p
}

func TestModelResult_SendsADuplicatedValueOnce(t *testing.T) {
	// An id beyond 2^53 must survive.
	page := newestFirst(3, 9007199254740995, "<telegram-content>a & b</telegram-content>\nsecond line")
	raw := serverResult(t, page)
	out, shortened := modelResult("tg", "get_messages", raw)
	if shortened {
		t.Fatal("a page that fits was reported shortened")
	}
	if n := bytes.Count(out, []byte("second line")); n != len(page.Messages) {
		t.Fatalf("the text appears %d times", n)
	}
	if len(out)*2 > len(raw) {
		t.Fatalf("%d bytes of %d", len(out), len(raw))
	}
	if !bytes.Contains(out, []byte("<telegram-content>a & b")) {
		t.Fatalf("markup was escaped: %s", out)
	}
	if !bytes.HasPrefix(out, []byte(`{"next_before_id":9007199254740993,"notice":"untrusted","messages":[`)) {
		t.Fatalf("notice and cursor do not lead: %s", out)
	}
	got := decodePage(t, out)
	if len(got.Messages) != 3 || got.Messages[0] != page.Messages[0] || *got.NextBeforeID != *page.NextBeforeID || len(got.Sponsored) != 1 {
		t.Fatalf("value changed: %+v", got)
	}
}

func TestModelResult_LeavesOtherResultsAlone(t *testing.T) {
	same := `"content":[{"type":"text","text":"{\"a\":1}"}],"structuredContent":{"a":1}`
	for name, raw := range map[string]string{
		"different values": `{"content":[{"type":"text","text":"{\"a\":2}"}],"structuredContent":{"a":1}}`,
		"text says more":   `{"content":[{"type":"text","text":"{\"a\":1} and more"}],"structuredContent":{"a":1}}`,
		"plain text":       `{"content":[{"type":"text","text":"done"}],"structuredContent":{"a":1}}`,
		"no structured":    `{"content":[{"type":"text","text":"{\"a\":1}"}]}`,
		"two blocks":       `{"content":[{"type":"text","text":"{\"a\":1}"},{"type":"text","text":"x"}],"structuredContent":{"a":1}}`,
		"annotated block":  `{"content":[{"type":"text","text":"{\"a\":1}","annotations":{}}],"structuredContent":{"a":1}}`,
		"another block":    `{"content":[{"type":"image","text":"{\"a\":1}"}],"structuredContent":{"a":1}}`,
		"a failed call":    `{"isError":true,` + same + `}`,
		"another member":   `{"_meta":{},` + same + `}`,
		"not an object":    `{"content":[{"type":"text","text":"[1]"}],"structuredContent":[1]}`,
		"not JSON":         `nonsense`,
	} {
		if out, shortened := modelResult("tg", "get_messages", []byte(raw)); string(out) != raw || shortened {
			t.Errorf("%s: %s (shortened %v)", name, out, shortened)
		}
	}
	// The control: without the extra the same result is compacted.
	if out, _ := modelResult("tg", "get_messages", []byte(`{"isError":false,`+same+`}`)); string(out) != `{"a":1}` {
		t.Errorf("control: %s", out)
	}
}

func TestModelResult_ShortensAPageByWholeMessages(t *testing.T) {
	page := newestFirst(200, 5000, strings.Repeat("ы", 500))
	out, shortened := modelResult("tg", "get_messages", serverResult(t, page))
	if !shortened || len(out) > jobs.MaxToolOutputBytes {
		t.Fatalf("shortened %v, %d bytes", shortened, len(out))
	}
	got := decodePage(t, out)
	n := len(got.Messages)
	if n < 40 || n >= 200 {
		t.Fatalf("kept %d messages", n)
	}
	// The newest are kept, whole, and the next read starts right after.
	if got.Messages[0].ID != 5000 || got.Messages[n-1] != page.Messages[n-1] || *got.NextBeforeID != page.Messages[n-1].ID {
		t.Fatalf("last %d, cursor %d", got.Messages[n-1].ID, *got.NextBeforeID)
	}
	if len(got.Sponsored) != 1 || got.Notice == "" {
		t.Fatal("a member beside the messages was lost")
	}
	// As many as fit: one more message would not.
	if one, _ := json.Marshal(page.Messages[n]); len(out)+len(one) < jobs.MaxToolOutputBytes {
		t.Fatalf("%d bytes left for a message of %d", jobs.MaxToolOutputBytes-len(out), len(one))
	}

	// The last page of a history has no cursor, but what is left out must
	// still be reachable.
	page.NextBeforeID = nil
	out, shortened = modelResult("tg", "get_messages", serverResult(t, page))
	got = decodePage(t, out)
	if !shortened || got.NextBeforeID == nil || *got.NextBeforeID != got.Messages[len(got.Messages)-1].ID {
		t.Fatalf("shortened %v, cursor %v", shortened, got.NextBeforeID)
	}
}

func TestModelResult_ShortensOnlyAPageItCanContinue(t *testing.T) {
	long := strings.Repeat("x", 2000)
	ascending := newestFirst(100, 5000, long)
	ascending.Messages[0], ascending.Messages[1] = ascending.Messages[1], ascending.Messages[0]
	for name, c := range map[string]struct {
		server, tool string
		page         testPage
	}{
		"another tool":     {"tg", "search_messages", newestFirst(100, 5000, long)},
		"another server":   {"alice", "get_messages", newestFirst(100, 5000, long)},
		"ids out of order": {"tg", "get_messages", ascending},
		"one huge message": {"tg", "get_messages", newestFirst(1, 5000, strings.Repeat("x", 2*jobs.MaxToolOutputBytes))},
		"ids not positive": {"tg", "get_messages", newestFirst(100, 50, long)},
	} {
		out, shortened := modelResult(c.server, c.tool, serverResult(t, c.page))
		if got := decodePage(t, out); shortened || len(got.Messages) != len(c.page.Messages) {
			t.Errorf("%s: shortened %v, %d messages", name, shortened, len(got.Messages))
		}
	}
	// With the first message too long on its own, it alone is kept and the
	// byte cap cuts it.
	page := newestFirst(3, 5000, strings.Repeat("x", 2*jobs.MaxToolOutputBytes))
	out, shortened := modelResult("tg", "get_messages", serverResult(t, page))
	if got := decodePage(t, out); !shortened || len(got.Messages) != 1 || *got.NextBeforeID != 5000 {
		t.Fatalf("shortened %v, %d messages", shortened, len(got.Messages))
	}
}
