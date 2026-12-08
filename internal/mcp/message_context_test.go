package mcp

import (
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mctlhq/mctl-telegram/internal/auth"
)

func TestMessageContextTarget(t *testing.T) {
	for _, tt := range []struct {
		args map[string]any
		peer string
	}{
		{map[string]any{"peer": "user:8511", "message_id": float64(3)}, "user:8511"},
		{map[string]any{"link": "https://t.me/alice_tg/3?single"}, "@alice_tg"},
		{map[string]any{"link": "t.me/c/8521/2/3"}, "channel:8521"},
		{map[string]any{"link": "https://t.me.evil.invalid/alice_tg/3"}, ""},
		{map[string]any{"link": "https://t.me/joinchat/3"}, ""},
		{map[string]any{"link": "https://t.me/+Alice"}, ""},
		{map[string]any{"link": "https://t.me/alice_tg/3?comment=2"}, ""},
		{map[string]any{"link": "t.me/alice_tg/3", "peer": "user:8511"}, ""},
		{map[string]any{"peer": "user:8511", "message_id": 3.5}, ""},
	} {
		peer, id, _, err := messageContextTarget(tt.args)
		if tt.peer == "" {
			if err == nil {
				t.Errorf("accepted invalid target %v", tt.args)
			}
		} else if err != nil || peer != tt.peer || id != 3 {
			t.Errorf("target %v = %q, %d, %v", tt.args, peer, id, err)
		}
	}
	for _, value := range []any{nil, -1, 11, 1.5, "2"} {
		if _, err := messageContextNumber(map[string]any{"before": value}, "before", 3, 0, 10); err == nil {
			t.Errorf("accepted invalid context size %v", value)
		}
	}
}

func TestMessageContextRefusesLocalBridge(t *testing.T) {
	store := newToolsTestStore(t)
	const telegramID = 8511
	uid := seedAccountWithMode(t, store, telegramID, "local")
	s := &Server{Store: store}
	ctx := auth.With(t.Context(), &auth.Identity{
		UserID: uid, TelegramID: telegramID, Scopes: []string{"telegram:messages:read"},
	})
	tool, handler := s.toolGetMessageContext()
	res, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: tool.Name, Arguments: map[string]any{"link": "t.me/c/8521/3"},
	}})
	if err != nil || res == nil || !res.IsError || !strings.Contains(contentText(res), "Local Bridge mode") {
		t.Fatalf("expected Local Bridge refusal, got %+v, %v", res, err)
	}
}
