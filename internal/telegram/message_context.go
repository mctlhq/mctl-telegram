package telegram

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// MaxMessageContext bounds each side of the requested message.
const MaxMessageContext = 10

type MessageContext struct {
	Message    Message
	Before     []Message
	After      []Message
	Incomplete bool
	Sponsored  *Sponsored
}

// GetMessageContext reads an exact message and bounded chat history around it.
func GetMessageContext(ctx context.Context, c *telegram.Client, peer string, id, before, after int, fromLink bool, cache *PeerCache, userID int64, bc BroadcastContent) (MessageContext, error) {
	input, err := ResolvePeerCached(ctx, c, peer, cache, userID)
	if err != nil {
		return MessageContext{}, fmt.Errorf("resolve message peer: %w", err)
	}
	if fromLink {
		if _, ok := input.(*tg.InputPeerChannel); !ok {
			return MessageContext{}, fmt.Errorf("message link must name a channel or supergroup")
		}
	}
	return getMessageContext(ctx, c.API(), peer, input, id, before, after, bc)
}

// getMessageContext reads the context of a resolved peer. A peer whose
// access_hash is unknown is still tried, as get_messages does: Telegram accepts
// some of them. When it refuses one, the error says how to recover.
func getMessageContext(ctx context.Context, api *tg.Client, peer string, input tg.InputPeerClass, id, before, after int, bc BroadcastContent) (MessageContext, error) {
	out, err := readMessageContext(ctx, api, peer, input, id, before, after, bc)
	var rpcErr *tgerr.Error
	if lacksAccessHash(input) && errors.As(err, &rpcErr) &&
		(rpcErr.Message == "PEER_ID_INVALID" || rpcErr.Message == "CHANNEL_INVALID") {
		return MessageContext{}, &peerNotAccessibleError{peer: peer, code: rpcErr.Message}
	}
	return out, err
}

func readMessageContext(ctx context.Context, api *tg.Client, peer string, input tg.InputPeerClass, id, before, after int, bc BroadcastContent) (MessageContext, error) {
	if id <= 0 || before < 0 || before > MaxMessageContext || after < 0 || after > MaxMessageContext {
		return MessageContext{}, fmt.Errorf("invalid message id or context size")
	}
	if err := refuseHidden(ctx, input); err != nil {
		return MessageContext{}, err
	}
	if !bc {
		if err := refuseBroadcastPeer(ctx, api, peer, input); err != nil {
			return MessageContext{}, err
		}
	}
	target, err := fetchMessageByID(ctx, api, input, id)
	if err != nil {
		return MessageContext{}, err
	}
	users, chats := extractSearchMaps(target)
	ref := inputPeerRef(input)
	hint := &Dialog{ID: ref}
	msgs, raw := decodeMessagesRaw(target, hint, users, chats, 1)
	if len(msgs) != 1 || msgs[0].ID != id {
		return MessageContext{}, newCallerFault(ErrMessageNotFound, "message %d not found or unreadable", id)
	}
	actual, title := resolvePeerIDCanonical(raw[0].PeerID, users, chats)
	if actual != ref {
		return MessageContext{}, newCallerFault(ErrMessageNotInPeer, "message %d does not belong to the requested peer", id)
	}
	hint.Title = title
	msgs[0].PeerTitle = title
	older, olderIncomplete, err := messageNeighbours(ctx, api, input, hint, id, before, false)
	if err != nil {
		return MessageContext{}, err
	}
	newer, newerIncomplete, err := messageNeighbours(ctx, api, input, hint, id, after, true)
	if err != nil {
		return MessageContext{}, err
	}
	sp := &Sponsored{}
	if bc {
		fetchSponsoredForHistory(ctx, api, input, target, 1+len(older)+len(newer), sp)
	}
	return MessageContext{
		Message: msgs[0], Before: older, After: newer,
		Incomplete: olderIncomplete || newerIncomplete, Sponsored: sp,
	}, nil
}

// messageNeighbours returns messages oldest first. Telegram orders history
// newest first and OffsetID points just past the anchor. A negative AddOffset
// moves towards newer messages, across the anchor itself.
func messageNeighbours(ctx context.Context, api *tg.Client, input tg.InputPeerClass, hint *Dialog, id, count int, newer bool) ([]Message, bool, error) {
	out := make([]Message, 0, count)
	if count == 0 {
		return out, false, nil
	}
	req := &tg.MessagesGetHistoryRequest{Peer: input, OffsetID: id, Limit: count}
	if newer {
		req.Limit++
		req.AddOffset = -req.Limit
	}
	res, err := api.MessagesGetHistory(ctx, req)
	if err != nil {
		return nil, false, fmt.Errorf("read message neighbours: %w", err)
	}

	modified, ok := res.AsModified()
	if !ok {
		return nil, false, fmt.Errorf("unexpected response reading message neighbours")
	}
	// Count is the size of the whole history, so it says nothing about this
	// window: a short side at the edge of a chat is complete.
	var inexact bool
	switch r := res.(type) {
	case *tg.MessagesMessagesSlice:
		inexact = r.Inexact
	case *tg.MessagesChannelMessages:
		inexact = r.Inexact
	}
	users, chats := extractSearchMaps(res)
	msgs, raw := decodeMessagesRaw(res, hint, users, chats, req.Limit)
	for i, m := range msgs {
		peer, _ := resolvePeerIDCanonical(raw[i].PeerID, nil, nil)
		if peer != hint.ID {
			return nil, false, fmt.Errorf("message neighbours returned a different peer")
		}
		if (newer && m.ID > id) || (!newer && m.ID < id) {
			out = append(out, m)
		}
	}
	slices.Reverse(out)
	if len(out) > count {
		out = out[:count]
	}
	// A filtered service message or placeholder can consume a slot in
	// the bounded request.
	incomplete := inexact || (len(out) < count && len(msgs) < len(modified.GetMessages()))
	return out, incomplete, nil
}

func fetchMessageByID(ctx context.Context, api *tg.Client, inputPeer tg.InputPeerClass, messageID int) (tg.MessagesMessagesClass, error) {
	var result tg.MessagesMessagesClass
	var err error
	if ch, ok := inputPeer.(*tg.InputPeerChannel); ok {
		result, err = api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
			ID:      []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}},
		})
		if err != nil {
			return nil, fmt.Errorf("ChannelsGetMessages: %w", err)
		}
	} else {
		result, err = api.MessagesGetMessages(ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}})
		if err != nil {
			return nil, fmt.Errorf("MessagesGetMessages: %w", err)
		}
	}
	return result, nil
}

// replyToMessageID is the message of this chat that msg replies to, or 0.
// An id in another chat is left out, since the caller would read it as one of
// this chat. So is a forum header without a top id: it only places the message
// in a topic.
func replyToMessageID(msg *tg.Message) int {
	reply, ok := msg.ReplyTo.(*tg.MessageReplyHeader)
	if !ok {
		return 0
	}
	if _, other := reply.GetReplyToPeerID(); other {
		return 0
	}
	if _, nested := reply.GetReplyToTopID(); reply.ForumTopic && !nested {
		return 0
	}
	id, _ := reply.GetReplyToMsgID()
	return id
}
