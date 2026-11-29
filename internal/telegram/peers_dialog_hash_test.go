package telegram

import (
	"context"
	"errors"
	"fmt"
	"testing"

	gotdtelegram "github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// zeroHash is the direct resolution of a numeric spec: it makes no Telegram
// call and knows no access_hash.
func zeroHash(spec string) func(context.Context) (tg.InputPeerClass, error) {
	return func(ctx context.Context) (tg.InputPeerClass, error) {
		return ResolvePeer(ctx, new(gotdtelegram.Client), spec)
	}
}

func channelHash(t *testing.T, p tg.InputPeerClass) int64 {
	t.Helper()
	ch, ok := p.(*tg.InputPeerChannel)
	if !ok {
		t.Fatalf("peer = %T, want *tg.InputPeerChannel", p)
	}
	return ch.AccessHash
}

// A channel id from list_dialogs must still resolve once the cache entry is
// gone, which is how list_topics got CHANNEL_INVALID (issue #1536).
func TestResolvePeerCached_ColdCacheTakesTheHashFromDialogs(t *testing.T) {
	f, api := newFake()
	cache := NewPeerCache()
	spec := fmt.Sprintf("channel:%d", bcTeamID)
	for i := 0; i < 2; i++ {
		peer, err := resolvePeerCachedWith(context.Background(), api, zeroHash(spec), spec, cache, snapUserID)
		if err != nil {
			t.Fatal(err)
		}
		if got := channelHash(t, peer); got != bcTeam.AccessHash || got == 0 {
			t.Fatalf("access hash = %d, want %d", got, bcTeam.AccessHash)
		}
	}
	if got := countCalls(f, "getDialogs"); got != 1 {
		t.Fatalf("getDialogs calls = %d, want 1: the second resolve is a cache hit", got)
	}
}

// The Local Bridge daemon resolves with no cache at all.
func TestResolvePeerCached_NilCacheTakesTheHashFromDialogs(t *testing.T) {
	_, api := newFake()
	for _, spec := range []string{fmt.Sprintf("user:%d", bcAliceID), fmt.Sprintf("%d", bcAliceID)} {
		peer, err := resolvePeerCachedWith(context.Background(), api, zeroHash(spec), spec, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		u, ok := peer.(*tg.InputPeerUser)
		if !ok || u.AccessHash == 0 {
			t.Fatalf("%s: peer = %#v, want a user with an access hash", spec, peer)
		}
	}
}

func TestResolvePeerCached_ChannelOpenedAfterTheSnapshot(t *testing.T) {
	f, api := newFake()
	cache := NewPeerCache()
	if _, _, err := cache.recentDialogs(context.Background(), api, snapUserID, false); err != nil {
		t.Fatal(err)
	}
	const newID, newHash = 4602, 11
	f.dialogs.Chats = append(f.dialogs.Chats, &tg.Channel{ID: newID, AccessHash: newHash, Megagroup: true, Title: "Carol's team", Photo: &tg.ChatPhotoEmpty{}})
	spec := fmt.Sprintf("channel:%d", newID)
	peer, err := resolvePeerCachedWith(context.Background(), api, zeroHash(spec), spec, cache, snapUserID)
	if err != nil {
		t.Fatal(err)
	}
	if got := channelHash(t, peer); got != newHash {
		t.Fatalf("access hash = %d, want %d", got, newHash)
	}
}

// A peer outside the list keeps the zero hash (Telegram then refuses it), and
// that answer is not cached: the dialog may appear a moment later.
func TestResolvePeerCached_PeerNotInDialogsIsNotCached(t *testing.T) {
	_, api := newFake()
	cache := NewPeerCache()
	spec := "channel:4699"
	peer, err := resolvePeerCachedWith(context.Background(), api, zeroHash(spec), spec, cache, snapUserID)
	if err != nil {
		t.Fatal(err)
	}
	if got := channelHash(t, peer); got != 0 {
		t.Fatalf("access hash = %d, want 0", got)
	}
	if _, ok := cache.Get(snapUserID, spec); ok {
		t.Fatal("a zero-hash peer was cached")
	}
}

// A dialog list that could not be read is an error, not "not in the list".
func TestResolvePeerCached_FailedDialogReadIsAnError(t *testing.T) {
	g := &gatedDialogs{started: make(chan struct{}, 1), release: make(chan struct{}), err: tgerr.New(500, "INTERNAL")}
	close(g.release)
	spec := fmt.Sprintf("channel:%d", bcTeamID)
	peer, err := resolvePeerCachedWith(context.Background(), tg.NewClient(g), zeroHash(spec), spec, NewPeerCache(), snapUserID)
	var rpc *tgerr.Error
	if peer != nil || !errors.As(err, &rpc) || rpc.Message != "INTERNAL" {
		t.Fatalf("peer = %v, err = %v, want the getDialogs error", peer, err)
	}
}

// Without an API client the caller has already read the list: the zero-hash
// peer comes back as is, and is not cached.
func TestResolvePeerCached_NilAPISkipsTheDialogLookup(t *testing.T) {
	cache := NewPeerCache()
	spec := fmt.Sprintf("channel:%d", bcTeamID)
	peer, err := resolvePeerCachedWith(context.Background(), nil, zeroHash(spec), spec, cache, snapUserID)
	if err != nil {
		t.Fatal(err)
	}
	if got := channelHash(t, peer); got != 0 {
		t.Fatalf("access hash = %d, want 0", got)
	}
	if _, ok := cache.Get(snapUserID, spec); ok {
		t.Fatal("a zero-hash peer was cached")
	}
}

// A hidden chat is refused before any Telegram call, and a basic group needs no
// access hash, so neither reads the dialog list.
func TestResolvePeerCached_NoDialogReadWhenNoneIsNeeded(t *testing.T) {
	f, api := newFake()
	spec := fmt.Sprintf("channel:%d", bcTeamID)
	ctx := WithHiddenPeers(context.Background(), HiddenPeers{spec: true})
	if _, err := resolvePeerCachedWith(ctx, api, zeroHash(spec), spec, NewPeerCache(), snapUserID); !errors.Is(err, ErrPeerHidden) {
		t.Fatalf("err = %v, want ErrPeerHidden", err)
	}
	if _, err := resolvePeerCachedWith(context.Background(), api, zeroHash("chat:5"), "chat:5", NewPeerCache(), snapUserID); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("Telegram calls = %v, want none", f.calls)
	}
}
