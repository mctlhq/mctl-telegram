package telegram

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// ResolvePeer accepts:
//   - "@username" or "username"        — resolved via contacts.ResolveUsername
//   - "user:<id>", "chat:<id>", "channel:<id>"
//   - "<id>" (positive id heuristic — user; negative/large — channel)
//
// Returns an InputPeerClass usable by messages.* requests. A peer that
// resolves to a dialog hidden in ctx (WithHiddenPeers) is refused with
// ErrPeerHidden, whichever spelling named it.
func ResolvePeer(ctx context.Context, c *telegram.Client, raw string) (tg.InputPeerClass, error) {
	peer, err := resolvePeerSpec(ctx, c, raw)
	if err != nil {
		return nil, err
	}
	if err := refuseHidden(ctx, peer); err != nil {
		return nil, err
	}
	return peer, nil
}

func resolvePeerSpec(ctx context.Context, c *telegram.Client, raw string) (tg.InputPeerClass, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("empty peer")
	}
	api := c.API()

	if strings.HasPrefix(raw, "@") || (!strings.Contains(raw, ":") && !isNumeric(raw)) {
		uname := strings.TrimPrefix(raw, "@")
		res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: uname})
		if err != nil {
			return nil, fmt.Errorf("resolve %q: %w", uname, err)
		}
		switch p := res.Peer.(type) {
		case *tg.PeerUser:
			for _, u := range res.Users {
				if user, ok := u.(*tg.User); ok && user.ID == p.UserID {
					return &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}, nil
				}
			}
		case *tg.PeerChannel:
			for _, ch := range res.Chats {
				if channel, ok := ch.(*tg.Channel); ok && channel.ID == p.ChannelID {
					return &tg.InputPeerChannel{ChannelID: channel.ID, AccessHash: channel.AccessHash}, nil
				}
			}
		case *tg.PeerChat:
			return &tg.InputPeerChat{ChatID: p.ChatID}, nil
		}
		return nil, fmt.Errorf("could not resolve %q", uname)
	}

	switch {
	case strings.HasPrefix(raw, "user:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(raw, "user:"), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("user id parse: %w", err)
		}
		return &tg.InputPeerUser{UserID: id}, nil
	case strings.HasPrefix(raw, "chat:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(raw, "chat:"), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("chat id parse: %w", err)
		}
		return &tg.InputPeerChat{ChatID: id}, nil
	case strings.HasPrefix(raw, "channel:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(raw, "channel:"), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("channel id parse: %w", err)
		}
		return &tg.InputPeerChannel{ChannelID: id}, nil
	}

	if isNumeric(raw) {
		id, _ := strconv.ParseInt(raw, 10, 64)
		return &tg.InputPeerUser{UserID: id}, nil
	}
	return nil, fmt.Errorf("unrecognized peer format: %q", raw)
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '-' {
		s = s[1:]
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ResolvePeerCached resolves a peer using the provided PeerCache to avoid
// repeated ContactsResolveUsername calls for the same (userID, peerSpec) pair.
// When cache is nil or userID is 0 nothing is cached.
// The resolved InputPeerClass is stored in the cache on success.
//
// A numeric user or channel spec carries no access_hash, so on a cache miss it
// is looked up in the account's recent dialog list (issue #1536). A peer that
// is not in that list is returned with a zero hash, which Telegram refuses; a
// list that could not be read is an error, never "not in the list".
func ResolvePeerCached(ctx context.Context, c *telegram.Client, peerSpec string, cache *PeerCache, userID int64) (tg.InputPeerClass, error) {
	resolve := func(ctx context.Context) (tg.InputPeerClass, error) {
		return ResolvePeer(ctx, c, peerSpec)
	}
	var api *tg.Client
	if c != nil {
		api = c.API()
	}
	return resolvePeerCachedWith(ctx, api, resolve, peerSpec, cache, userID)
}

// resolvePeerCachedWith is ResolvePeerCached over an explicit API client and
// direct resolver, so tests can run it without a live MTProto client. A nil
// api means no dialog lookup: get_messages passes it, having just scanned the
// list itself, so an unknown id does not cost another getDialogs (issue #995).
func resolvePeerCachedWith(ctx context.Context, api *tg.Client, resolve func(context.Context) (tg.InputPeerClass, error), peerSpec string, cache *PeerCache, userID int64) (tg.InputPeerClass, error) {
	if cache != nil && userID != 0 {
		if peer, ok := cache.Get(userID, peerSpec); ok {
			// A cached resolution is checked like a fresh one: the dialog
			// may have been hidden after it was cached.
			if err := refuseHidden(ctx, peer); err != nil {
				return nil, err
			}
			return peer, nil
		}
	}
	peer, err := resolve(ctx)
	if err != nil {
		return nil, err
	}
	// resolve has already refused a hidden peer, so no dialog list is read
	// for one.
	if lacksAccessHash(peer) {
		if api == nil {
			return peer, nil
		}
		found, err := peerFromDialogs(ctx, api, peer, cache, userID)
		if err != nil {
			return nil, fmt.Errorf("look up access hash: %w", err)
		}
		if found == nil {
			// Not cached: the dialog may appear before the entry expires.
			return peer, nil
		}
		peer = found
	}
	if cache != nil && userID != 0 {
		cache.Set(userID, peerSpec, peer)
	}
	return peer, nil
}

// lacksAccessHash reports whether peer is a user or channel that Telegram
// would refuse for want of an access_hash. Basic groups need none.
func lacksAccessHash(peer tg.InputPeerClass) bool {
	switch p := peer.(type) {
	case *tg.InputPeerUser:
		return p.AccessHash == 0
	case *tg.InputPeerChannel:
		return p.AccessHash == 0
	}
	return false
}

// peerFromDialogs returns the hash-bearing form of peer from the account's
// recent dialog list, or nil when the list does not hold one. A miss in a
// cached snapshot gets one live re-fetch, so a dialog opened since the
// snapshot is still found. Min entities are skipped: their hash does not work
// for messages.* requests (see seedPeerCache).
func peerFromDialogs(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, cache *PeerCache, userID int64) (tg.InputPeerClass, error) {
	for fresh := false; ; fresh = true {
		res, cached, err := cache.recentDialogs(ctx, api, userID, fresh)
		if err != nil {
			return nil, err
		}
		users, chats, _ := decodeDialogsResult(res)
		seedPeerCache(cache, userID, users, chats)
		switch p := peer.(type) {
		case *tg.InputPeerUser:
			if u := users[p.UserID]; u != nil && !u.Min && u.AccessHash != 0 {
				return &tg.InputPeerUser{UserID: u.ID, AccessHash: u.AccessHash}, nil
			}
		case *tg.InputPeerChannel:
			if ch, ok := chats[p.ChannelID].(*tg.Channel); ok && !ch.Min && ch.AccessHash != 0 {
				return &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash}, nil
			}
		}
		if !cached {
			return nil, nil
		}
	}
}

// PeerLimitKey returns a canonical key for the recipient a peer spec names,
// for per-peer rate limiting. It folds the spellings ResolvePeer treats as
// the same target: "@Alice" and "alice" (usernames are case-insensitive),
// "user:42" and "42". It does not resolve anything, so a username and the
// numeric id of the same account stay two keys: the limiter runs before
// any Telegram call, and for Local Bridge accounts resolution happens on
// the daemon. The key carries the raw identifier, so it must never be
// logged; the limiter keeps only an HMAC of it.
func PeerLimitKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "@") || (!strings.Contains(raw, ":") && !isNumeric(raw)) {
		return "h:" + strings.ToLower(strings.TrimPrefix(raw, "@"))
	}
	for _, p := range []struct{ prefix, tag string }{{"user:", "u:"}, {"chat:", "c:"}, {"channel:", "ch:"}} {
		if strings.HasPrefix(raw, p.prefix) {
			if id, err := strconv.ParseInt(strings.TrimPrefix(raw, p.prefix), 10, 64); err == nil {
				return p.tag + strconv.FormatInt(id, 10)
			}
			return "x:" + raw
		}
	}
	if isNumeric(raw) {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return "u:" + strconv.FormatInt(id, 10)
		}
	}
	return "x:" + raw
}

// RedactPeer turns a peer string into a stable tag suitable for audit logs.
// We never log usernames or numeric ids verbatim — emit type + length only.
func RedactPeer(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return ""
	case strings.HasPrefix(raw, "@"):
		return fmt.Sprintf("username:len=%d", len(raw)-1)
	case strings.HasPrefix(raw, "user:"):
		return "user:<id>"
	case strings.HasPrefix(raw, "chat:"):
		return "chat:<id>"
	case strings.HasPrefix(raw, "channel:"):
		return "channel:<id>"
	}
	if isNumeric(raw) {
		return "numeric:<id>"
	}
	return "username:len=" + strconv.Itoa(len(raw))
}
