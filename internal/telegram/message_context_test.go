package telegram

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

type messageContextRPC struct {
	fakeMTProto
	target  tg.MessagesMessagesClass
	history func(*tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error)
}

func (f *messageContextRPC) Invoke(ctx context.Context, in bin.Encoder, out bin.Decoder) error {
	result := f.target
	switch r := in.(type) {
	case *tg.MessagesGetMessagesRequest, *tg.ChannelsGetMessagesRequest:
		f.calls = append(f.calls, "target")
	case *tg.MessagesGetHistoryRequest:
		f.calls = append(f.calls, "history")
		var err error
		result, err = f.history(r)
		if err != nil {
			return err
		}
	default:
		return f.fakeMTProto.Invoke(ctx, in, out)
	}
	var buf bin.Buffer
	if err := result.Encode(&buf); err != nil {
		return err
	}
	return out.Decode(&buf)
}

func TestGetMessageContextReadsExactTargetAndNeighbours(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: bcAliceID, AccessHash: 1}
	message := func(id int) *tg.Message { return &tg.Message{ID: id, PeerID: peerOf(peer), Message: "Hello"} }
	target := message(3)
	reply := &tg.MessageReplyHeader{}
	reply.SetReplyToMsgID(2)
	target.SetReplyTo(reply)
	fake := &messageContextRPC{target: &tg.MessagesMessages{Messages: []tg.MessageClass{target}}}
	fake.history = func(r *tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error) {
		switch {
		case r.OffsetID == 3 && r.AddOffset == 0 && r.Limit == 2:
			return &tg.MessagesMessages{Messages: []tg.MessageClass{message(2), message(1)}}, nil
		case r.OffsetID == 3 && r.AddOffset == -3 && r.Limit == 3:
			return &tg.MessagesMessages{Messages: []tg.MessageClass{message(6), message(4), target}}, nil
		default:
			t.Fatalf("unexpected history request %+v", r)
			return nil, nil
		}
	}
	got, err := getMessageContext(t.Context(), tg.NewClient(fake), "user:8511", peer, 3, 2, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Message.ID != 3 || got.Message.ReplyToMessageID != 2 || got.Incomplete ||
		len(got.Before) != 2 || got.Before[0].ID != 1 || got.Before[1].ID != 2 ||
		len(got.After) != 2 || got.After[0].ID != 4 || got.After[1].ID != 6 {
		t.Fatalf("unexpected context %+v", got)
	}
}

func TestGetMessageContextHandlesReadFailures(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: bcAliceID, AccessHash: 1}
	target := &tg.Message{ID: 3, PeerID: peerOf(peer)}
	rpcErr := errors.New("history read failed")
	for _, tt := range []struct {
		name       string
		msg        tg.MessageClass
		history    tg.MessagesMessagesClass
		historyErr error
		wantErr    error
	}{
		{name: "missing target", msg: &tg.MessageEmpty{ID: 3}, wantErr: ErrMessageNotFound},
		{name: "wrong chat", msg: &tg.Message{ID: 3, PeerID: &tg.PeerChannel{ChannelID: bcNewsID}}, wantErr: ErrMessageNotInPeer},
		{name: "history failed", msg: target, historyErr: rpcErr, wantErr: rpcErr},
		{name: "partial history", msg: target, history: &tg.MessagesMessagesSlice{Count: 2, Inexact: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &messageContextRPC{
				target: &tg.MessagesMessages{Messages: []tg.MessageClass{tt.msg}},
				history: func(*tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error) {
					if tt.history == nil && tt.historyErr == nil {
						t.Fatal("history read after target lookup failed")
					}
					return tt.history, tt.historyErr
				},
			}
			got, err := getMessageContext(t.Context(), tg.NewClient(fake), "user:8511", peer, 3, 2, 0, false)
			if !errors.Is(err, tt.wantErr) || (err == nil && (!got.Incomplete || got.Message.ID != 3)) {
				t.Fatalf("got %+v, %v, want error %v or explicit incomplete result", got, err, tt.wantErr)
			}
		})
	}
}

func TestGetMessageContextGuardsBroadcastAndHiddenChats(t *testing.T) {
	peer := &tg.InputPeerChannel{ChannelID: bcNewsID, AccessHash: 2}
	target := &tg.Message{ID: 3, PeerID: peerOf(peer)}
	fake := &messageContextRPC{
		fakeMTProto: fakeMTProto{channels: map[int64]tg.ChatClass{bcNewsID: bcNews}},
		target:      &tg.MessagesMessages{Chats: []tg.ChatClass{bcNews}, Messages: []tg.MessageClass{target}},
	}
	api := tg.NewClient(fake)
	hidden := WithHiddenPeers(t.Context(), HiddenPeers{"channel:8521": true})
	if _, err := getMessageContext(hidden, api, "channel:8521", peer, 3, 0, 0, true); !errors.Is(err, ErrPeerHidden) || len(fake.calls) != 0 {
		t.Fatalf("hidden chat made calls %v or returned wrong error %v", fake.calls, err)
	}
	if _, err := getMessageContext(t.Context(), api, "channel:8521", peer, 3, 0, 0, false); !errors.Is(err, ErrBroadcastContent) || !slices.Equal(fake.calls, []string{"getChannels"}) {
		t.Fatalf("broadcast refusal made calls %v or returned wrong error %v", fake.calls, err)
	}
	fake.calls = nil
	fake.sponsoredErr = errors.New("sponsored read failed")
	got, err := getMessageContext(t.Context(), api, "channel:8521", peer, 3, 0, 0, true)
	if err != nil || !slices.Equal(fake.calls, []string{"target", "getSponsored"}) ||
		got.Sponsored == nil || !slices.Equal(got.Sponsored.Unavailable, []string{"channel:8521"}) {
		t.Fatalf("broadcast got %+v, %v, with calls %v", got, err, fake.calls)
	}
}

func TestReplyToMessageID_OnlyThisChat(t *testing.T) {
	header := func(set func(*tg.MessageReplyHeader)) *tg.Message {
		h := &tg.MessageReplyHeader{}
		h.SetReplyToMsgID(7)
		if set != nil {
			set(h)
		}
		return &tg.Message{ReplyTo: h}
	}
	for name, c := range map[string]struct {
		msg  *tg.Message
		want int
	}{
		"plain reply":      {header(nil), 7},
		"no reply":         {&tg.Message{}, 0},
		"another chat":     {header(func(h *tg.MessageReplyHeader) { h.SetReplyToPeerID(&tg.PeerChannel{ChannelID: 5}) }), 0},
		"topic membership": {header(func(h *tg.MessageReplyHeader) { h.ForumTopic = true }), 0},
		"reply in a topic": {header(func(h *tg.MessageReplyHeader) { h.ForumTopic = true; h.SetReplyToTopID(3) }), 7},
	} {
		if got := replyToMessageID(c.msg); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// Count is the whole history: nothing older than the first message is not a
// partial read.
func TestGetMessageContextAtTheEdgeOfHistoryIsComplete(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: bcAliceID, AccessHash: 1}
	fake := &messageContextRPC{
		target: &tg.MessagesMessages{Messages: []tg.MessageClass{&tg.Message{ID: 3, PeerID: peerOf(peer)}}},
		history: func(*tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error) {
			return &tg.MessagesMessagesSlice{Count: 40}, nil
		},
	}
	got, err := getMessageContext(t.Context(), tg.NewClient(fake), "user:8511", peer, 3, 2, 0, false)
	if err != nil || got.Incomplete || len(got.Before) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// A peer without an access_hash is tried rather than refused up front, and a
// refusal from Telegram comes back as "peer not accessible".
func TestGetMessageContextTriesPeerWithoutAccessHash(t *testing.T) {
	peer := &tg.InputPeerUser{UserID: bcAliceID}
	target := &tg.Message{ID: 3, PeerID: peerOf(peer), Message: "Hello"}
	var historyErr error
	fake := &messageContextRPC{target: &tg.MessagesMessages{Messages: []tg.MessageClass{target}}}
	fake.history = func(*tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error) {
		return &tg.MessagesMessages{}, historyErr
	}
	got, err := getMessageContext(t.Context(), tg.NewClient(fake), "user:8511", peer, 3, 1, 1, false)
	if err != nil || got.Message.ID != 3 {
		t.Fatalf("got %+v, %v, want message 3", got, err)
	}
	historyErr = tgerr.New(400, "PEER_ID_INVALID")
	if _, err := getMessageContext(t.Context(), tg.NewClient(fake), "user:8511", peer, 3, 1, 1, false); !errors.Is(err, ErrPeerNotAccessible) {
		t.Fatalf("err = %v, want ErrPeerNotAccessible", err)
	}
}
