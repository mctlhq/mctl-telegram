package mcp

import (
	"context"
	"errors"
	"strings"
	"time"

	gotdtelegram "github.com/gotd/td/telegram"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

const dialogStateLimiterPrefix = "dialog-state|"

type dialogSettingResult struct {
	Peer   string `json:"peer"`
	Action string `json:"action"`
}

func (s *Server) toolSetDialogState() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("set_dialog_state",
		mcplib.WithTitleAnnotation("Set Telegram Chat Archive or Mute State"),
		mcplib.WithReadOnlyHintAnnotation(false),
		mcplib.WithDestructiveHintAnnotation(true),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[dialogSettingResult](),
		mcplib.WithDescription("Archive, unarchive, mute indefinitely, or unmute one chat for your Telegram account. Each action sets a target state and can be retried. Requires real sending to be enabled for your account. Local Bridge accounts are unsupported."),
		mcplib.WithString("peer", mcplib.Required(), mcplib.Description("Chat to update, as list_dialogs shows it.")),
		mcplib.WithString("action", mcplib.Required(), mcplib.Enum("archive", "unarchive", "mute", "unmute"), mcplib.Description("Target archive or mute state.")),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		args := req.GetArguments()
		peer := strings.TrimSpace(stringArg(args, "peer", ""))
		action := stringArg(args, "action", "")
		if peer == "" {
			return mcplib.NewToolResultError("peer is required"), nil
		}
		switch action {
		case "archive", "unarchive", "mute", "unmute":
		default:
			return mcplib.NewToolResultError("action must be archive, unarchive, mute, or unmute"), nil
		}
		canSend, reason := evaluateSendGate(ctx, s.Store, id, s.AllowSend, s.reviewerGateFor("set_dialog_state", peer))
		if !canSend {
			return mcplib.NewToolResultError("set_dialog_state blocked: " + s.withSendDisabledHint(id, reason)), nil
		}
		peerRedacted := telegram.RedactPeer(peer)
		if blocked, reason := evaluateDialogWriteLimiter(s.Limiter, id, peer, "set_dialog_state", dialogStateLimiterPrefix); blocked {
			s.auditRefusal(ctx, id, "set_dialog_state:rate_limited", peerRedacted, errors.New(reason), startedAt, limiterRefusalReason(reason))
			return mcplib.NewToolResultError(reason), nil
		}
		if s.isLocalBridgeAccount(ctx, id.UserID) {
			return mcplib.NewToolResultError("set_dialog_state is not supported for Local Bridge accounts"), nil
		}
		err := s.setDialogStateFn(ctx, id.UserID, peer, action)
		s.audit(ctx, id, "set_dialog_state", peerRedacted, err, startedAt)
		if err != nil {
			return borrowErrResult(ctx, "set_dialog_state", err), nil
		}
		return jsonResult(dialogSettingResult{Peer: peer, Action: action})
	}
	return tool, handler
}

func (s *Server) setDialogStateFn(ctx context.Context, userID int64, peer, action string) error {
	if s.setDialogState != nil {
		return s.setDialogState(ctx, userID, peer, action)
	}
	return s.borrowWithRetry(ctx, "set_dialog_state", userID, func(ctx context.Context, c *gotdtelegram.Client) error {
		return telegram.SetDialogSetting(ctx, c, peer, action, s.PeerCache, userID)
	})
}
