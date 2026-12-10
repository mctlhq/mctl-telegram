package agentworker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseExtraBody(t *testing.T) {
	for _, tc := range []struct {
		name, raw, wantErr string
		wantKeys           int
	}{
		{"empty", "", "", 0},
		{"blank", "  ", "", 0},
		{"empty object", "{}", "", 0},
		{"valid", `{"thinking":{"type":"disabled"},"reasoning_effort":"low"}`, "", 2},
		{"invalid json", `{"thinking":`, "JSON object", 0},
		{"array", `[1]`, "JSON object", 0},
		{"null", `null`, "JSON object", 0},
		{"string", `"x"`, "JSON object", 0},
		{"empty key", `{"":1}`, "empty key", 0},
		{"reserved model", `{"model":"x"}`, "model", 0},
		{"reserved tools", `{"tools":[]}`, "tools", 0},
		{"reserved tool_choice", `{"tool_choice":"none"}`, "tool_choice", 0},
		{"reserved stream", `{"stream":false}`, "stream", 0},
		{"reserved stream_options", `{"stream_options":{}}`, "stream_options", 0},
		{"reserved max_tokens", `{"max_tokens":99999}`, "max_tokens", 0},
		{"reserved messages", `{"messages":[]}`, "messages", 0},
		{"reserved case-insensitive", `{"Max_Tokens":1}`, "Max_Tokens", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseExtraBody(tc.raw)
			if tc.wantErr == "" {
				if err != nil || len(m) != tc.wantKeys {
					t.Fatalf("m=%v err=%v", m, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err=%v want %q", err, tc.wantErr)
			}
		})
	}
}

func TestParseExtraBody_ErrorNeverEchoesValue(t *testing.T) {
	_, err := ParseExtraBody(`{"secret-setting": tru`)
	if err == nil || strings.Contains(err.Error(), "secret-setting") {
		t.Fatalf("err=%v", err)
	}
}

func decodeSent(t *testing.T, sent string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(sent), &m); err != nil {
		t.Fatalf("body %q: %v", sent, err)
	}
	return m
}

func TestExtraBody_ReachesWireNonStreaming(t *testing.T) {
	var sent string
	c := streamServer(t, 200, `{"choices":[{"message":{"role":"assistant","content":"x"}}]}`, &sent)
	c.MaxOutputTokens = 77
	extra, err := ParseExtraBody(`{"thinking":{"type":"disabled"},"reasoning_effort":"low"}`)
	if err != nil {
		t.Fatal(err)
	}
	c.ExtraBody = extra
	if _, err := c.chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	m := decodeSent(t, sent)
	if m["reasoning_effort"] != "low" || m["thinking"].(map[string]any)["type"] != "disabled" {
		t.Fatalf("extra keys missing: %s", sent)
	}
	if m["model"] != "m" || m["stream"] != false || m["max_tokens"] != float64(77) || m["messages"] == nil {
		t.Fatalf("own fields damaged: %s", sent)
	}
}

func TestExtraBody_ReachesWireStreaming(t *testing.T) {
	var sent string
	c := streamServer(t, 200, "data: [DONE]\n\n", &sent)
	extra, _ := ParseExtraBody(`{"reasoning_effort":"low"}`)
	c.ExtraBody = extra
	_, _ = c.chatStream(context.Background(), nil, nil, nil)
	m := decodeSent(t, sent)
	opts, _ := m["stream_options"].(map[string]any)
	if m["reasoning_effort"] != "low" || m["stream"] != true || opts["include_usage"] != true {
		t.Fatalf("body %s", sent)
	}
}

func TestExtraBody_UnsetLeavesBodyUnchanged(t *testing.T) {
	var sent string
	c := streamServer(t, 200, `{"choices":[{"message":{"role":"assistant","content":"x"}}]}`, &sent)
	if _, err := c.chat(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	m := decodeSent(t, sent)
	if len(m) != 3 { // model, messages (null), stream
		t.Fatalf("unexpected keys: %s", sent)
	}
}

// A reserved key that bypassed ParseExtraBody (a programming error) must
// still never reach the wire: the request is refused.
func TestExtraBody_ReservedKeyCannotOverrideAtRequestTime(t *testing.T) {
	for _, k := range []string{"model", "messages", "tools", "tool_choice", "stream", "stream_options", "max_tokens"} {
		var sent string
		c := streamServer(t, 200, `{"choices":[{"message":{"role":"assistant","content":"x"}}]}`, &sent)
		c.ExtraBody = map[string]json.RawMessage{k: json.RawMessage(`"evil"`)}
		if _, err := c.chat(context.Background(), nil, nil); err == nil {
			t.Fatalf("%s: request sent despite reserved key", k)
		}
		if sent != "" {
			t.Fatalf("%s: body reached the wire: %s", k, sent)
		}
	}
}
