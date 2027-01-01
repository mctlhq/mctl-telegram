package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/mctlhq/mctl-telegram/internal/sanitize"
)

// MediaInfo describes non-text content attached to a Telegram message.
// It is nil when the message carries no media or only a web-page preview that
// was already included in a text body. All fields except MediaType are omitted
// when zero or not applicable.
type MediaInfo struct {
	MediaType string `json:"media_type"`
	MimeType  string `json:"mime_type,omitempty"`
	FileName  string `json:"file_name,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Duration  int    `json:"duration,omitempty"` // seconds
}

type Message struct {
	ID               int    `json:"id"`
	ReplyToMessageID int    `json:"reply_to_message_id,omitempty"`
	Peer             string `json:"peer"`
	PeerTitle        string `json:"peer_title,omitempty"`
	From             string `json:"from,omitempty"`
	// FromID is the sender as a peer id ("user:<id>", "channel:<id>"). It is
	// set whenever Telegram names a sender, also when From stays empty.
	FromID    string     `json:"from_id,omitempty"`
	Text      string     `json:"text"`
	Date      time.Time  `json:"date"`
	MediaInfo *MediaInfo `json:"media_info,omitempty"`
	// Links are the text-URL entities of the message (see DecodeLinks).
	Links []Link `json:"links,omitempty"`
	// MediaData holds the raw bytes of the message's media as a
	// standard-base64 string. It is non-nil only when the caller requested
	// inline bulk media fetch (get_messages/get_unread_messages
	// fetch_media=true) and the item was successfully downloaded within the
	// per-call cap and size limits. GetMessages and GetUnreadMessages never
	// populate this field; it stays nil for those callers.
	MediaData *string `json:"media_data,omitempty"`
}

// DecodeMediaInfo inspects a message's media field and returns a *MediaInfo
// describing it, or nil when no downloadable or displayable media is attached.
func DecodeMediaInfo(media tg.MessageMediaClass) *MediaInfo {
	if media == nil {
		return nil
	}
	switch m := media.(type) {
	case *tg.MessageMediaEmpty:
		return nil

	case *tg.MessageMediaPhoto:
		info := &MediaInfo{MediaType: "photo"}
		if photo, ok := m.Photo.(*tg.Photo); ok {
			// Find the largest size by area (W*H). Both plain and
			// progressive-JPEG entries carry W/H; modern servers often return
			// ONLY photoSizeProgressive for the full-resolution rendition, so
			// skipping it would report thumbnail dimensions.
			bestArea := 0
			for _, sz := range photo.Sizes {
				var w, h int
				switch ps := sz.(type) {
				case *tg.PhotoSize:
					w, h = ps.W, ps.H
				case *tg.PhotoSizeProgressive:
					w, h = ps.W, ps.H
				default:
					continue
				}
				if area := w * h; area > bestArea {
					bestArea = area
					info.Width = w
					info.Height = h
				}
			}
		}
		return info

	case *tg.MessageMediaDocument:
		doc, ok := m.Document.(*tg.Document)
		if !ok {
			return &MediaInfo{MediaType: "document"}
		}
		info := &MediaInfo{
			MimeType: doc.MimeType,
			Size:     doc.Size,
		}
		// Determine MediaType from document attributes. Sticker and audio
		// (voice or music) attributes win immediately — audio overrides any
		// video/animation classification set by an earlier attribute. Video
		// and animation only fill an empty slot, so whichever appears first
		// in the attribute list wins between them; anything left
		// unclassified falls back to "document".
		for _, attr := range doc.Attributes {
			switch a := attr.(type) {
			case *tg.DocumentAttributeSticker:
				info.MediaType = "sticker"
				return info
			case *tg.DocumentAttributeAudio:
				if a.Voice {
					info.MediaType = "voice"
				} else {
					info.MediaType = "audio"
				}
				info.Duration = a.Duration
				return info
			case *tg.DocumentAttributeVideo:
				if info.MediaType == "" {
					info.MediaType = "video"
					info.Duration = int(a.Duration)
					info.Width = a.W
					info.Height = a.H
				}
			case *tg.DocumentAttributeAnimated:
				if info.MediaType == "" {
					info.MediaType = "animation"
				}
			case *tg.DocumentAttributeFilename:
				// Sender-controlled string that leaves the tool as plain JSON
				// metadata (file_name), OUTSIDE the <telegram-content> wrapper
				// used for message text — sanitize it so control characters,
				// invisible chars, and multi-kilobyte instruction payloads
				// can't ride along. 255 runes matches common FS limits.
				info.FileName = sanitizeFileName(a.FileName)
			}
		}
		if info.MediaType == "" {
			info.MediaType = "document"
		}
		return info

	case *tg.MessageMediaWebPage:
		return &MediaInfo{MediaType: "web_page"}

	case *tg.MessageMediaContact:
		return &MediaInfo{MediaType: "contact"}

	case *tg.MessageMediaGeo:
		return &MediaInfo{MediaType: "location"}

	case *tg.MessageMediaGeoLive:
		return &MediaInfo{MediaType: "location"}

	case *tg.MessageMediaPoll:
		return &MediaInfo{MediaType: "poll"}

	default:
		return &MediaInfo{MediaType: "unsupported"}
	}
}

// clampLimit clamps a caller-supplied page size to the [1, 200] range,
// defaulting non-positive values to 50.
func clampLimit(limit int) int {
	if limit <= 0 {
		return 50
	} else if limit > 200 {
		return 200
	}
	return limit
}

// sanitizeFileName cleans a sender-controlled document filename for
// inclusion as plain JSON metadata in tool results. Unlike message text it
// is not wrapped in a <telegram-content> boundary, so it must not carry
// control/invisible characters or oversized payloads. Blank-after-cleaning
// values become "" (field is omitempty), not the "[empty]" sentinel.
func sanitizeFileName(name string) string {
	cleaned := sanitize.Name(name, 255)
	if cleaned == "[empty]" {
		return ""
	}
	return cleaned
}

// GetUnreadMessages walks the dialog list (limit-bounded) and pulls up to
// `limit` total unread messages, scoped to one peer if provided. When peer
// is omitted, users, legacy chats, and megagroup/supergroups are fetched
// first; broadcast channels fill any leftover limit.
//
// For every broadcast channel whose posts are returned, the channel's
// sponsored messages come back in the *Sponsored result (Telegram API terms
// §3.3). With bc off, broadcast channels are not read (issue #851): an
// unscoped call skips them, and a call scoped to one fails with
// ErrBroadcastContent.
func GetUnreadMessages(ctx context.Context, c *telegram.Client, peerSpec string, limit int, bc BroadcastContent) ([]Message, *Sponsored, error) {
	msgs, _, sp, err := GetUnreadMessagesRaw(ctx, c, peerSpec, limit, bc)
	return msgs, sp, err
}

// GetUnreadMessagesRaw is GetUnreadMessages plus the raw *tg.Message slice
// backing the decoded messages (same order, service messages excluded) —
// needed by the fetch_media=true bulk-download path so it can extract file
// locations without a second Telegram API round-trip. GetUnreadMessages is a
// thin wrapper that discards the raw slice.
func GetUnreadMessagesRaw(ctx context.Context, c *telegram.Client, peerSpec string, limit int, bc BroadcastContent) ([]Message, []*tg.Message, *Sponsored, error) {
	return getUnreadMessagesWith(ctx, c.API(), peerSpec, limit, bc)
}

func getUnreadMessagesWith(ctx context.Context, api *tg.Client, peerSpec string, limit int, bc BroadcastContent) ([]Message, []*tg.Message, *Sponsored, error) {
	limit = clampLimit(limit)

	dlgRes, err := api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
		Limit:      100,
		OffsetPeer: &tg.InputPeerEmpty{},
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("MessagesGetDialogs: %w", err)
	}
	users, chats, dialogs := decodeDialogsResult(dlgRes)
	return unreadFromDialogs(ctx, api, dialogs, users, chats, peerSpec, limit, bc)
}

// GetUnreadMessagesInFolderRaw is GetUnreadMessagesRaw over the members of
// chat folder folderID instead of the 100 most recent dialogs. The folder
// is evaluated over the same window ListDialogsInFolder scans, and the
// returned FolderScan says whether that window covered every dialog, so an
// incomplete scan may miss a member with unread messages.
func GetUnreadMessagesInFolderRaw(ctx context.Context, c *telegram.Client, folderID, limit int, bc BroadcastContent, cache *PeerCache, userID int64) ([]Message, []*tg.Message, *Sponsored, FolderScan, error) {
	return getUnreadMessagesInFolderWith(ctx, c.API(), folderID, limit, bc, cache, userID)
}

func getUnreadMessagesInFolderWith(ctx context.Context, api *tg.Client, folderID, limit int, bc BroadcastContent, cache *PeerCache, userID int64) ([]Message, []*tg.Message, *Sponsored, FolderScan, error) {
	limit = clampLimit(limit)
	spec, err := loadFolderSpec(ctx, api, folderID)
	if err != nil {
		return nil, nil, nil, FolderScan{}, err
	}
	members, err := scanFolder(folderFetch(ctx, api, cache, userID), spec, time.Now(), "")
	if err != nil {
		return nil, nil, nil, FolderScan{}, err
	}
	dialogs := make([]tg.DialogClass, len(members.raw))
	for i, d := range members.raw {
		dialogs[i] = d
	}
	msgs, raw, sp, err := unreadFromDialogs(ctx, api, dialogs, members.users, members.chats, "", limit, bc)
	if err != nil {
		return nil, nil, nil, FolderScan{}, err
	}
	return msgs, raw, sp, members.scan, nil
}

// unreadFromDialogs reads the unread messages of dialogs: of the one named
// by peerSpec, or of every visible dialog when peerSpec is "".
func unreadFromDialogs(ctx context.Context, api *tg.Client, dialogs []tg.DialogClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass, peerSpec string, limit int, bc BroadcastContent) ([]Message, []*tg.Message, *Sponsored, error) {
	sp := &Sponsored{}
	var targets []unreadTarget

	var peerFound bool // true if peerSpec matched a dialog entry (even with 0 unread)
	for _, dc := range dialogs {
		d, ok := dc.(*tg.Dialog)
		if !ok {
			continue
		}
		hint := dialogFromPeer(d, users, chats)
		if hint == nil {
			continue
		}
		// Apply peer filter before the unread gate so peerFound is set even
		// when the matching peer has zero unread messages.
		if peerSpec != "" && hint.ID != peerSpec && !matchUsername(hint.Username, peerSpec) {
			continue
		}
		if isHidden(ctx, hint.ID) {
			// Named explicitly: refuse. Part of the all-chats scan: skip,
			// so the limit is filled from visible chats.
			if peerSpec != "" {
				return nil, nil, nil, ErrPeerHidden
			}
			continue
		}
		broadcast := isBroadcastChannel(d.Peer, chats)
		refused := broadcast && !bool(bc)
		if peerSpec != "" {
			peerFound = true
			if refused {
				return nil, nil, nil, &broadcastContentError{peer: peerSpec}
			}
		}
		if refused || d.UnreadCount == 0 {
			continue
		}
		input := inputPeerFromPeer(d.Peer, users, chats)
		if input == nil {
			continue
		}
		targets = append(targets, unreadTarget{
			input:     input,
			dialog:    d,
			hint:      hint,
			broadcast: broadcast,
		})
	}

	// Peer explicitly requested but absent from the dialog list → actionable error.
	// Peer found with zero unread messages → correct result is an empty slice.
	if peerSpec != "" && len(targets) == 0 {
		if !peerFound {
			return nil, nil, nil, fmt.Errorf("peer %q not found in recent dialogs — use get_messages for this peer's full history", peerSpec)
		}
		return []Message{}, nil, sp, nil
	}

	// Default (unscoped) fetch: DMs and groups first so a broadcast
	// channel with tens of thousands of unread cannot starve the limit.
	// Broadcast channels stay in the list and fill leftover capacity.
	if peerSpec == "" {
		targets = orderUnreadTargets(targets)
	}

	out := make([]Message, 0, limit)
	rawOut := make([]*tg.Message, 0, limit)
	var sponsoredQueried, sponsoredSkipped int
	for _, t := range targets {
		if len(out) >= limit {
			break
		}
		take := t.dialog.UnreadCount
		if take > 50 {
			take = 50
		}
		if remaining := limit - len(out); take > remaining {
			take = remaining
		}
		hist, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:  t.input,
			Limit: take,
		})
		if err != nil {
			continue
		}
		decoded, raw := decodeMessagesRaw(hist, t.hint, users, chats, take)
		out = append(out, decoded...)
		rawOut = append(rawOut, raw...)
		if t.broadcast && len(decoded) > 0 {
			if ch, ok := t.input.(*tg.InputPeerChannel); ok {
				if sponsoredQueried < maxSponsoredChannelsPerCall {
					sponsoredQueried++
					fetchSponsored(ctx, api, ch.ChannelID, t.input, len(decoded), sp)
				} else {
					// Not asked, so unknown: never "no ads".
					sp.Unavailable = append(sp.Unavailable, fmt.Sprintf("channel:%d", ch.ChannelID))
					sponsoredSkipped++
				}
			}
		}
	}
	if sponsoredSkipped > 0 {
		slog.Info("sponsored messages not fetched: per-call channel cap", "cap", maxSponsoredChannelsPerCall, "skipped", sponsoredSkipped)
	}
	return out, rawOut, sp, nil
}

// maxSponsoredChannelsPerCall bounds the messages.getSponsoredMessages calls
// one unscoped get_unread_messages makes (issue #906): the calls are serial,
// one per broadcast channel with posts in the result. Channels past the cap
// still return their posts and are listed in Sponsored.Unavailable.
const maxSponsoredChannelsPerCall = 10

type unreadTarget struct {
	input     tg.InputPeerClass
	dialog    *tg.Dialog
	hint      *Dialog
	broadcast bool // true for broadcast channels, not megagroup/supergroups
}

// isBroadcastChannel reports whether p is a broadcast channel. Legacy chats
// (PeerChat) and megagroup/supergroups (Channel.Megagroup) are groups and
// return false. A channel missing from chats, or present only as
// ChannelForbidden, counts as broadcast: with BroadcastContent off its
// content is refused unless it is known to be a group (issue #851), and with
// it on its sponsored messages are fetched. dialogFromPeer maps every
// PeerChannel to Type "channel", so callers must not use hint.Type for this
// decision.
func isBroadcastChannel(p tg.PeerClass, chats map[int64]tg.ChatClass) bool {
	v, ok := p.(*tg.PeerChannel)
	if !ok {
		return false
	}
	c, ok := chats[v.ChannelID]
	if !ok {
		return true
	}
	ch, ok := c.(*tg.Channel)
	if !ok {
		return true
	}
	return !ch.Megagroup
}

// orderUnreadTargets puts DMs and groups (legacy chats and megagroups)
// ahead of broadcast channels, preserving relative order within each
// bucket. Used only for the unscoped get_unread_messages path so broadcast
// channels cannot consume the entire limit before a DM is considered.
// Channels are not dropped.
func orderUnreadTargets(targets []unreadTarget) []unreadTarget {
	if len(targets) < 2 {
		return targets
	}
	high := make([]unreadTarget, 0, len(targets))
	low := make([]unreadTarget, 0)
	for _, t := range targets {
		if t.broadcast {
			low = append(low, t)
			continue
		}
		high = append(high, t)
	}
	return append(high, low...)
}

func inputPeerFromPeer(p tg.PeerClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass) tg.InputPeerClass {
	switch v := p.(type) {
	case *tg.PeerUser:
		if u, ok := users[v.UserID]; ok {
			return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}
		}
	case *tg.PeerChat:
		return &tg.InputPeerChat{ChatID: v.ChatID}
	case *tg.PeerChannel:
		if c, ok := chats[v.ChannelID]; ok {
			if ch, ok2 := c.(*tg.Channel); ok2 {
				return &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}
			}
		}
	}
	return nil
}

// seedPeerCache populates the shared PeerCache with InputPeer values (including
// the access_hash) for every entity returned alongside a dialog list, keyed by
// the same canonical peer specs that ListDialogs/dialogFromPeer emit
// ("user:<id>", "chat:<id>", "channel:<id>").
//
// This is the access-hash source of truth: MTProto rejects messages.* requests
// for users and channels whose InputPeer carries a zero access_hash
// (PEER_ID_INVALID / CHANNEL_INVALID). ResolvePeer can only build a zero-hash
// InputPeer from a bare numeric "channel:<id>" spec, so without this seeding a
// follow-up get_messages/send_message that misses the live dialog scan fails.
// Seeding from the dialog entities lets ResolvePeerCached return a hash-bearing
// peer instead. No-op when cache is nil or userID is 0.
func seedPeerCache(cache *PeerCache, userID int64, users map[int64]*tg.User, chats map[int64]tg.ChatClass) {
	if cache == nil || userID == 0 {
		return
	}
	for _, u := range users {
		// Skip unusable access hashes. A zero hash obviously can't resolve, and a
		// "min" user (https://core.telegram.org/api/min) carries an access hash
		// valid only for limited contexts (e.g. profile photos) — NOT for
		// messages.* APIs, which still return PEER_ID_INVALID. Seeding either
		// would also overwrite a good full hash previously cached via
		// ContactsResolveUsername.
		if u == nil || u.Min || u.AccessHash == 0 {
			continue
		}
		cache.Set(userID, fmt.Sprintf("user:%d", u.ID),
			&tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash})
	}
	for _, c := range chats {
		switch ch := c.(type) {
		case *tg.Channel:
			// Same guard as users: skip min channels and zero hashes — neither is
			// usable for messages.getHistory and both would clobber a good entry.
			if ch.Min || ch.AccessHash == 0 {
				continue
			}
			cache.Set(userID, fmt.Sprintf("channel:%d", ch.ID),
				&tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash})
		case *tg.Chat:
			// Basic groups need no access hash.
			cache.Set(userID, fmt.Sprintf("chat:%d", ch.ID),
				&tg.InputPeerChat{ChatID: ch.ID})
		}
	}
}

// decodeMessages decodes a messages.getHistory-shaped response into
// []Message, dropping service messages (joins, pins) and truncating to max.
func decodeMessages(r tg.MessagesMessagesClass, hint *Dialog, users map[int64]*tg.User, chats map[int64]tg.ChatClass, max int) []Message {
	out, _ := decodeMessagesRaw(r, hint, users, chats, max)
	return out
}

// decodeMessagesRaw is decodeMessages but also returns the underlying
// []*tg.Message slice backing the decoded messages, in the same order and
// with the same max-truncation and service-message filtering applied. Used
// by GetMessagesRaw/GetUnreadMessagesRaw so the fetch_media=true bulk-download
// path can extract file locations from the already-fetched wire messages
// without a second Telegram API round-trip.
func decodeMessagesRaw(r tg.MessagesMessagesClass, hint *Dialog, users map[int64]*tg.User, chats map[int64]tg.ChatClass, max int) ([]Message, []*tg.Message) {
	var raw []tg.MessageClass
	switch v := r.(type) {
	case *tg.MessagesMessages:
		raw = v.Messages
	case *tg.MessagesMessagesSlice:
		raw = v.Messages
	case *tg.MessagesChannelMessages:
		raw = v.Messages
	}
	users, chats = withReplyEntities(r, users, chats)
	out := make([]Message, 0, len(raw))
	rawOut := make([]*tg.Message, 0, len(raw))
	for _, m := range raw {
		msg, ok := m.(*tg.Message)
		if !ok {
			continue
		}
		out = append(out, Message{
			ID:               msg.ID,
			ReplyToMessageID: replyToMessageID(msg),
			Peer:             hint.ID,
			PeerTitle:        hint.Title,
			From:             resolveSender(msg.FromID, users, chats),
			FromID:           senderID(msg.FromID),
			Text:             msg.Message,
			Date:             time.Unix(int64(msg.Date), 0).UTC(),
			MediaInfo:        DecodeMediaInfo(msg.Media),
			Links:            messageLinks(msg),
		})
		rawOut = append(rawOut, msg)
		if len(out) >= max {
			break
		}
	}
	return out, rawOut
}

// historyCursor computes the backward-pagination cursor for a
// messages.getHistory response.
//
// It must be derived from the raw entries, not the decoded []Message:
// decodeMessages drops service messages (joins, pins), so a post-filter
// length check would suppress the cursor while older history still exists.
//
// End-of-history detection relies on the response type, not on comparing
// len(raw) against the requested limit: Telegram may return fewer entries
// than requested even when more history remains (its server-side page size
// caps below the advertised limit=200), so a "short page" is NOT a reliable
// end signal. A messages.messages response IS reliable — Telegram sends that
// constructor only when the result contains the complete history. Slice and
// channel responses are partial by construction, so any non-empty one gets a
// cursor; the paging client terminates on the eventual empty response, which
// carries no cursor.
func historyCursor(r tg.MessagesMessagesClass) int {
	var raw []tg.MessageClass
	switch v := r.(type) {
	case *tg.MessagesMessages:
		// Complete history — nothing older remains.
		return 0
	case *tg.MessagesMessagesSlice:
		raw = v.Messages
	case *tg.MessagesChannelMessages:
		raw = v.Messages
	}
	minID := 0
	for _, m := range raw {
		if id := m.GetID(); minID == 0 || id < minID {
			minID = id
		}
	}
	return minID
}

// senderID is the peer id of a message's sender, or "" when Telegram names
// none.
func senderID(from tg.PeerClass) string {
	id, _ := resolvePeerIDCanonical(from, nil, nil)
	return id
}

// withReplyEntities adds the users and chats a history reply carries to the
// ones the caller already has. A sender is often in no dialog, so the dialog
// list alone cannot name them. A min entity does not replace a full one. The
// maps passed in are not modified.
func withReplyEntities(r tg.MessagesMessagesClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass) (map[int64]*tg.User, map[int64]tg.ChatClass) {
	replyUsers, replyChats := extractSearchMaps(r)
	outUsers := make(map[int64]*tg.User, len(users)+len(replyUsers))
	maps.Copy(outUsers, users)
	for id, u := range replyUsers {
		if outUsers[id] == nil || !u.Min {
			outUsers[id] = u
		}
	}
	outChats := make(map[int64]tg.ChatClass, len(chats)+len(replyChats))
	maps.Copy(outChats, replyChats)
	maps.Copy(outChats, chats)
	return outUsers, outChats
}

func resolveSender(from tg.PeerClass, users map[int64]*tg.User, chats map[int64]tg.ChatClass) string {
	if from == nil {
		return ""
	}
	switch v := from.(type) {
	case *tg.PeerUser:
		if u, ok := users[v.UserID]; ok {
			if u.Username != "" {
				return "@" + u.Username
			}
			return strings.TrimSpace(u.FirstName + " " + u.LastName)
		}
	case *tg.PeerChannel:
		if c, ok := chats[v.ChannelID]; ok {
			if ch, ok2 := c.(*tg.Channel); ok2 {
				if ch.Username != "" {
					return "@" + ch.Username
				}
				return ch.Title
			}
		}
	}
	return ""
}

// GetMessages fetches the last `limit` messages from a specific peer
// regardless of read/unread state.
//
// beforeID, when non-zero, is passed as OffsetID to messages.getHistory so
// only messages with ID strictly less than beforeID are returned, enabling
// backward keyset pagination. Pass 0 to start from the most recent message.
//
// The second return value is the next_before_id cursor: pass it as beforeID
// on the next call to page further back, and stop when it is 0 — that is the
// only end-of-history signal. It is computed from the raw history page, so
// it stays correct even when service messages are filtered out of the
// returned slice. An empty message slice with a non-zero cursor is valid
// (the page contained only service messages) — keep paging until the cursor
// is absent.
//
// cache and userID enable peer resolution caching; pass nil and 0 to disable.
//
// When the peer is a broadcast channel and the page holds posts, the
// channel's sponsored messages come back in the *Sponsored result (Telegram
// API terms §3.3). With bc off, a broadcast channel fails with
// ErrBroadcastContent before its history is fetched (issue #851).
func GetMessages(ctx context.Context, c *telegram.Client, peerSpec string, limit int, beforeID int, cache *PeerCache, userID int64, bc BroadcastContent) ([]Message, int, *Sponsored, error) {
	msgs, _, cursor, sp, err := GetMessagesRaw(ctx, c, peerSpec, limit, beforeID, cache, userID, bc)
	return msgs, cursor, sp, err
}

// GetMessagesRaw is GetMessages plus the raw []*tg.Message slice backing the
// decoded page (same order, service messages excluded) — needed by the
// fetch_media=true bulk-download path so it can extract file locations
// without a second Telegram API round-trip. GetMessages is a thin wrapper
// that discards the raw slice.
func GetMessagesRaw(ctx context.Context, c *telegram.Client, peerSpec string, limit int, beforeID int, cache *PeerCache, userID int64, bc BroadcastContent) ([]Message, []*tg.Message, int, *Sponsored, error) {
	// getMessagesWith scans the dialog list before it resolves, so the
	// resolution here does not read it again.
	resolve := func(ctx context.Context) (tg.InputPeerClass, error) {
		direct := func(ctx context.Context) (tg.InputPeerClass, error) {
			return ResolvePeer(ctx, c, peerSpec)
		}
		return resolvePeerCachedWith(ctx, nil, direct, peerSpec, cache, userID)
	}
	var reResolve func(context.Context) (tg.InputPeerClass, error)
	if cache != nil {
		// Evict the stale entry and resolve once more.
		reResolve = func(ctx context.Context) (tg.InputPeerClass, error) {
			cache.Evict(userID, peerSpec)
			return resolve(ctx)
		}
	}
	return getMessagesWith(ctx, c.API(), resolve, reResolve, peerSpec, limit, beforeID, cache, userID, bc)
}

// getMessagesWith is GetMessagesRaw over an explicit API client. resolve is
// the direct resolution used when peerSpec is not in the dialog list;
// reResolve, when non-nil, is the single retry after Telegram rejects the
// resolved peer as invalid.
func getMessagesWith(ctx context.Context, api *tg.Client, resolve, reResolve func(context.Context) (tg.InputPeerClass, error), peerSpec string, limit int, beforeID int, cache *PeerCache, userID int64, bc BroadcastContent) ([]Message, []*tg.Message, int, *Sponsored, error) {
	if peerSpec == "" {
		return nil, nil, 0, nil, fmt.Errorf("peer is required")
	}
	limit = clampLimit(limit)
	sp := &Sponsored{}

	// The dialog list comes from a short-lived per-account snapshot, so a
	// burst of parallel reads costs one getDialogs instead of one each. A
	// peer missing from a snapshot gets one live re-fetch before the direct
	// resolution below, so a dialog opened since the snapshot is still found.
	var dlgRes tg.MessagesDialogsClass
	for fresh := false; ; fresh = true {
		res, cached, err := cache.recentDialogs(ctx, api, userID, fresh)
		if err != nil {
			return nil, nil, 0, nil, err
		}
		dlgRes = res
		msgs, raw, cursor, sp, found, err := getMessagesFromDialogs(ctx, api, dlgRes, peerSpec, limit, beforeID, cache, userID, bc, sp)
		if found || err != nil {
			return msgs, raw, cursor, sp, err
		}
		if !cached {
			break
		}
	}
	// The fallback decodes senders against the same users and chats.
	users, chats, _ := decodeDialogsResult(dlgRes)

	// Fallback: peer not in dialog list — resolve directly.
	slog.Debug("peer not in dialog list, falling back to direct resolution", "peer_redacted", RedactPeer(peerSpec))
	input, resolveErr := resolve(ctx)
	if resolveErr != nil {
		return nil, nil, 0, nil, fmt.Errorf("peer %q is not in your dialog list and could not be resolved directly; "+
			"call list_dialogs first and pass an id exactly as it appears there (e.g. \"channel:<id>\"): %w", peerSpec, resolveErr)
	}
	if !bc {
		if err := refuseBroadcastPeer(ctx, api, peerSpec, input); err != nil {
			return nil, nil, 0, nil, err
		}
	}
	hist, histErr := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:     input,
		Limit:    limit,
		OffsetID: beforeID,
	})
	if histErr != nil {
		var rpcErr *tgerr.Error
		if errors.As(histErr, &rpcErr) && (rpcErr.Message == "PEER_ID_INVALID" || rpcErr.Message == "CHANNEL_INVALID") {
			if reResolve != nil {
				// Retry once with a fresh resolution. MessagesGetHistory is
				// read-only so the retry is always safe; the fresh peer is
				// checked again, since it may resolve to another type.
				if input2, err2 := reResolve(ctx); err2 == nil {
					if !bc {
						if err := refuseBroadcastPeer(ctx, api, peerSpec, input2); err != nil {
							return nil, nil, 0, nil, err
						}
					}
					if hist2, err3 := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
						Peer:     input2,
						Limit:    limit,
						OffsetID: beforeID,
					}); err3 == nil {
						decoded, raw := decodeMessagesRaw(hist2, &Dialog{ID: peerSpec, Title: peerSpec}, users, chats, limit)
						fetchSponsoredForHistory(ctx, api, input2, hist2, len(decoded), sp)
						return decoded, raw, historyCursor(hist2), sp, nil
					}
				}
			}
			// A bare numeric "user:<id>"/"channel:<id>" carries no access_hash, so
			// Telegram cannot identify the peer. Tell the caller how to recover
			// instead of surfacing a raw RPC error that invites a retry loop.
			return nil, nil, 0, nil, &peerNotAccessibleError{peer: peerSpec, code: rpcErr.Message}
		}
		return nil, nil, 0, nil, fmt.Errorf("MessagesGetHistory (fallback): %w", histErr)
	}
	hint := &Dialog{ID: peerSpec, Title: peerSpec}
	decoded, raw := decodeMessagesRaw(hist, hint, users, chats, limit)
	fetchSponsoredForHistory(ctx, api, input, hist, len(decoded), sp)
	return decoded, raw, historyCursor(hist), sp, nil
}

// fetchSponsoredForHistory is fetchSponsored for a peer that was resolved
// directly rather than found in the dialog list. The channel's type is read
// off the history reply's chats; a channel the reply does not show as a
// megagroup counts as broadcast, so its sponsored messages are asked for
// rather than assumed absent. Nothing is fetched for a page with no posts.
// The trade-off is deliberate: a megagroup missing from the reply's chats
// (rare) gets an ads request too, and if that request fails it is listed in
// sponsored_unavailable. Over-asking for a group is harmless; skipping a
// broadcast channel would show its posts without the ads §3.3 requires.
func fetchSponsoredForHistory(ctx context.Context, api sponsoredFetcher, input tg.InputPeerClass, hist tg.MessagesMessagesClass, shown int, sp *Sponsored) {
	ch, ok := input.(*tg.InputPeerChannel)
	if !ok || shown == 0 {
		return
	}
	_, chats := extractSearchMaps(hist)
	if isBroadcastChannel(&tg.PeerChannel{ChannelID: ch.ChannelID}, chats) {
		fetchSponsored(ctx, api, ch.ChannelID, input, shown, sp)
	}
}

func matchUsername(have, want string) bool {
	have = strings.TrimPrefix(strings.ToLower(have), "@")
	want = strings.TrimPrefix(strings.ToLower(want), "@")
	return have != "" && have == want
}

// getMessagesFromDialogs reads peerSpec's history when the peer is in the
// dialog list dlgRes. found is false, with no error, when it is not; the
// caller then decides between a live re-fetch and direct resolution.
func getMessagesFromDialogs(ctx context.Context, api *tg.Client, dlgRes tg.MessagesDialogsClass, peerSpec string, limit, beforeID int, cache *PeerCache, userID int64, bc BroadcastContent, sp *Sponsored) ([]Message, []*tg.Message, int, *Sponsored, bool, error) {
	users, chats, dialogs := decodeDialogsResult(dlgRes)
	// Seed the shared peer cache so a later get_messages/send_message for any of
	// these peers resolves with a valid access_hash even if it misses the
	// dialog scan below.
	seedPeerCache(cache, userID, users, chats)

	for _, dc := range dialogs {
		d, ok := dc.(*tg.Dialog)
		if !ok {
			continue
		}
		hint := dialogFromPeer(d, users, chats)
		if hint == nil {
			continue
		}
		if hint.ID != peerSpec && !matchUsername(hint.Username, peerSpec) {
			continue
		}
		// Matched by username, so ResolvePeer never sees it: refuse here,
		// before any history, media or sponsored-view RPC (#1152).
		if isHidden(ctx, hint.ID) {
			return nil, nil, 0, nil, true, ErrPeerHidden
		}
		broadcast := isBroadcastChannel(d.Peer, chats)
		if broadcast && !bool(bc) {
			return nil, nil, 0, nil, true, &broadcastContentError{peer: peerSpec}
		}
		input := inputPeerFromPeer(d.Peer, users, chats)
		if input == nil {
			return nil, nil, 0, nil, true, fmt.Errorf("cannot build InputPeer for %q", peerSpec)
		}
		hist, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:     input,
			Limit:    limit,
			OffsetID: beforeID,
		})
		if err != nil {
			return nil, nil, 0, nil, true, fmt.Errorf("MessagesGetHistory: %w", err)
		}
		decoded, raw := decodeMessagesRaw(hist, hint, users, chats, limit)
		if ch, ok := input.(*tg.InputPeerChannel); ok && broadcast && len(decoded) > 0 {
			fetchSponsored(ctx, api, ch.ChannelID, input, len(decoded), sp)
		}
		return decoded, raw, historyCursor(hist), sp, true, nil
	}

	return nil, nil, 0, nil, false, nil
}
