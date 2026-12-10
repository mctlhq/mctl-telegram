package agentworker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type ChatImageURL struct {
	URL string `json:"url"`
}

type ChatContentPart struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	ImageURL *ChatImageURL `json:"image_url,omitempty"`
}

type ChatMessage struct {
	Role         string            `json:"role"`
	Content      string            `json:"content,omitempty"`
	ContentParts []ChatContentPart `json:"-"`
	ToolCallID   string            `json:"tool_call_id,omitempty"`
	ToolCalls    []ToolCall        `json:"tool_calls,omitempty"`
}

// MarshalJSON serializes Content as a multimodal parts array when ContentParts
// is populated, preserving the plain string wire format for all text messages.
func (m ChatMessage) MarshalJSON() ([]byte, error) {
	if len(m.ContentParts) > 0 {
		return json.Marshal(struct {
			Role       string            `json:"role"`
			Content    []ChatContentPart `json:"content"`
			ToolCallID string            `json:"tool_call_id,omitempty"`
			ToolCalls  []ToolCall        `json:"tool_calls,omitempty"`
		}{
			Role:       m.Role,
			Content:    m.ContentParts,
			ToolCallID: m.ToolCallID,
			ToolCalls:  m.ToolCalls,
		})
	}
	type plainChatMessage struct {
		Role       string     `json:"role"`
		Content    string     `json:"content,omitempty"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
		ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	}
	return json.Marshal(plainChatMessage{
		Role:       m.Role,
		Content:    m.Content,
		ToolCallID: m.ToolCallID,
		ToolCalls:  m.ToolCalls,
	})
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

func (t ToolCall) MarshalJSON() ([]byte, error) {
	type fn struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	return json.Marshal(struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function fn     `json:"function"`
	}{ID: t.ID, Type: "function", Function: fn{Name: t.Name, Arguments: t.Arguments}})
}

func (t *ToolCall) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID       string `json:"id"`
		Function struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	t.ID, t.Name = raw.ID, raw.Function.Name
	if len(raw.Function.Arguments) == 0 || string(raw.Function.Arguments) == "null" {
		t.Arguments = "{}"
		return nil
	}
	var s string
	if err := json.Unmarshal(raw.Function.Arguments, &s); err == nil {
		t.Arguments = s
		return nil
	}
	// Some OpenAI-compatible providers return an object here even though the
	// OpenAI wire contract says this is a JSON string. Preserve the object as
	// compact JSON rather than rejecting an otherwise usable tool call.
	var v any
	if err := json.Unmarshal(raw.Function.Arguments, &v); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	t.Arguments = string(b)
	return nil
}

type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	// The detail objects are optional in the OpenAI-compatible shape. They
	// feed telemetry only; Prices.Cost ignores them.
	PromptTokensDetails     *PromptTokensDetails     `json:"prompt_tokens_details,omitempty"`
	CompletionTokensDetails *CompletionTokensDetails `json:"completion_tokens_details,omitempty"`
}

// PromptTokensDetails is usage.prompt_tokens_details.
type PromptTokensDetails struct {
	CachedTokens *int `json:"cached_tokens"`
}

// CompletionTokensDetails is usage.completion_tokens_details.
type CompletionTokensDetails struct {
	ReasoningTokens *int `json:"reasoning_tokens"`
}

// CachedTokens is the provider's cached input token count, and false when
// the provider did not supply a usable one (absent or negative): unknown,
// never zero.
func (u ChatUsage) CachedTokens() (int, bool) {
	if u.PromptTokensDetails == nil || u.PromptTokensDetails.CachedTokens == nil || *u.PromptTokensDetails.CachedTokens < 0 {
		return 0, false
	}
	return *u.PromptTokensDetails.CachedTokens, true
}

// ReasoningTokens is the provider's reasoning token count, and false when
// the provider did not supply a usable one.
func (u ChatUsage) ReasoningTokens() (int, bool) {
	if u.CompletionTokensDetails == nil || u.CompletionTokensDetails.ReasoningTokens == nil || *u.CompletionTokensDetails.ReasoningTokens < 0 {
		return 0, false
	}
	return *u.CompletionTokensDetails.ReasoningTokens, true
}

// paMaxModelBytes bounds a returned model string.
const paMaxModelBytes = 128

// paSafeModel returns a provider-returned model id when it is printable
// ASCII of at most paMaxModelBytes, and "" otherwise. The provider is not
// trusted: the string reaches a log field, never a metric label.
func paSafeModel(m string) string {
	if m == "" || len(m) > paMaxModelBytes {
		return ""
	}
	for i := 0; i < len(m); i++ {
		if m[i] < 0x20 || m[i] > 0x7e {
			return ""
		}
	}
	return m
}

type ChatResult struct {
	Message ChatMessage
	Usage   ChatUsage
	// UsageReported is false when the provider omitted "usage" or reported
	// zero tokens for both directions; a real completion always bills at
	// least one prompt token, so that shape means "unknown spend", not "free".
	UsageReported bool
	FinishReason  string
	// ReturnedModel is the sanitized top-level "model" of the provider's
	// answer, "" when absent or unusable. It is never replaced by the
	// configured model.
	ReturnedModel string
}

// providerErrorExcerptBytes bounds the response-body excerpt kept in a
// ProviderError.
const providerErrorExcerptBytes = 512

// ProviderError carries transport metadata and a short, sanitized excerpt of
// the provider's RESPONSE body, so that a 4xx is diagnosable from the worker
// log. The excerpt is single-line, control characters stripped, at most
// providerErrorExcerptBytes. It is never built from the request: request
// bodies, headers and the API key are not part of it. A provider may echo
// request content in its error text, which is why the excerpt is bounded.
type ProviderError struct {
	Status     int
	RetryAfter time.Duration
	Excerpt    string
}

func (e *ProviderError) Error() string {
	if e.Excerpt == "" {
		return fmt.Sprintf("openai provider returned HTTP %d", e.Status)
	}
	return fmt.Sprintf("openai provider returned HTTP %d: %s", e.Status, e.Excerpt)
}

// sanitizeExcerpt turns raw response bytes into a bounded single line:
// control characters and line breaks become spaces, runs of spaces collapse,
// invalid UTF-8 is dropped, and the result is cut to max bytes on a rune
// boundary.
func sanitizeExcerpt(raw []byte, max int) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToValidUTF8(string(raw), "") {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		if b.Len()+utf8.RuneLen(r) > max {
			break
		}
		b.WriteRune(r)
		space = false
	}
	return strings.TrimSpace(b.String())
}

type OpenAIClient struct {
	BaseURL      string
	APIKey       string
	GatewayToken string
	Model        string
	UserAgent    string
	// MaxOutputTokens, when positive, is sent as max_tokens, so that the cost of
	// the one turn that can pass the job budget is bounded. Zero omits it.
	MaxOutputTokens int
	// ExtraBody holds additional top-level request fields (for example
	// provider thinking settings), validated by ParseExtraBody. It is merged
	// into every request, streaming or not. The worker's own fields always
	// win: post refuses to send a body whose extra keys collide with them.
	ExtraBody map[string]json.RawMessage
	HTTP      *http.Client
}

// reservedBodyKeys are the request fields the client sets itself. They carry
// the tool set (from the signed claim) and the budget caps (worker config), so
// AGENT_OPENAI_EXTRA_BODY must never override them.
var reservedBodyKeys = []string{"model", "messages", "tools", "tool_choice", "stream", "stream_options", "max_tokens"}

func isReservedBodyKey(k string) bool {
	for _, r := range reservedBodyKeys {
		if strings.EqualFold(k, r) {
			return true
		}
	}
	return false
}

// ParseExtraBody validates a JSON object of extra chat-completions fields.
// Empty input means none. Errors name the problem but never echo the value,
// which may carry provider settings.
func ParseExtraBody(raw string) (map[string]json.RawMessage, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("must be a JSON object")
	}
	if m == nil {
		// "null" decodes to a nil map without error.
		return nil, fmt.Errorf("must be a JSON object")
	}
	for k := range m {
		if strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("must not contain an empty key")
		}
		if isReservedBodyKey(k) {
			return nil, fmt.Errorf("must not set the worker-controlled field %q", k)
		}
	}
	if len(m) == 0 {
		return nil, nil
	}
	return m, nil
}

// ExtraBodyKeys returns the sorted key names, safe to log (never the values).
func ExtraBodyKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// mergeExtraBody adds extra's top-level keys to an encoded request body.
func mergeExtraBody(body []byte, extra map[string]json.RawMessage) ([]byte, error) {
	if len(extra) == 0 {
		return body, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, err
	}
	for k, v := range extra {
		if isReservedBodyKey(k) {
			return nil, fmt.Errorf("extra body key %q is reserved", k)
		}
		m[k] = v
	}
	return json.Marshal(m)
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters"`
}

// Chat performs one non-streaming OpenAI-compatible chat-completions request.
// Only a bounded, sanitized excerpt of a non-2xx response body is kept (see
// ProviderError); the rest is drained for connection reuse.
func (c *OpenAIClient) Chat(ctx context.Context, msgs []ChatMessage, tools []toolDef) (*ChatResult, error) {
	wireTools := make([]openAITool, 0, len(tools))
	for _, d := range tools {
		wireTools = append(wireTools, openAITool{Type: "function", Function: openAIFunction{
			Name: d.Tool.Name, Description: d.Tool.Description, Parameters: d.Tool.InputSchema,
		}})
	}
	return c.chat(ctx, msgs, wireTools)
}

// chat sends one request with the given wire tools. tool_choice is only
// sent with at least one tool: providers refuse it on a request without
// tools.
func (c *OpenAIClient) chat(ctx context.Context, msgs []ChatMessage, wireTools []openAITool) (*ChatResult, error) {
	resp, err := c.post(ctx, msgs, wireTools, false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct {
			Message      ChatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
		} `json:"choices"`
		Usage *ChatUsage `json:"usage"`
		Model string     `json:"model"`
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 8<<20))
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("decode chat response: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("decode chat response: no choices")
	}
	res := &ChatResult{Message: out.Choices[0].Message, FinishReason: out.Choices[0].FinishReason, ReturnedModel: paSafeModel(out.Model)}
	if out.Usage != nil {
		res.Usage = *out.Usage
		res.UsageReported = out.Usage.PromptTokens > 0 || out.Usage.CompletionTokens > 0
	}
	return res, nil
}

// post sends the chat request and returns a 2xx response, whose body the
// caller closes. A non-2xx answer is a *ProviderError; its body is drained
// and never kept.
func (c *OpenAIClient) post(ctx context.Context, msgs []ChatMessage, wireTools []openAITool, stream bool) (*http.Response, error) {
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	toolChoice := ""
	if len(wireTools) > 0 {
		toolChoice = "auto"
	}
	type streamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	}
	var opts *streamOptions
	if stream {
		opts = &streamOptions{IncludeUsage: true}
	}
	body, err := json.Marshal(struct {
		Model         string         `json:"model"`
		Messages      []ChatMessage  `json:"messages"`
		Tools         []openAITool   `json:"tools,omitempty"`
		ToolChoice    string         `json:"tool_choice,omitempty"`
		Stream        bool           `json:"stream"`
		MaxTokens     int            `json:"max_tokens,omitempty"`
		StreamOptions *streamOptions `json:"stream_options,omitempty"`
	}{Model: c.Model, Messages: msgs, Tools: wireTools, ToolChoice: toolChoice, Stream: stream, MaxTokens: c.MaxOutputTokens, StreamOptions: opts})
	if err != nil {
		return nil, fmt.Errorf("encode chat request: %w", err)
	}
	if body, err = mergeExtraBody(body, c.ExtraBody); err != nil {
		return nil, fmt.Errorf("encode chat request: %w", err)
	}
	url := strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build chat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("cf-aig-collect-log", "false")
	req.Header.Set("cf-aig-skip-cache", "true")
	if c.GatewayToken != "" {
		req.Header.Set("cf-aig-authorization", "Bearer "+c.GatewayToken)
	}
	userAgent := strings.TrimSpace(c.UserAgent)
	if userAgent == "" {
		userAgent = "mctl-telegram-agent-worker"
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("chat request: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		return nil, &ProviderError{Status: resp.StatusCode, RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()), Excerpt: sanitizeExcerpt(raw, providerErrorExcerptBytes)}
	}
	return resp, nil
}

func parseRetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if sec, err := strconv.Atoi(raw); err == nil && sec >= 0 {
		return time.Duration(sec) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil && t.After(now) {
		return t.Sub(now)
	}
	return 0
}
