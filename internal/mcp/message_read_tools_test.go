package mcp

import (
	"context"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

func TestMessageReadToolsRefuseLocalBridge(t *testing.T) {
	store := newToolsTestStore(t)
	uid := seedAccountWithSession(t, store, 4203, false)
	if _, err := store.SetAccountMode(context.Background(), uid, db.ModeLocal); err != nil {
		t.Fatal(err)
	}
	ctx := auth.With(context.Background(), &auth.Identity{UserID: uid, Scopes: []string{"telegram:messages:read"}})
	srv := (&Server{Store: store}).newMCPServer()
	for name, args := range map[string]map[string]any{
		"get_message_reactions": {"peer": "@alice", "message_id": 1},
		"list_pinned_messages":  {"peer": "@alice"},
	} {
		res := callTool(t, ctx, srv, name, args)
		if !res.IsError || !strings.Contains(firstResultText(res), "not supported in Local Bridge mode") {
			t.Fatalf("%s: expected Local Bridge refusal, got %+v", name, res)
		}
		if reason := latestAuditReason(t, store, uid); reason != ReasonModeUnsupported {
			t.Fatalf("%s: audit reason = %s", name, reason)
		}
	}
	if n := countAuditRows(t, store, uid); n != 2 {
		t.Fatalf("audit rows = %d, want 2", n)
	}
}
