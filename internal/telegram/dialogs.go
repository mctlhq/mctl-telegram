package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type Dialog struct {
	ID              string    `json:"id"`
	Type            string    `json:"type"`
	Title           string    `json:"title"`
	Username        string    `json:"username,omitempty"`
	UnreadCount     int       `json:"unread_count"`
	LastMessageDate time.Time `json:"last_message_date,omitempty"`
	// TopMessageID is Dialog.TopMessage, the latest message id. mark_read
	// takes it as max_id. Omitted when Telegram did not report one.
	TopMessageID int `json:"top_message_id,omitempty"`
	// UnreadMentionsCount is Dialog.UnreadMentionsCount. Omitted when zero.
	UnreadMentionsCount int `json:"unread_mentions_count,omitempty"`
	// Pinned and Muted come from the dialog already returned by
	// messages.getDialogs. Omitted when false so a dialog that carries
	// neither marshals as it did before the fields existed.
	Pinned bool `json:"pinned,omitempty"`
	Muted  bool `json:"muted,omitempty"`
	// Archived is true when the dialog is in the archive folder, and also
	// when a folder listing found the member on the archive page.
	Archived bool `json:"archived,omitempty"`
	// IsBroadcast, IsMegagroup and IsForum split type "channel". Type stays
	// "channel" for both a broadcast channel and a supergroup so existing
	// callers keep working; these flags are how a client tells them apart.
	// A channel peer present only as ChannelForbidden is marked broadcast,
	// matching isBroadcastChannel. A peer missing from the reply is left
	// out entirely, as before.
	IsBroadcast bool `json:"is_broadcast,omitempty"`
	IsMegagroup bool `json:"is_megagroup,omitempty"`
	IsForum     bool `json:"is_forum,omitempty"`
}

// dialogQueryScan bounds how many dialogs a query reads. Each page is one
// messages.getDialogs call, which Telegram rate-limits (issue #995).
const dialogQueryScan = 500

// maxDialogPages bounds the pages one listing reads. Hidden chats do not use up
// the budget, so without it an account with very many of them would have no
// bound short of the whole list. A listing of several pages can make one more
// getDialogs call, to confirm it (unreadOnTop).
const maxDialogPages = 10

// ListDialogs returns up to `limit` dialogs from the operator's main dialog
// list, optionally filtered (case-insensitive substring) by `query`.
//
// Telegram returns about a hundred dialogs per call, so the list is paged
// until limit entries are found or it ends. A query reads up to
// dialogQueryScan dialogs. The FolderScan says how many were read and whether
// the result holds every match: Complete is false when the list goes on or
// matches were cut by limit.
//
// When cache and userID are provided it seeds the shared PeerCache with the
// access_hash for every peer read, so a follow-up get_messages/send_message
// for one of these dialogs resolves correctly instead of failing with
// PEER_ID_INVALID/CHANNEL_INVALID. Pass a nil cache / zero userID to skip seeding.
func ListDialogs(ctx context.Context, c *telegram.Client, limit int, query string, cache *PeerCache, userID int64) ([]Dialog, FolderScan, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return listDialogsPaged(ctx, folderFetch(ctx, c.API(), cache, userID), limit, query)
}

// listDialogsPaged is ListDialogs over an explicit page fetcher. A failed
// first page is an error; a later one ends the listing as incomplete, since
// what was already read is still right.
func listDialogsPaged(ctx context.Context, fetch func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error), limit int, query string) ([]Dialog, FolderScan, error) {
	budget := limit
	if query != "" {
		budget = dialogQueryScan
	}
	out := make([]Dialog, 0, limit)
	// counted holds the peers already read. A pinned dialog can come back on
	// a later page and must not count twice.
	counted := map[string]bool{}
	// skipped is how many of them can never be listed: hidden from this
	// client, or named by nothing in the reply. They do not use up the budget,
	// which counts listable chats, and are not reported in Scanned.
	skipped := 0
	// unnamed is set when a chat the caller may see was dropped because the
	// reply did not name it, so the result cannot hold every chat.
	unnamed := false
	// total is the largest size Telegram has reported. The list can shrink
	// between pages, and the latest size would then end the listing early.
	total := 0
	scan := FolderScan{}
	scanCap := func() int { return budget + skipped }
	req := &tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}}
	for pages := 0; pages < maxDialogPages && len(out) < limit && len(counted) < scanCap(); pages++ {
		// Always a full page: sizing it to what is left of the budget would
		// spend the page allowance a few dialogs at a time when many are hidden.
		// The budget is applied to the dialogs below.
		req.Limit = folderPageSize
		res, err := fetch(req)
		if err != nil {
			if pages == 0 {
				return nil, FolderScan{}, err
			}
			// The caller only sees complete=false, so say why here. The
			// class carries no peer data.
			slog.Warn("telegram: dialog listing cut short", "error_class", dialogPageErrorClass(err), "read", len(counted))
			break
		}
		page := folderPageOf(res, folderSpec{}, false, time.Time{}, "")
		if page.total < 0 {
			break
		}
		total = max(total, page.total)
		users, chats, dialogs := decodeDialogsResult(res)
		var unread []tg.DialogClass
		before := len(counted)
		cut := false
		for _, dc := range dialogs {
			d, ok := dc.(*tg.Dialog)
			if !ok {
				continue
			}
			key := peerClassKey(d.Peer)
			if counted[key] {
				continue
			}
			// Telegram can send pinned dialogs on top of the asked size.
			if len(counted) >= scanCap() {
				cut = true
				break
			}
			counted[key] = true
			if isHidden(ctx, key) {
				skipped++
				continue
			}
			if dialogFromPeer(d, users, chats) == nil {
				skipped++
				unnamed = true
				continue
			}
			unread = append(unread, d)
		}
		out = append(out, dialogEntries(unread, users, chats, dialogsTopMessages(res), query)...)
		scan.Scanned = len(counted) - skipped
		if _, whole := res.(*tg.MessagesDialogs); !cut && (whole || len(counted) >= total) {
			// One page is one answer. Across several the list can have
			// changed, which only a second look at its top shows.
			scan.Complete = pages == 0 || len(out) > limit || !unreadOnTop(fetch, counted)
			break
		}
		// A page with nothing new means the cursor does not move. Message ids
		// repeat across channels, so the cursor itself cannot show that.
		next, ok := page.next()
		if !ok || len(counted) == before {
			break
		}
		req = next
	}
	if len(out) > limit {
		out = out[:limit]
		scan.Complete = false
	}
	if unnamed {
		scan.Complete = false
	}
	return out, scan, nil
}

// unreadOnTop reports whether the top of the list now holds a dialog the pages
// did not: one created, or moved up by a new message, while they were read. It
// also reports a list that now counts more dialogs than were read, wherever in
// it the new ones are.
// Telegram gives no snapshot, and without this a deleted chat could make up the
// count for it. A failed or unusable answer counts as unread, since the listing
// cannot then be called complete.
func unreadOnTop(fetch func(*tg.MessagesGetDialogsRequest) (tg.MessagesDialogsClass, error), counted map[string]bool) bool {
	res, err := fetch(&tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: folderPageSize})
	if err != nil {
		slog.Warn("telegram: dialog listing not confirmed", "error_class", dialogPageErrorClass(err), "read", len(counted))
		return true
	}
	_, _, dialogs := decodeDialogsResult(res)
	if len(dialogs) == 0 {
		return true
	}
	if slice, ok := res.(*tg.MessagesDialogsSlice); ok && slice.Count > len(counted) {
		return true
	}
	for _, dc := range dialogs {
		if d, ok := dc.(*tg.Dialog); ok && !counted[peerClassKey(d.Peer)] {
			return true
		}
	}
	return false
}

// dialogPageErrorClass names why a dialog page failed: the MTProto error type,
// such as FLOOD_WAIT, or "other".
func dialogPageErrorClass(err error) string {
	if rpcErr, ok := tgerr.As(err); ok {
		return rpcErr.Type
	}
	return "other"
}

func matchesQuery(d Dialog, query string) bool {
	q := strings.ToLower(query)
	return q == "" || strings.Contains(strings.ToLower(d.Title), q) ||
		strings.Contains(strings.ToLower(d.Username), q)
}

// dialogEntries maps MessagesGetDialogs dialogs (plus the sibling message
// objects) into []Dialog. LastMessageDate is taken from the top-message
// object when present; missing or undated messages leave the zero time.
func dialogEntries(dialogs []tg.DialogClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass, messages []tg.MessageClass, query string) []Dialog {
	dates := topMessageDates(messages)
	out := make([]Dialog, 0, len(dialogs))
	for _, dc := range dialogs {
		d, ok := dc.(*tg.Dialog)
		if !ok {
			continue
		}
		entry := dialogFromPeer(d, users, chats)
		if entry == nil {
			continue
		}
		if ts, ok := lastMessageDateFor(d, dates); ok {
			entry.LastMessageDate = ts
		}
		if !matchesQuery(*entry, query) {
			continue
		}
		out = append(out, *entry)
	}
	return out
}

// ResolveUserPeerFromDialogs recovers a hash-bearing InputPeerUser when a
// short update did not include Entities.Users. UpdateShortMessage commonly
// has exactly that shape, so relying only on update-local entities leaves a
// zero access_hash and makes messages.sendMessage fail with PEER_ID_INVALID.
//
// The most recent 200 dialogs are sufficient for an actively messaging peer;
// the result is also seeded into the shared cache and persisted by the caller.
func ResolveUserPeerFromDialogs(ctx context.Context, c *telegram.Client, peerTGID int64, cache *PeerCache, userID int64) (*tg.InputPeerUser, error) {
	peerSpec := fmt.Sprintf("user:%d", peerTGID)
	if cache != nil {
		if cached, ok := cache.Get(userID, peerSpec); ok {
			if peer, ok := cached.(*tg.InputPeerUser); ok && peer.AccessHash != 0 {
				return peer, nil
			}
		}
	}
	res, err := c.API().MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      200,
		OffsetPeer: &tg.InputPeerEmpty{},
	})
	if err != nil {
		return nil, fmt.Errorf("MessagesGetDialogs: %w", err)
	}
	users, chats, _ := decodeDialogsResult(res)
	seedPeerCache(cache, userID, users, chats)
	u, ok := users[peerTGID]
	if !ok || u == nil || u.Min || u.AccessHash == 0 {
		return nil, fmt.Errorf("user:%d has no resolvable access hash in recent dialogs", peerTGID)
	}
	peer := &tg.InputPeerUser{UserID: peerTGID, AccessHash: u.AccessHash}
	if cache != nil {
		cache.Set(userID, peerSpec, peer)
	}
	return peer, nil
}

func decodeDialogsResult(r tg.MessagesDialogsClass) (users map[int64]*tg.User, chats map[int64]tg.ChatClass, dialogs []tg.DialogClass) {
	users = make(map[int64]*tg.User)
	chats = make(map[int64]tg.ChatClass)
	switch v := r.(type) {
	case *tg.MessagesDialogs:
		dialogs = v.Dialogs
		fillUserChatIndex(users, chats, v.Users, v.Chats)
	case *tg.MessagesDialogsSlice:
		dialogs = v.Dialogs
		fillUserChatIndex(users, chats, v.Users, v.Chats)
	case *tg.MessagesDialogsNotModified:
		// nothing
	}
	return users, chats, dialogs
}

func dialogsTopMessages(r tg.MessagesDialogsClass) []tg.MessageClass {
	switch v := r.(type) {
	case *tg.MessagesDialogs:
		return v.Messages
	case *tg.MessagesDialogsSlice:
		return v.Messages
	default:
		return nil
	}
}

type topMessageKey struct {
	peer string
	id   int
}

func peerClassKey(p tg.PeerClass) string {
	switch v := p.(type) {
	case *tg.PeerUser:
		return fmt.Sprintf("user:%d", v.UserID)
	case *tg.PeerChat:
		return fmt.Sprintf("chat:%d", v.ChatID)
	case *tg.PeerChannel:
		return fmt.Sprintf("channel:%d", v.ChannelID)
	default:
		return ""
	}
}

// topMessageDates maps (peer, message id) to the message Date from a
// MessagesGetDialogs result. Message IDs are not globally unique (each
// channel has its own id space), so the peer is part of the key. Messages
// with Date==0 are skipped so callers do not invent timestamps.
func topMessageDates(messages []tg.MessageClass) map[topMessageKey]time.Time {
	out := make(map[topMessageKey]time.Time, len(messages))
	for _, m := range messages {
		id, date, peer, ok := messageIDDatePeer(m)
		if !ok || date == 0 {
			continue
		}
		key := peerClassKey(peer)
		if key == "" {
			continue
		}
		out[topMessageKey{peer: key, id: id}] = time.Unix(int64(date), 0).UTC()
	}
	return out
}

func messageIDDatePeer(m tg.MessageClass) (id, date int, peer tg.PeerClass, ok bool) {
	switch v := m.(type) {
	case *tg.Message:
		return v.ID, v.Date, v.PeerID, true
	case *tg.MessageService:
		return v.ID, v.Date, v.PeerID, true
	default:
		return 0, 0, nil, false
	}
}

func lastMessageDateFor(d *tg.Dialog, dates map[topMessageKey]time.Time) (time.Time, bool) {
	if d == nil || d.TopMessage == 0 {
		return time.Time{}, false
	}
	ts, ok := dates[topMessageKey{peer: peerClassKey(d.Peer), id: d.TopMessage}]
	if !ok || ts.IsZero() {
		return time.Time{}, false
	}
	return ts, true
}

func fillUserChatIndex(users map[int64]*tg.User, chats map[int64]tg.ChatClass, us []tg.UserClass, cs []tg.ChatClass) {
	for _, u := range us {
		if user, ok := u.(*tg.User); ok {
			users[user.ID] = user
		}
	}
	for _, c := range cs {
		switch chat := c.(type) {
		case *tg.Chat:
			chats[chat.ID] = chat
		case *tg.Channel:
			chats[chat.ID] = chat
		case *tg.ChatForbidden:
			chats[chat.ID] = chat
		case *tg.ChannelForbidden:
			chats[chat.ID] = chat
		}
	}
}

func dialogFromPeer(d *tg.Dialog, users map[int64]*tg.User, chats map[int64]tg.ChatClass) *Dialog {
	switch p := d.Peer.(type) {
	case *tg.PeerUser:
		u, ok := users[p.UserID]
		if !ok {
			return nil
		}
		title := strings.TrimSpace(u.FirstName + " " + u.LastName)
		if title == "" {
			title = u.Username
		}
		entry := &Dialog{
			ID:          fmt.Sprintf("user:%d", u.ID),
			Type:        "user",
			Title:       title,
			Username:    u.Username,
			UnreadCount: d.UnreadCount,
		}
		applyDialogState(entry, d)
		return entry
	case *tg.PeerChat:
		c, ok := chats[p.ChatID]
		if !ok {
			return nil
		}
		ch, _ := c.(*tg.Chat)
		title := ""
		if ch != nil {
			title = ch.Title
		}
		entry := &Dialog{
			ID:          fmt.Sprintf("chat:%d", p.ChatID),
			Type:        "chat",
			Title:       title,
			UnreadCount: d.UnreadCount,
		}
		applyDialogState(entry, d)
		return entry
	case *tg.PeerChannel:
		c, ok := chats[p.ChannelID]
		if !ok {
			return nil
		}
		ch, _ := c.(*tg.Channel)
		title := ""
		username := ""
		if ch != nil {
			title = ch.Title
			username = ch.Username
		}
		entry := &Dialog{
			ID:          fmt.Sprintf("channel:%d", p.ChannelID),
			Type:        "channel",
			Title:       title,
			Username:    username,
			UnreadCount: d.UnreadCount,
			// ChannelForbidden has no megagroup bit; isBroadcastChannel
			// counts it as broadcast.
			IsBroadcast: true,
		}
		if ch != nil {
			entry.IsMegagroup = ch.Megagroup
			entry.IsBroadcast = !ch.Megagroup
			entry.IsForum = ch.Forum
		}
		applyDialogState(entry, d)
		return entry
	}
	return nil
}

// applyDialogState copies the dialog flags messages.getDialogs already
// returned. It does not make another Telegram call.
func applyDialogState(entry *Dialog, d *tg.Dialog) {
	if entry == nil || d == nil {
		return
	}
	if d.TopMessage > 0 {
		entry.TopMessageID = d.TopMessage
	}
	if d.UnreadMentionsCount > 0 {
		entry.UnreadMentionsCount = d.UnreadMentionsCount
	}
	entry.Pinned = d.Pinned
	if folderID, ok := d.GetFolderID(); ok && folderID == 1 {
		entry.Archived = true
	}
	entry.Muted = dialogMuted(d.NotifySettings, time.Now())
}

// dialogMuted reports a dialog whose notify settings mute it right now.
// mute_until in the future (including Telegram's "mute forever" timestamp)
// and an explicit silent flag both count. Absent settings are not muted.
func dialogMuted(n tg.PeerNotifySettings, now time.Time) bool {
	if silent, ok := n.GetSilent(); ok && silent {
		return true
	}
	until, ok := n.GetMuteUntil()
	if !ok || until <= 0 {
		return false
	}
	return int64(until) > now.Unix()
}
