package telegram

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	gotdtelegram "github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// SearchParams describes one search_messages query. Zero MinDate/MaxDate mean
// unbounded, which is Telegram's own encoding for those fields.
//
// A non-zero MinDate/MaxDate must lie in [1970-01-01T00:00:01Z,
// 2038-01-19T03:14:06Z]: the MTProto fields are 32-bit and
// minDateUnix/maxDateUnix shift each bound by one second, so a value outside
// that range would wrap or go negative. SearchMessages rejects such values
// instead of sending them.
type SearchParams struct {
	Peer    string
	Query   string
	Limit   int
	MinDate time.Time
	MaxDate time.Time
	// BroadcastContent lets hits from broadcast channels through. Off (the
	// zero value), a search scoped to one is refused and a global search
	// drops their hits (issue #851). Search hits are not a channel feed, so
	// no sponsored messages are fetched either way.
	BroadcastContent BroadcastContent
	// TopicID, when non-zero, scopes a per-peer search to one forum topic.
	// It needs Peer: a global search cannot be scoped to a topic.
	TopicID int
}

// searchInvoker is the subset of *tg.Client methods the search path uses. It exists so
// tests can capture the constructed requests without a live MTProto client.
type searchInvoker interface {
	MessagesSearchGlobal(ctx context.Context, req *tg.MessagesSearchGlobalRequest) (tg.MessagesMessagesClass, error)
	MessagesSearch(ctx context.Context, req *tg.MessagesSearchRequest) (tg.MessagesMessagesClass, error)
	channelLookup
}

// minDateUnix converts a min_date bound to the Unix seconds value for the
// MTProto MinDate field. The user-facing min_date bound is inclusive, but
// MessagesSearch(Global) treats MinDate as exclusive (it returns only
// messages with date > MinDate), so the bound is shifted back by one second
// to include messages sent exactly at min_date. Returns 0 (Telegram's
// "unbounded" value) for the zero time.
func minDateUnix(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(t.Unix()) - 1
}

// maxDateUnix converts a max_date bound to the Unix seconds value for the
// MTProto MaxDate field. The user-facing max_date bound is inclusive, but
// MessagesSearch(Global) treats MaxDate as exclusive (it returns only
// messages with date < MaxDate), so the bound is shifted forward by one
// second to include messages sent exactly at max_date. Returns 0
// (Telegram's "unbounded" value) for the zero time.
func maxDateUnix(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(t.Unix()) + 1
}

// checkSearchBound reports whether a non-zero bound survives the one-second
// shift in minDateUnix/maxDateUnix without leaving the int32 range.
func checkSearchBound(name string, t time.Time) error {
	if t.IsZero() {
		return nil
	}
	if u := t.Unix(); u < 1 || u > math.MaxInt32-1 {
		return fmt.Errorf("%s %s is outside the supported range", name, t.UTC().Format(time.RFC3339))
	}
	return nil
}

// SearchMessages searches for messages matching query.
// When p.Peer is non-empty the search is scoped to that chat;
// when empty a global Telegram search is performed.
//
// With p.BroadcastContent off, broadcast channels are not read (issue #851):
// a search scoped to one fails with ErrBroadcastContent, and a global search
// drops hits from them, so it may return fewer than p.Limit results.
func SearchMessages(ctx context.Context, c *gotdtelegram.Client, p SearchParams, cache *PeerCache, userID int64) ([]Message, error) {
	if p.Query == "" {
		return nil, fmt.Errorf("query must not be empty")
	}
	if err := checkSearchBound("MinDate", p.MinDate); err != nil {
		return nil, err
	}
	if err := checkSearchBound("MaxDate", p.MaxDate); err != nil {
		return nil, err
	}
	if p.Limit <= 0 {
		p.Limit = 20
	} else if p.Limit > 100 {
		p.Limit = 100
	}
	if err := checkTopicScope(p); err != nil {
		return nil, err
	}
	api := c.API()

	if p.Peer == "" {
		return searchGlobalWith(ctx, api, p, cache, userID)
	}

	inputPeer, err := ResolvePeerCached(ctx, c, p.Peer, cache, userID)
	if err != nil {
		return nil, fmt.Errorf("resolve peer: %w", err)
	}
	return searchPeerWith(ctx, api, inputPeer, p)
}

// checkTopicScope refuses a topic scope that cannot be honoured: a negative
// id, or a topic without a peer (messages.searchGlobal has no topic field, so
// running it would silently search every chat).
func checkTopicScope(p SearchParams) error {
	if p.TopicID < 0 {
		return fmt.Errorf("topic_id must be a positive topic id")
	}
	if p.TopicID != 0 && p.Peer == "" {
		return fmt.Errorf("topic_id needs peer: a global search cannot be scoped to a topic")
	}
	return nil
}

// searchGlobalWith runs a global search_messages query against api.
func searchGlobalWith(ctx context.Context, api searchInvoker, p SearchParams, cache *PeerCache, userID int64) ([]Message, error) {
	res, err := api.MessagesSearchGlobal(ctx, &tg.MessagesSearchGlobalRequest{
		Q:          p.Query,
		Filter:     &tg.InputMessagesFilterEmpty{},
		OffsetPeer: &tg.InputPeerEmpty{},
		Limit:      widenForHidden(ctx, p.Limit, 100),
		MinDate:    minDateUnix(p.MinDate),
		MaxDate:    maxDateUnix(p.MaxDate),
	})
	if err != nil {
		return nil, fmt.Errorf("MessagesSearchGlobal: %w", err)
	}
	// MessagesSearchGlobal can narrow to users, groups or broadcasts only,
	// but cannot exclude broadcasts alone, so with the switch off their hits
	// are dropped here.
	users, chats := extractSearchMaps(res)
	// A hit can come from a chat outside the dialog list. Remember its access
	// hash, so that the peer returned here can be read afterwards.
	seedPeerCache(cache, userID, users, chats)
	// Decode the widened page, drop hidden chats, then trim to the asked
	// size, so hidden hits do not shrink the page (#1152).
	out := dropHiddenMessages(ctx, decodeGlobalSearchMessages(res, users, chats, widenForHidden(ctx, p.Limit, 100), !bool(p.BroadcastContent)))
	if len(out) > p.Limit {
		out = out[:p.Limit]
	}
	return out, nil
}

// searchPeerWith runs a per-peer search_messages query against api.
func searchPeerWith(ctx context.Context, api searchInvoker, peer tg.InputPeerClass, p SearchParams) ([]Message, error) {
	if !p.BroadcastContent {
		if err := refuseBroadcastPeer(ctx, api, p.Peer, peer); err != nil {
			return nil, err
		}
	}
	req := &tg.MessagesSearchRequest{
		Peer:    peer,
		Q:       p.Query,
		Filter:  &tg.InputMessagesFilterEmpty{},
		Limit:   p.Limit,
		MinDate: minDateUnix(p.MinDate),
		MaxDate: maxDateUnix(p.MaxDate),
	}
	if p.TopicID > 0 {
		if err := requireForum(ctx, api, p.Peer, peer); err != nil {
			return nil, err
		}
		req.SetTopMsgID(p.TopicID)
	}
	res, err := api.MessagesSearch(ctx, req)
	if err != nil {
		if p.TopicID > 0 {
			return nil, topicRPCError("MessagesSearch", err)
		}
		return nil, fmt.Errorf("MessagesSearch: %w", err)
	}
	hint := &Dialog{ID: p.Peer, Title: p.Peer}
	users, chats := extractSearchMaps(res)
	return decodeMessages(res, hint, users, chats, p.Limit), nil
}

// decodeGlobalSearchMessages decodes global-search results preserving the
// per-message peer identity derived from msg.PeerID. Unlike decodeMessages,
// which uses a single Dialog hint for all messages, this function resolves
// each message's Peer and PeerTitle from its own PeerID so callers can
// distinguish which chat each result came from. With dropBroadcast set, hits
// from broadcast channels, or from a channel whose type the reply does not
// show, are dropped (issue #851).
func decodeGlobalSearchMessages(r tg.MessagesMessagesClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass, max int, dropBroadcast bool) []Message {
	var raw []tg.MessageClass
	switch v := r.(type) {
	case *tg.MessagesMessages:
		raw = v.Messages
	case *tg.MessagesMessagesSlice:
		raw = v.Messages
	case *tg.MessagesChannelMessages:
		raw = v.Messages
	}
	out := make([]Message, 0, len(raw))
	for _, m := range raw {
		msg, ok := m.(*tg.Message)
		if !ok || (dropBroadcast && isBroadcastChannel(msg.PeerID, chats)) {
			continue
		}
		peerID, peerTitle := resolvePeerIDCanonical(msg.PeerID, users, chats)
		out = append(out, Message{
			ID:               msg.ID,
			ReplyToMessageID: replyToMessageID(msg),
			Peer:             peerID,
			PeerTitle:        peerTitle,
			From:             resolveSender(msg.FromID, users, chats),
			FromID:           senderID(msg.FromID),
			Text:             msg.Message,
			Date:             time.Unix(int64(msg.Date), 0).UTC(),
			Links:            messageLinks(msg),
		})
		if len(out) >= max {
			break
		}
	}
	return out
}

// resolvePeerIDCanonical converts a PeerClass into a canonical peer string
// (e.g. "user:123", "chat:456", "channel:789") and a human-readable title.
func resolvePeerIDCanonical(p tg.PeerClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass) (id, title string) {
	if p == nil {
		return "", ""
	}
	switch v := p.(type) {
	case *tg.PeerUser:
		id = fmt.Sprintf("user:%d", v.UserID)
		if u, ok := users[v.UserID]; ok {
			title = strings.TrimSpace(u.FirstName + " " + u.LastName)
			if u.Username != "" {
				title = "@" + u.Username
			}
		}
	case *tg.PeerChat:
		id = fmt.Sprintf("chat:%d", v.ChatID)
		if c, ok := chats[v.ChatID]; ok {
			if ch, ok2 := c.(*tg.Chat); ok2 {
				title = ch.Title
			}
		}
	case *tg.PeerChannel:
		id = fmt.Sprintf("channel:%d", v.ChannelID)
		if c, ok := chats[v.ChannelID]; ok {
			if ch, ok2 := c.(*tg.Channel); ok2 {
				title = ch.Title
				if ch.Username != "" {
					title = "@" + ch.Username
				}
			}
		}
	}
	return id, title
}

// extractSearchMaps pulls the user and chat maps out of a MessagesMessagesClass,
// which the search API uses for the same response type as history queries.
func extractSearchMaps(r tg.MessagesMessagesClass) (map[int64]*tg.User, map[int64]tg.ChatClass) {
	users := map[int64]*tg.User{}
	chats := map[int64]tg.ChatClass{}
	switch v := r.(type) {
	case *tg.MessagesMessages:
		fillUserChatIndex(users, chats, v.Users, v.Chats)
	case *tg.MessagesMessagesSlice:
		fillUserChatIndex(users, chats, v.Users, v.Chats)
	case *tg.MessagesChannelMessages:
		fillUserChatIndex(users, chats, v.Users, v.Chats)
	}
	return users, chats
}
