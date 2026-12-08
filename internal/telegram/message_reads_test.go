package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestAggregateReactions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reactions tg.MessageReactions
		available bool
		want      string
	}{
		{name: "omitted", want: `{"reported":false,"counts":[]}`},
		{name: "empty", available: true, want: `{"reported":true,"counts":[]}`},
		{
			name:      "aggregate only",
			available: true,
			reactions: tg.MessageReactions{
				Results:         []tg.ReactionCount{{Reaction: &tg.ReactionPaid{}, Count: 3}},
				RecentReactions: []tg.MessagePeerReaction{{PeerID: &tg.PeerUser{UserID: bcAliceID}}},
			},
			want: `{"reported":true,"counts":[{"kind":"paid","count":3}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := aggregateReactions(tc.reactions, tc.available)
			if err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(result)
			if err != nil || string(payload) != tc.want {
				t.Fatalf("payload = %s, error = %v, want %s", payload, err, tc.want)
			}
		})
	}
	// min omits only the caller's own choice, which is never returned.
	if got, err := aggregateReactions(tg.MessageReactions{Min: true}, true); err != nil || !got.Reported {
		t.Fatalf("min reactions = %+v, %v", got, err)
	}
}

type pinnedInvoker struct {
	fakeMTProto
	search    *tg.MessagesSearchRequest
	page      tg.MessagesMessagesClass
	searchErr error
}

func (f *pinnedInvoker) Invoke(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
	req, ok := input.(*tg.MessagesSearchRequest)
	if !ok {
		return f.fakeMTProto.Invoke(ctx, input, output)
	}
	f.search = req
	if f.searchErr != nil {
		return f.searchErr
	}
	var buf bin.Buffer
	if err := f.page.Encode(&buf); err != nil {
		return err
	}
	return output.Decode(&buf)
}

func TestListPinnedMessages(t *testing.T) {
	ctx := context.Background()
	peer := fmt.Sprintf("channel:%d", bcNewsID)
	input := &tg.InputPeerChannel{ChannelID: bcNewsID, AccessHash: bcNews.AccessHash}
	post := &tg.Message{ID: 1, PeerID: &tg.PeerChannel{ChannelID: bcNewsID}}
	fake := &pinnedInvoker{
		fakeMTProto: fakeMTProto{channels: map[int64]tg.ChatClass{bcNewsID: bcNews}, sponsored: twoAds()},
		page:        &tg.MessagesChannelMessages{Count: 2, Messages: []tg.MessageClass{post}, Chats: []tg.ChatClass{bcNews}},
	}
	api := tg.NewClient(fake)
	if _, _, _, err := listPinnedMessagesWith(ctx, api, peer, input, 1, false); !errors.Is(err, ErrBroadcastContent) || fake.search != nil {
		t.Fatalf("disabled broadcast: search = %v, error = %v", fake.search, err)
	}
	messages, incomplete, sp, err := listPinnedMessagesWith(ctx, api, peer, input, 100, true)
	if err != nil || !incomplete || len(messages) != 1 || len(sp.Messages) == 0 {
		t.Fatalf("partial pinned page: messages = %v, incomplete = %v, sponsored = %v, error = %v", messages, incomplete, sp, err)
	}
	if _, ok := fake.search.Filter.(*tg.InputMessagesFilterPinned); !ok || fake.search.Limit != MaxPinnedMessages {
		t.Fatalf("unexpected search request: %v", fake.search)
	}
	fake.page = &tg.MessagesMessages{}
	messages, incomplete, _, err = listPinnedMessagesWith(ctx, api, peer, input, 1, true)
	if err != nil || incomplete || len(messages) != 0 {
		t.Fatalf("complete empty page: messages = %v, incomplete = %v, error = %v", messages, incomplete, err)
	}
	fake.searchErr = errors.New("Telegram read failed")
	if _, _, _, err := listPinnedMessagesWith(ctx, api, peer, input, 1, true); !errors.Is(err, fake.searchErr) {
		t.Fatalf("failed search: error = %v", err)
	}
}
