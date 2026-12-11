package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/mctlhq/mctl-telegram/internal/audit"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

const dialogStateTestPeer = "user:7120"

func TestSetDialogState(t *testing.T) {
	for _, tc := range []struct {
		name, action, refusal string
		configure             func(*testing.T, *Server, *auth.Identity)
		rpcErr                error
	}{
		{name: "archive", action: "archive"},
		{name: "retry unmute", action: "unmute"},
		{name: "invalid action", action: "toggle", refusal: "action must be"},
		{name: "send disabled", action: "mute", refusal: reasonSendDisabled},
		{name: "no send scope", action: "mute", refusal: "identity missing", configure: func(_ *testing.T, _ *Server, id *auth.Identity) {
			id.Scopes = []string{"telegram:messages:read"}
		}},
		{name: "peer budget exhausted", action: "mute", refusal: "per-peer set_dialog_state rate limit", configure: func(t *testing.T, s *Server, id *auth.Identity) {
			key := dialogStateLimiterPrefix + telegram.PeerLimitKey(dialogStateTestPeer)
			if !s.Limiter.AllowPeerN(id, key, audit.PeerSendCap, audit.PeerSendCap, audit.PeerWindow) {
				t.Fatal("could not drain the dialog state budget")
			}
		}},
		{name: "peer flood hold", action: "mute", refusal: "PEER_FLOOD", configure: func(_ *testing.T, s *Server, id *auth.Identity) {
			s.Limiter.HoldWrites(id.UserID, audit.PeerFloodHold)
		}},
		{name: "local bridge", action: "mute", refusal: "Local Bridge accounts", configure: func(t *testing.T, s *Server, id *auth.Identity) {
			if _, err := s.Store.SetAccountMode(context.Background(), id.UserID, db.ModeLocal); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "Telegram failure", action: "unarchive", rpcErr: errors.New("Telegram write failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, id := markReadServer(t, tc.name != "send disabled")
			if tc.configure != nil {
				tc.configure(t, s, id)
			}
			calls := 0
			s.setDialogState = func(_ context.Context, userID int64, gotPeer, action string) error {
				calls++
				if userID != id.UserID || gotPeer != dialogStateTestPeer || action != tc.action {
					t.Fatalf("Telegram called with %d, %q, %q", userID, gotPeer, action)
				}
				return tc.rpcErr
			}
			_, handler := s.toolSetDialogState()
			ctx := auth.With(context.Background(), id)
			req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Name: "set_dialog_state", Arguments: map[string]any{"peer": dialogStateTestPeer, "action": tc.action}}}
			res, err := handler(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if tc.refusal != "" {
				if !res.IsError || !strings.Contains(contentText(res), tc.refusal) || calls != 0 {
					t.Fatalf("expected %q before Telegram call, got %s (calls=%d)", tc.refusal, contentText(res), calls)
				}
				return
			}
			status := "ok"
			if tc.rpcErr != nil {
				status = "error"
			}
			if res.IsError != (tc.rpcErr != nil) || calls != 1 {
				t.Fatalf("status=%s calls=%d result=%s", status, calls, contentText(res))
			}
			if tc.name == "retry unmute" {
				res, err = handler(ctx, req)
				if err != nil || res.IsError || calls != 2 {
					t.Fatalf("retry failed (calls=%d): %v, %v", calls, res, err)
				}
			}
			rows, err := s.Store.ListAuditFor(ctx, id.UserID, 10, time.Time{})
			if err != nil || len(rows) == 0 || rows[0].ToolName != "set_dialog_state" || rows[0].Status != status {
				t.Fatalf("audit = %+v, %v; want set_dialog_state %s", rows, err, status)
			}
		})
	}
}
