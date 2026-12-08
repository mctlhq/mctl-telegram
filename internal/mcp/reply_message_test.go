package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

func TestReplyMessageConfirmation(t *testing.T) {
	s, f, id := replyServer(t, 9320)
	s.replyMessage = func(_ context.Context, _ int64, target *telegram.ReplyTarget, messageID, topicID int) (*telegram.ReplyTarget, error) {
		if target.Ref != "user:7001" || messageID != 42 || topicID != 0 {
			t.Fatalf("message check for %s, message %d, topic %d", target.Ref, messageID, topicID)
		}
		out := *target
		out.ReplyToMessageID = messageID
		return &out, nil
	}
	_, h := s.toolDraftReply()
	res := callReplyTool(t, h, "draft_reply", id, map[string]any{
		"peer": "@alice", "text": "hi", "reply_to_message_id": float64(42),
	})
	var d draftReplyResult
	if res.IsError || json.Unmarshal([]byte(contentText(res)), &d) != nil || d.ReplyToMessageID != 42 || d.ConfirmationID == "" {
		t.Fatalf("draft_reply: %s", contentText(res))
	}
	out := sendReply(t, s, id, map[string]any{
		"confirmation_id": d.ConfirmationID, "reply_to_message_id": float64(99),
	})
	if out.IsError || !strings.Contains(contentText(out), `"reply_to_message_id": 42`) ||
		len(f.delivered) != 1 || f.delivered[0].target.ReplyToMessageID != 42 {
		t.Fatalf("send_reply: %s, deliveries: %+v", contentText(out), f.delivered)
	}
}

func TestReplyMessageDraftRefusals(t *testing.T) {
	s, f, id := replyServer(t, 9320)
	_, h := s.toolDraftReply()
	checks := 0
	s.replyMessage = func(context.Context, int64, *telegram.ReplyTarget, int, int) (*telegram.ReplyTarget, error) {
		checks++
		return nil, errors.New("reply message unreadable")
	}
	for _, invalid := range []any{nil, "42", 0, -1, 42.5, float64(1 << 31)} {
		res := callReplyTool(t, h, "draft_reply", id, map[string]any{
			"peer": "@alice", "text": "hi", "reply_to_message_id": invalid,
		})
		if !res.IsError || !strings.Contains(contentText(res), "positive whole-number message id") {
			t.Fatalf("invalid id %v: %s", invalid, contentText(res))
		}
	}
	res := callReplyTool(t, h, "draft_reply", id, map[string]any{
		"peer": "@alice", "text": "hi", "reply_to_message_id": float64(42),
	})
	if !res.IsError || !strings.Contains(contentText(res), "reply message unreadable") ||
		checks != 1 || len(s.Replies.m) != 0 || len(f.delivered) != 0 {
		t.Fatalf("unreadable target: %s, checks: %d", contentText(res), checks)
	}
}
