package agentworker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	mcplib "github.com/mark3labs/mcp-go/mcp"
)

func TestOpenAIClient_GatewayHeadersAndToolSchema(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer provider-key" {
			t.Fatalf("Authorization=%q", got)
		}
		if got := r.Header.Get("cf-aig-authorization"); got != "Bearer gateway-key" {
			t.Fatalf("cf-aig-authorization=%q", got)
		}
		if got := r.Header.Get("cf-aig-collect-log"); got != "false" {
			t.Fatalf("cf-aig-collect-log=%q", got)
		}
		if got := r.Header.Get("cf-aig-skip-cache"); got != "true" {
			t.Fatalf("cf-aig-skip-cache=%q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`))
	}))
	defer srv.Close()

	tool := mcplib.NewTool("get_event", mcplib.WithString("x", mcplib.Required()))
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "provider-key", GatewayToken: "gateway-key", Model: "model", HTTP: srv.Client()}
	out, err := c.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, []toolDef{{Tool: tool}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Usage.PromptTokens != 10 || out.Usage.CompletionTokens != 2 {
		t.Fatalf("usage=%+v", out.Usage)
	}
	if got["tool_choice"] != "auto" {
		t.Fatalf("tool_choice=%v want auto", got["tool_choice"])
	}
	if got["stream"] != false {
		t.Fatalf("stream=%v want false", got["stream"])
	}
	toolsRaw, ok := got["tools"].([]any)
	if !ok || len(toolsRaw) != 1 {
		t.Fatalf("tools=%#v", got["tools"])
	}
	fn := toolsRaw[0].(map[string]any)["function"].(map[string]any)
	params := fn["parameters"].(map[string]any)
	props := params["properties"].(map[string]any)
	if _, ok := props["x"]; !ok {
		t.Fatalf("schema lost x: %#v", params)
	}
}

func TestOpenAIClient_ProviderErrorCarriesResponseExcerptOnly(t *testing.T) {
	const reqSecret = "telegram message content must not leak"
	const apiKey = "sk-super-secret-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("{\n  \"error\": {\"message\": \"thinking.type: unknown field\x00\x07\",\n \"code\": 400}\n}"))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: apiKey, GatewayToken: "gw-token", Model: "m", HTTP: srv.Client()}
	_, err := c.Chat(context.Background(), []ChatMessage{{Role: "user", Content: reqSecret}}, nil)
	var pe *ProviderError
	if !errors.As(err, &pe) {
		t.Fatalf("err=%T %v", err, err)
	}
	if pe.Status != 400 || pe.RetryAfter != 3*time.Second {
		t.Fatalf("provider error=%+v", pe)
	}
	msg := err.Error()
	if !strings.Contains(msg, "HTTP 400") || !strings.Contains(msg, "thinking.type: unknown field") {
		t.Fatalf("error lacks the response excerpt: %q", msg)
	}
	if strings.ContainsAny(msg, "\n\r\x00\x07") {
		t.Fatalf("excerpt is not a clean single line: %q", msg)
	}
	for _, leak := range []string{reqSecret, apiKey, "gw-token", "Bearer"} {
		if strings.Contains(msg, leak) {
			t.Fatalf("error leaked request data %q: %q", leak, msg)
		}
	}
}

func TestOpenAIClient_ProviderErrorExcerptIsBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("e\u00e9 ", 2000)))
	}))
	defer srv.Close()
	c := &OpenAIClient{BaseURL: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
	_, err := c.Chat(context.Background(), nil, nil)
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Status != 500 {
		t.Fatalf("err=%v", err)
	}
	if len(pe.Excerpt) == 0 || len(pe.Excerpt) > providerErrorExcerptBytes || !utf8.ValidString(pe.Excerpt) {
		t.Fatalf("excerpt len=%d valid=%v", len(pe.Excerpt), utf8.ValidString(pe.Excerpt))
	}
}

func TestToolCall_ObjectArgumentsAreAccepted(t *testing.T) {
	var tc ToolCall
	if err := json.Unmarshal([]byte(`{"id":"1","type":"function","function":{"name":"x","arguments":{"a":1}}}`), &tc); err != nil {
		t.Fatal(err)
	}
	if tc.Name != "x" || tc.Arguments != `{"a":1}` {
		t.Fatalf("tool call=%+v", tc)
	}
}

// The job budget is checked after a turn, so max_tokens is what bounds the turn
// that passes it. Unset, the field must be absent, not zero.
func TestOpenAIClient_MaxOutputTokens(t *testing.T) {
	for _, tc := range []struct {
		set  int
		want any
	}{{4096, float64(4096)}, {0, nil}} {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
		}))
		c := &OpenAIClient{BaseURL: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client(), MaxOutputTokens: tc.set}
		_, err := c.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, nil)
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got["max_tokens"] != tc.want {
			t.Fatalf("set %d: max_tokens = %v, want %v", tc.set, got["max_tokens"], tc.want)
		}
	}
}

// TestOpenAIClient_ChatPA: the PA call sends exactly the claim's tools,
// with the pinned schema as the parameters, and tool_choice only when
// there is a tool (providers refuse it on a request without tools).
func TestOpenAIClient_ChatPA(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tools []PAModelTool
	}{
		{"no tools", nil},
		{"one tool", []PAModelTool{{Name: "tg__list_dialogs", Description: "List dialogs.", Parameters: json.RawMessage(`{"type":"object"}`)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]json.RawMessage
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
			}))
			defer srv.Close()
			c := &OpenAIClient{BaseURL: srv.URL, APIKey: "k", Model: "m", HTTP: srv.Client()}
			if _, err := c.ChatPA(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}}, tc.tools); err != nil {
				t.Fatal(err)
			}
			choice, hasChoice := got["tool_choice"]
			tools, hasTools := got["tools"]
			if len(tc.tools) == 0 {
				if hasChoice || hasTools {
					t.Fatalf("tool_choice %s, tools %s on a request without tools", choice, tools)
				}
				return
			}
			if string(choice) != `"auto"` ||
				string(tools) != `[{"type":"function","function":{"name":"tg__list_dialogs","description":"List dialogs.","parameters":{"type":"object"}}}]` {
				t.Fatalf("tool_choice %s, tools %s", choice, tools)
			}
		})
	}
}
