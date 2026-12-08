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

// MessageReactionCounts. Reported is false when Telegram sent no reaction
// data with the message, which does not tell "nobody reacted" apart from
// "reactions are not offered here".
type MessageReactionCounts struct {
	Reported bool            `json:"reported"`
	Counts   []ReactionCount `json:"counts"`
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
	return aggregateReactions(reactions, reported)
}

func aggregateReactions(reactions tg.MessageReactions, reported bool) (MessageReactionCounts, error) {
	out := MessageReactionCounts{Reported: reported, Counts: []ReactionCount{}}
	if !reported {
		return out, nil
	}
	if reactions.Min {
		return MessageReactionCounts{}, fmt.Errorf("Telegram returned partial reaction data")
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
