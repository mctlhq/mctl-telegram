package mcp

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	gotdtelegram "github.com/gotd/td/telegram"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
)

type messageContextResult struct {
	Message              telegram.Message            `json:"message"`
	Before               []telegram.Message          `json:"before"`
	After                []telegram.Message          `json:"after"`
	ContextIncomplete    bool                        `json:"context_incomplete,omitempty"`
	Notice               string                      `json:"notice"`
	Sponsored            []telegram.SponsoredMessage `json:"sponsored,omitempty"`
	SponsoredUnavailable []string                    `json:"sponsored_unavailable,omitempty"`
	SponsoredNotice      string                      `json:"sponsored_notice,omitempty"`
}

func (s *Server) toolGetMessageContext() (mcplib.Tool, mcpserver.ToolHandlerFunc) {
	tool := mcplib.NewTool("get_message_context",
		mcplib.WithTitleAnnotation("Get Message Context"),
		mcplib.WithReadOnlyHintAnnotation(true),
		mcplib.WithDestructiveHintAnnotation(false),
		mcplib.WithOpenWorldHintAnnotation(true),
		outputSchema[messageContextResult](),
		mcplib.WithDescription(`Read one Telegram message by peer and message_id, or by a t.me message link. Returns the target in "message" and its chat-wide neighbours in "before" and "after", oldest first. Each side defaults to 3 messages and accepts 0 through 10. Service messages may be omitted. context_incomplete indicates Telegram may have returned less context than requested. Message text is wrapped as untrusted Telegram content. reply_to_message_id identifies the replied-to message when Telegram supplies it. Hosted accounts only.`+"\n\n"+sponsoredToolGuidance),
		mcplib.WithString("peer", mcplib.Description("Peer such as @username or an id from list_dialogs. Use with message_id.")),
		mcplib.WithNumber("message_id", mcplib.Description("Positive integer message id. Use with peer.")),
		mcplib.WithString("link", mcplib.Description("t.me message link, such as t.me/<username>/<message_id> or t.me/c/<channel_id>/<message_id>.")),
		mcplib.WithNumber("before", mcplib.Description("Number of older messages, 0 through 10 (default 3).")),
		mcplib.WithNumber("after", mcplib.Description("Number of newer messages, 0 through 10 (default 3).")),
	)
	return tool, func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		name := tool.Name
		started := time.Now()
		id := auth.From(ctx)
		if err := requireScope(id, "telegram:messages:read"); err != nil {
			return toolErr("%v", err), nil
		}
		args := req.GetArguments()
		peer, msgID, fromLink, err := messageContextTarget(args)
		if err != nil {
			return toolErr("%v", err), nil
		}
		before, err := messageContextNumber(args, "before", 3, 0, telegram.MaxMessageContext)
		if err != nil {
			return toolErr("%v", err), nil
		}
		after, err := messageContextNumber(args, "after", 3, 0, telegram.MaxMessageContext)
		if err != nil {
			return toolErr("%v", err), nil
		}
		redacted := telegram.RedactPeer(peer)
		mode, err := s.Store.GetAccountMode(ctx, id.UserID)
		if err != nil {
			s.auditRefusal(ctx, id, name, redacted, err, started, ReasonStoreError)
			return toolErr("could not check account mode; try again"), nil
		}
		if mode == "local" {
			err := fmt.Errorf("%s is not supported in Local Bridge mode", name)
			hintReason(ctx, ReasonModeUnsupported)
			s.audit(ctx, id, name, redacted, err, started, "local")
			return toolErr("%v", err), nil
		}
		var read telegram.MessageContext
		err = s.borrowWithRetry(ctx, name, id.UserID, func(ctx context.Context, c *gotdtelegram.Client) error {
			var err error
			read, err = telegram.GetMessageContext(ctx, c, peer, msgID, before, after, fromLink, s.PeerCache, id.UserID, s.BroadcastContent)
			return err
		})
		s.audit(ctx, id, name, redacted, err, started)
		if err != nil {
			return borrowErrResult(ctx, name, err), nil
		}
		var sponsored messagesResult
		s.attachSponsored(name, &sponsored, read.Sponsored)
		res, err := jsonResult(messageContextResult{
			Message:              wrapMessages([]telegram.Message{read.Message})[0],
			Before:               wrapMessages(read.Before),
			After:                wrapMessages(read.After),
			ContextIncomplete:    read.Incomplete,
			Notice:               untrustedContentNotice,
			Sponsored:            sponsored.Sponsored,
			SponsoredUnavailable: sponsored.SponsoredUnavailable,
			SponsoredNotice:      sponsored.SponsoredNotice,
		})
		s.reportSponsoredViews(ctx, name, id.UserID, read.Sponsored, res)
		return res, err
	}
}

func messageContextTarget(args map[string]any) (peer string, id int, fromLink bool, err error) {
	if raw, present := args["link"]; present && raw != nil && raw != "" {
		// Some clients send every declared parameter, empty.
		given := func(v any) bool { return v != nil && v != "" }
		hasPeer := given(args["peer"])
		hasID := given(args["message_id"])
		link, ok := raw.(string)
		if hasPeer || hasID || !ok {
			return "", 0, false, fmt.Errorf("provide link or peer and message_id")
		}
		peer, id, err := parseMessageLink(strings.TrimSpace(link))
		return peer, id, true, err
	}
	peer = strings.TrimSpace(stringArg(args, "peer", ""))
	if peer == "" {
		return "", 0, false, fmt.Errorf("provide link or peer and message_id")
	}
	id, err = messageContextNumber(args, "message_id", 0, 1, math.MaxInt32)
	return peer, id, false, err
}

func messageContextNumber(args map[string]any, key string, fallback, min, max int) (int, error) {
	v, present := args[key]
	if !present && fallback >= min {
		return fallback, nil
	}
	n := intArg(args, key, min-1)
	if f, ok := v.(float64); ok && f != float64(n) {
		n = min - 1
	}
	if n < min || n > max {
		return 0, fmt.Errorf("%s must be an integer from %d through %d", key, min, max)
	}
	return n, nil
}

// Only message paths are accepted. In particular, query selectors for a
// linked discussion or comment must not be mistaken for the channel post.
var messageLinkPattern = regexp.MustCompile(`^(?:https://)?t\.me/(?:(?:c/([1-9][0-9]*))|([a-zA-Z][a-zA-Z0-9_]*))(?:/([1-9][0-9]*))?/([1-9][0-9]*)/?$`)

func parseMessageLink(link string) (string, int, error) {
	path, query, _ := strings.Cut(link, "?")
	params, err := url.ParseQuery(query)
	if err != nil {
		return "", 0, fmt.Errorf("link must be a t.me message link")
	}
	for key := range params {
		switch key {
		case "single", "thread", "t", "task", "option":
		default:
			return "", 0, fmt.Errorf("link must identify a message directly")
		}
	}
	parts := messageLinkPattern.FindStringSubmatch(path)
	if parts != nil && !strings.EqualFold(parts[2], "joinchat") && !strings.EqualFold(parts[2], "c") {
		id, idErr := strconv.ParseInt(parts[4], 10, 32)
		var topicErr error
		if parts[3] != "" {
			_, topicErr = strconv.ParseInt(parts[3], 10, 32)
		}
		if idErr == nil && topicErr == nil {
			if parts[1] == "" {
				return "@" + parts[2], int(id), nil
			}
			if _, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
				return "channel:" + parts[1], int(id), nil
			}
		}
	}
	return "", 0, fmt.Errorf("link must be a t.me message link")
}
