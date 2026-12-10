package telegram

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// ReactionCount contains only the reaction and its aggregate count.
type ReactionCount struct {
	Kind       string `json:"kind"`
	Emoji      string `json:"emoji,omitempty"`
	DocumentID string `json:"document_id,omitempty"`
	Count      int    `json:"count"`
}

// Reaction availability of a chat, reported only when a message carries no
// reaction data.
const (
	ReactionsOffered    = "offered"
	ReactionsNotOffered = "not_offered"
	ReactionsUnknown    = "unknown"
)

// MessageReactionCounts. Reported is false when Telegram sent no reaction
// data with the message. Availability then says why: reactions are offered
// in the chat (nobody reacted), not offered, or Telegram did not say.
type MessageReactionCounts struct {
	Reported     bool            `json:"reported"`
	Counts       []ReactionCount `json:"counts"`
	Availability string          `json:"availability,omitempty"`
}

func GetMessageReactions(ctx context.Context, c *telegram.Client, peer string, messageID int, cache *PeerCache, userID int64, bc BroadcastContent) (MessageReactionCounts, error) {
	input, err := resolveMessageReadPeer(ctx, c, peer, cache, userID)
	if err != nil {
		return MessageReactionCounts{}, err
	}
	api := c.API()
	if !bc {
		if err := refuseBroadcastPeer(ctx, api, peer, input); err != nil {
			return MessageReactionCounts{}, err
		}
	}
	msg, err := readMessageWith(ctx, api, peer, input, messageID)
	if err != nil {
		return MessageReactionCounts{}, err
	}
	reactions, reported := msg.GetReactions()
	out, err := aggregateReactions(reactions, reported)
	if err != nil || out.Reported {
		return out, err
	}
	out.Availability, err = reactionAvailability(ctx, api, input)
	if err != nil {
		return MessageReactionCounts{}, err
	}
	return out, nil
}

// reactionAvailability reads whether a chat offers reactions. A private chat
// has no such setting, so reactions are always offered there. A group or
// channel answers through its full info; a failed read is an error, never a
// guess.
func reactionAvailability(ctx context.Context, api *tg.Client, input tg.InputPeerClass) (string, error) {
	var (
		full *tg.MessagesChatFull
		err  error
		id   int64
	)
	switch v := input.(type) {
	case *tg.InputPeerUser, *tg.InputPeerSelf, *tg.InputPeerUserFromMessage:
		return ReactionsOffered, nil
	case *tg.InputPeerChat:
		id = v.ChatID
		full, err = api.MessagesGetFullChat(ctx, v.ChatID)
	case *tg.InputPeerChannel:
		id = v.ChannelID
		full, err = api.ChannelsGetFullChannel(ctx, &tg.InputChannel{ChannelID: v.ChannelID, AccessHash: v.AccessHash})
	default:
		return "", fmt.Errorf("cannot read reaction settings for this peer type")
	}
	if err != nil {
		return "", fmt.Errorf("read reaction settings: %w", err)
	}
	return chatFullReactionAvailability(full.FullChat, id)
}

func chatFullReactionAvailability(full tg.ChatFullClass, id int64) (string, error) {
	var (
		available tg.ChatReactionsClass
		set       bool
		paid      bool
	)
	switch f := full.(type) {
	case *tg.ChatFull:
		if f.ID != id {
			return "", fmt.Errorf("Telegram returned reaction settings for another chat")
		}
		available, set = f.GetAvailableReactions()
	case *tg.ChannelFull:
		if f.ID != id {
			return "", fmt.Errorf("Telegram returned reaction settings for another chat")
		}
		available, set = f.GetAvailableReactions()
		paid = f.PaidReactionsAvailable
	default:
		return "", fmt.Errorf("Telegram returned no chat info")
	}
	if paid {
		return ReactionsOffered, nil
	}
	if !set {
		return ReactionsUnknown, nil
	}
	switch r := available.(type) {
	case *tg.ChatReactionsAll:
		return ReactionsOffered, nil
	case *tg.ChatReactionsSome:
		if len(r.Reactions) > 0 {
			return ReactionsOffered, nil
		}
		return ReactionsNotOffered, nil
	case *tg.ChatReactionsNone:
		return ReactionsNotOffered, nil
	default:
		return ReactionsUnknown, nil
	}
}

func aggregateReactions(reactions tg.MessageReactions, reported bool) (MessageReactionCounts, error) {
	out := MessageReactionCounts{Reported: reported, Counts: []ReactionCount{}}
	if !reported {
		return out, nil
	}
	for _, r := range reactions.Results {
		count := ReactionCount{Count: r.Count}
		switch reaction := r.Reaction.(type) {
		case *tg.ReactionEmoji:
			count.Kind, count.Emoji = "emoji", reaction.Emoticon
		case *tg.ReactionCustomEmoji:
			count.Kind, count.DocumentID = "custom_emoji", strconv.FormatInt(reaction.DocumentID, 10)
		case *tg.ReactionPaid:
			count.Kind = "paid"
		default:
			return MessageReactionCounts{}, fmt.Errorf("Telegram returned an unsupported reaction type")
		}
		if count.Count < 0 {
			return MessageReactionCounts{}, fmt.Errorf("Telegram returned a negative reaction count")
		}
		if count.Count > 0 {
			out.Counts = append(out.Counts, count)
		}
	}
	return out, nil
}

const MaxPinnedMessages = 50

func ListPinnedMessages(ctx context.Context, c *telegram.Client, peer string, limit int, cache *PeerCache, userID int64, bc BroadcastContent) ([]Message, bool, *Sponsored, error) {
	input, err := resolveMessageReadPeer(ctx, c, peer, cache, userID)
	if err != nil {
		return nil, false, nil, err
	}
	return listPinnedMessagesWith(ctx, c.API(), peer, input, limit, bc)
}

func listPinnedMessagesWith(ctx context.Context, api *tg.Client, peer string, input tg.InputPeerClass, limit int, bc BroadcastContent) ([]Message, bool, *Sponsored, error) {
	if !bc {
		if err := refuseBroadcastPeer(ctx, api, peer, input); err != nil {
			return nil, false, nil, err
		}
	}
	limit = min(max(limit, 1), MaxPinnedMessages)
	res, err := api.MessagesSearch(ctx, &tg.MessagesSearchRequest{
		Peer:   input,
		Filter: &tg.InputMessagesFilterPinned{},
		Limit:  limit,
	})
	if err != nil {
		return nil, false, nil, fmt.Errorf("search pinned messages: %w", err)
	}
	messages, incomplete, err := decodePinnedMessages(res, inputPeerRef(input), limit)
	if err != nil {
		return nil, false, nil, err
	}
	sp := &Sponsored{}
	fetchSponsoredForHistory(ctx, api, input, res, len(messages), sp)
	return messages, incomplete || len(sp.Unavailable) > 0, sp, nil
}

func decodePinnedMessages(res tg.MessagesMessagesClass, peer string, limit int) ([]Message, bool, error) {
	var count, returned int
	var inexact bool
	switch r := res.(type) {
	case *tg.MessagesMessages:
		count, returned = len(r.Messages), len(r.Messages)
	case *tg.MessagesMessagesSlice:
		count, returned, inexact = r.Count, len(r.Messages), r.Inexact
	case *tg.MessagesChannelMessages:
		count, returned, inexact = r.Count, len(r.Messages), r.Inexact
	default:
		return nil, false, fmt.Errorf("Telegram returned no pinned-message page")
	}
	users, chats := extractSearchMaps(res)
	messages, raw := decodeMessagesRaw(res, &Dialog{ID: peer, Title: peer}, users, chats, limit)
	seen := make(map[int]bool, len(raw))
	for _, msg := range raw {
		ref, _ := resolvePeerIDCanonical(msg.PeerID, nil, nil)
		if ref == "" || ref != peer {
			return nil, false, fmt.Errorf("Telegram returned a pinned message outside the requested peer")
		}
		if seen[msg.ID] {
			return nil, false, fmt.Errorf("Telegram returned duplicate pinned messages")
		}
		seen[msg.ID] = true
	}
	return messages, inexact || count != returned || returned != len(messages), nil
}
