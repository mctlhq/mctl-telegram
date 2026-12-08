package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	gotdtelegram "github.com/gotd/td/telegram"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/broadcast"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

// draft_reply and send_reply are the core-reply profile's write path
// (docs/design/core-profiles.md). They are profile-only tools
// (toolprofile.ProfileOnly): a caller without a profile never sees them, and
// send_message keeps its own contract unchanged.
//
// draft_reply sends nothing. It resolves the peer to a conversation that
// already exists, keeps the resolved recipient and the exact text on the
// server, and returns a one-shot confirmation_id. send_reply takes only that
// id and delivers what was drafted, to whom it was drafted, once. A closed
// send gate is an error there, never a preview: the preview was the draft.

// maxReplyText is Telegram's limit on one text message, in UTF-16 code
// units as Telegram counts them (the same constant broadcasts use): most
// emoji cost two. It is enforced at draft time because a text refused at
// delivery would only fail after the one-shot confirmation was spent.
const maxReplyText = broadcast.MaxTextUnits

func replyTextUnits(text string) int { return len(utf16.Encode([]rune(text))) }

// sendReplyResult is what send_reply returns. It is not telegram.SendResult:
// send_reply has no dry run, so its schema carries no preview fields.
type sendReplyResult struct {
	Sent      bool   `json:"sent"`
	Recipient string `json:"recipient"`
	// TopicID is the forum topic the reply went to, as draft_reply bound it.
	TopicID          int    `json:"topic_id,omitempty"`
	ReplyToMessageID int    `json:"reply_to_message_id,omitempty"`
	Text             string `json:"text"`
	MessageID        int    `json:"message_id,omitempty"`
}

type draftReplyResult struct {
	ConfirmationID string `json:"confirmation_id"`
	Recipient      string `json:"recipient"`
	RecipientTitle string `json:"recipient_title,omitempty"`
	// TopicID and TopicTitle name the forum topic the reply goes to. They
	// are part of the confirmation: send_reply delivers to this topic and
	// nowhere else.
	TopicID          int       `json:"topic_id,omitempty"`
	TopicTitle       string    `json:"topic_title,omitempty"`
	ReplyToMessageID int       `json:"reply_to_message_id,omitempty"`
	Text             string    `json:"text"`
	ExpiresAt        time.Time `json:"expires_at"`
	// SendGateOpen says whether send_reply would deliver right now. It is
	// reported, not enforced here: send_reply evaluates the gate again.
	SendGateOpen   bool   `json:"send_gate_open"`
	SendGateReason string `json:"send_gate_reason,omitempty"`
	Notice         string `json:"notice"`
}

// resolveReplyTarget and deliverReply are the Telegram half of the two
// tools. Tests replace them through the Server's replyResolve and
// replyDeliver fields; nil means the client pool.
func (s *Server) resolveReplyTarget(ctx context.Context, userID int64, peer string, topicID, replyToID int) (*telegram.ReplyTarget, error) {
	if s.replyResolve != nil {
		target, err := s.replyResolve(ctx, userID, peer)
		if err != nil {
			return target, err
		}
		if replyToID != 0 {
			if s.replyMessage == nil {
				return nil, errors.New("replyMessage seam not set")
			}
			return s.replyMessage(ctx, userID, target, replyToID, topicID)
		}
		if topicID == 0 {
			return target, nil
		}
		if s.replyTopic == nil {
			return nil, errors.New("replyTopic seam not set")
		}
		return s.replyTopic(ctx, userID, target, topicID)
	}
	var target *telegram.ReplyTarget
	err := s.borrowWithRetry(ctx, "draft_reply", userID, func(ctx context.Context, c *gotdtelegram.Client) error {
		var inner error
		target, inner = telegram.ResolveExistingDialog(ctx, c, peer, s.PeerCache, userID)
		if inner != nil {
			return inner
		}
		if replyToID != 0 {
			target, inner = telegram.ResolveReplyMessage(ctx, c, target, replyToID, topicID)
			if inner != nil {
				return fmt.Errorf("check reply_to_message_id: %w", inner)
			}
		} else if topicID != 0 {
			target, inner = telegram.ResolveReplyTopic(ctx, c, target, topicID)
		}
		return inner
	})
	return target, err
}

func (s *Server) deliverReply(ctx context.Context, userID int64, target *telegram.ReplyTarget, text string) (*telegram.SendResult, error) {
	if s.replyDeliver != nil {
		return s.replyDeliver(ctx, userID, target, text)
	}
	var result *telegram.SendResult
	err := s.borrowWithRetry(ctx, "send_reply", userID, func(ctx context.Context, c *gotdtelegram.Client) error {
		var inner error
		result, inner = telegram.SendReply(ctx, c, target, text, userID)
		return inner
	})
	return result, err
}

// isLocalBridgeAccount reports a Local Bridge account. Neither reply tool
// has a bridge-side implementation in v1.
func (s *Server) isLocalBridgeAccount(ctx context.Context, userID int64) bool {
	// The mode lives in the store alone. The Hub matters only to a tool that
	// relays to the daemon, so a deployment with the bridge disabled still
	// refuses an account left in local mode instead of borrowing a session it
	// does not hold.
	if s.Store == nil {
		return false
	}
	mode, err := s.Store.GetAccountMode(ctx, userID)
	return err == nil && mode == "local"
}

func (s *Server) toolDraftReply() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("draft_reply",
		mcplib.WithTitleAnnotation("Draft Telegram Reply"),
		// Nothing is sent and nothing in Telegram changes; the only state is
		// the server-side draft send_reply may later deliver. It reads the
		// conversation's history to prove it exists, so it is open-world
		// like the other Telegram reads.
		mcplib.WithReadOnlyHintAnnotation(true),
		mcplib.WithDestructiveHintAnnotation(false),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[draftReplyResult](),
		mcplib.WithDescription(`Prepare a reply in an existing Telegram conversation. Nothing is sent.

Returns the exact recipient, text, any topic and reply target, and a one-shot
confirmation_id valid for 10 minutes. Show these details to the user and call
send_reply with the confirmation_id after they agree. To change anything,
draft again.

In a forum supergroup, pass topic_id (list_topics shows the ids) to reply in
that topic. The topic is checked to exist and be open, and it is part of the
confirmation: send_reply posts to it and cannot be pointed elsewhere.
Pass reply_to_message_id to reply to a specific message in the same
conversation. The message is checked before a confirmation is issued. In a
forum, the message determines the topic and any supplied topic_id must match.
With neither option, a forum reply lands in General.

Local Bridge accounts are refused before a confirmation is issued.

The peer must be a conversation that already exists in the account's
history. A username or id the account has never talked to is refused: this
tool cannot start a new conversation.

Inputs (required):
  peer — "@username", "user:<id>", "chat:<id>", or "channel:<id>", as
         list_dialogs shows it.
  text — the reply, plain text, at most 4096 UTF-16 units (most emoji
         count as two).
Inputs (optional):
  topic_id — forum topic id to reply in (forum supergroups only).
  reply_to_message_id — id of the message to reply to in this conversation.`),
		mcplib.WithString("peer", mcplib.Required(), mcplib.Description("Existing conversation to reply in.")),
		mcplib.WithString("text", mcplib.Required(), mcplib.Description("Reply text, plain text, at most 4096 UTF-16 units.")),
		mcplib.WithNumber("topic_id", mcplib.Description("Forum topic id to reply in; forum supergroups only.")),
		mcplib.WithNumber("reply_to_message_id", mcplib.Description("ID of the message to reply to in this conversation.")),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		if id == nil {
			return mcplib.NewToolResultError("authentication required"), nil
		}
		// The tool filter already hides draft_reply without the send scope;
		// this keeps the check in the handler too, like every other tool.
		if err := requireScope(id, "telegram:messages:send"); err != nil {
			return mcplib.NewToolResultError(err.Error()), nil
		}
		args := req.GetArguments()
		peer := strings.TrimSpace(stringArg(args, "peer", ""))
		text := stringArg(args, "text", "")
		if peer == "" || strings.TrimSpace(text) == "" {
			return mcplib.NewToolResultError("peer and text are required"), nil
		}
		topicID, refused := optionalTopicArg(args)
		if refused != nil {
			return refused, nil
		}
		replyToID := 0
		if _, given := args["reply_to_message_id"]; given {
			var ok bool
			replyToID, ok = messageIDArg(args, "reply_to_message_id")
			if !ok {
				return mcplib.NewToolResultError("reply_to_message_id must be a positive whole-number message id"), nil
			}
		}
		if n := replyTextUnits(text); n > maxReplyText {
			return mcplib.NewToolResultError(fmt.Sprintf("text must be at most %d UTF-16 units (it is %d; most emoji count as two)", maxReplyText, n)), nil
		}
		if s.Replies == nil {
			return mcplib.NewToolResultError("draft_reply is not available on this server"), nil
		}
		if s.isLocalBridgeAccount(ctx, id.UserID) {
			return mcplib.NewToolResultError("draft_reply is not yet supported for local-bridge accounts"), nil
		}
		peerRedacted := telegram.RedactPeer(peer)
		target, err := s.resolveReplyTarget(ctx, id.UserID, peer, topicID, replyToID)
		if errors.Is(err, telegram.ErrNoExistingDialog) {
			s.auditRefusal(ctx, id, "draft_reply:no_dialog", peerRedacted, err, startedAt, ReasonRefused)
			return mcplib.NewToolResultError("draft_reply blocked: " + peer + " is not an existing conversation of this account; draft_reply only replies in conversations that already exist"), nil
		}
		if errors.Is(err, telegram.ErrPeerDeleted) {
			s.auditRefusal(ctx, id, "draft_reply:peer_deleted", peerRedacted, err, startedAt, ReasonRefused)
			return mcplib.NewToolResultError("draft_reply blocked: the account behind " + peer + " has been deleted; there is no one to reply to"), nil
		}
		if errors.Is(err, telegram.ErrCannotPost) {
			s.auditRefusal(ctx, id, "draft_reply:cannot_post", peerRedacted, err, startedAt, ReasonRefused)
			return mcplib.NewToolResultError("draft_reply blocked: this account may not post text messages in " + peer + "; pick a conversation it can write in"), nil
		}
		if replyToID == 0 && isTopicRefusal(err) {
			s.auditRefusal(ctx, id, "draft_reply:topic", peerRedacted, err, startedAt, ReasonRefused)
			return topicRefusalResult("draft_reply", topicID, peer, err), nil
		}
		if err != nil {
			s.audit(ctx, id, "draft_reply", peerRedacted, err, startedAt)
			return borrowErrResult(ctx, "draft_reply", err), nil
		}
		d, err := s.Replies.Issue(id.UserID, id.Profile, target, text)
		if err != nil {
			s.audit(ctx, id, "draft_reply", peerRedacted, err, startedAt)
			return mcplib.NewToolResultError("could not issue a confirmation: " + err.Error()), nil
		}
		open, reason := evaluateSendGate(ctx, s.Store, id, s.AllowSend, s.reviewerGateFor("send_reply", target.Ref))
		s.audit(ctx, id, "draft_reply", peerRedacted, nil, startedAt)
		out := draftReplyResult{
			ConfirmationID:   d.ID,
			Recipient:        target.Ref,
			RecipientTitle:   target.Title,
			TopicID:          target.TopicID,
			TopicTitle:       target.TopicTitle,
			ReplyToMessageID: target.ReplyToMessageID,
			Text:             text,
			ExpiresAt:        d.ExpiresAt.UTC(),
			SendGateOpen:     open,
			Notice:           "Draft only — nothing was sent. Call send_reply with this confirmation_id once the user approves the reply details.",
		}
		if !open {
			out.SendGateReason = s.withSendDisabledHint(id, reason)
		}
		return jsonResult(out)
	}
	return tool, handler
}

func (s *Server) toolSendReply() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("send_reply",
		mcplib.WithTitleAnnotation("Send Drafted Telegram Reply"),
		// Delivers an irreversible message, but only the one draft_reply
		// showed, to the conversation it named.
		mcplib.WithReadOnlyHintAnnotation(false),
		mcplib.WithDestructiveHintAnnotation(true),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[sendReplyResult](),
		mcplib.WithDescription(`Send a reply prepared by draft_reply.

Takes only the confirmation_id. It binds the recipient, text, any forum topic
and any reply_to_message_id returned by draft_reply. send_reply checks a
specific reply target again before sending. Each confirmation_id sends at
most once and expires after 10 minutes. An unknown, expired or
already used id is an error: call draft_reply again.

If real sending is not enabled for this account, this is an error that says
why. Nothing is sent and no preview is returned.

Inputs (required):
  confirmation_id — the id draft_reply returned.`),
		mcplib.WithString("confirmation_id", mcplib.Required(), mcplib.Description("The one-shot id draft_reply returned.")),
	)
	handler := func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		startedAt := time.Now()
		id := auth.From(ctx)
		if id == nil {
			return mcplib.NewToolResultError("authentication required"), nil
		}
		confID := strings.TrimSpace(stringArg(req.GetArguments(), "confirmation_id", ""))
		if confID == "" {
			return mcplib.NewToolResultError("confirmation_id required"), nil
		}
		if s.Replies == nil {
			return mcplib.NewToolResultError("send_reply is not available on this server"), nil
		}
		if s.isLocalBridgeAccount(ctx, id.UserID) {
			return mcplib.NewToolResultError("send_reply is not yet supported for local-bridge accounts"), nil
		}
		// The draft is peeked, not consumed, before the gate: the reviewer
		// check needs the drafted recipient, and the recipient must be the
		// one Consume hands to delivery, not anything the caller passes.
		d, err := s.Replies.Peek(confID, id.UserID, id.Profile)
		if err != nil {
			s.auditRefusal(ctx, id, "send_reply:confirmation_rejected", "", err, startedAt, ReasonNotFound)
			return mcplib.NewToolResultError(err.Error()), nil
		}
		peerRedacted := telegram.RedactPeer(d.Target.Ref)
		// The draft's recipient was resolved when it was drafted; a chat
		// hidden since then is refused here, before the draft is spent
		// (mctl-telegram#1152).
		if telegram.IsPeerHidden(ctx, d.Target.Ref) {
			s.auditRefusal(ctx, id, "send_reply:hidden", peerRedacted, telegram.ErrPeerHidden, startedAt, ReasonRefused)
			return mcplib.NewToolResultError(hiddenRefusalText("send_reply")), nil
		}
		// The gate is read before the draft is consumed, so a refusal the
		// user can fix (turning sends on) keeps the draft usable for the
		// rest of its window.
		canSend, dryReason := evaluateSendGate(ctx, s.Store, id, s.AllowSend, s.reviewerGateFor("send_reply", d.Target.Ref))
		if !canSend {
			s.auditRefusal(ctx, id, "send_reply:blocked", peerRedacted, errors.New(dryReason), startedAt, ReasonRefused)
			return mcplib.NewToolResultError("send_reply blocked: " + s.withSendDisabledHint(id, dryReason)), nil
		}
		// The rate limit is a refusal the user can wait out, so like the
		// gate it runs before the draft is spent.
		if blocked, r := evaluateDirectSendLimiter(s.Limiter, id, d.Target.Ref); blocked {
			s.auditRefusal(ctx, id, "send_reply:rate_limited", peerRedacted, errors.New(r), startedAt, limiterRefusalReason(r))
			return mcplib.NewToolResultError(r), nil
		}
		// Consume is what makes the send single-shot: a concurrent
		// send_reply with the same id that also passed Peek loses here.
		if d, err = s.Replies.Consume(confID, id.UserID, id.Profile); err != nil {
			s.auditRefusal(ctx, id, "send_reply:confirmation_rejected", peerRedacted, err, startedAt, ReasonNotFound)
			return mcplib.NewToolResultError(err.Error()), nil
		}
		result, err := s.deliverReply(ctx, id.UserID, d.Target, d.Text)
		s.audit(ctx, id, "send_reply:sent", peerRedacted, err, startedAt)
		if err != nil {
			return borrowErrResult(ctx, "send_reply", err), nil
		}
		out := sendReplyResult{
			Sent: true, Recipient: d.Target.Ref, Text: d.Text,
			TopicID: d.Target.TopicID, ReplyToMessageID: d.Target.ReplyToMessageID,
		}
		if result != nil {
			out.MessageID = result.MessageID
		}
		return jsonResult(out)
	}
	return tool, handler
}
