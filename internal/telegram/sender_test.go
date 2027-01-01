package telegram

import (
	"testing"

	"github.com/gotd/td/tg"
)

// A sender that is in no dialog is named from the history reply itself.
func TestDecodeMessages_SenderFromReply(t *testing.T) {
	reply := &tg.MessagesChannelMessages{
		Messages: []tg.MessageClass{
			&tg.Message{ID: 2, FromID: &tg.PeerUser{UserID: 42}},
			&tg.Message{ID: 1, FromID: &tg.PeerUser{UserID: 43}},
		},
		Users: []tg.UserClass{&tg.User{ID: 42, FirstName: "Alice", Min: true}},
	}
	got := decodeMessages(reply, &Dialog{ID: "channel:1"}, map[int64]*tg.User{}, map[int64]tg.ChatClass{}, 10)
	if len(got) != 2 {
		t.Fatalf("got %d messages, want 2", len(got))
	}
	if got[0].From != "Alice" || got[0].FromID != "user:42" {
		t.Errorf("from = %q, from_id = %q, want Alice and user:42", got[0].From, got[0].FromID)
	}
	// Telegram sent no entity: the id is still there.
	if got[1].From != "" || got[1].FromID != "user:43" {
		t.Errorf("from = %q, from_id = %q, want only user:43", got[1].From, got[1].FromID)
	}
}

// A min entity of the reply must not replace the full one the caller holds.
func TestWithReplyEntities_MinDoesNotReplaceFull(t *testing.T) {
	held := map[int64]*tg.User{42: {ID: 42, Username: "alice_tg"}}
	reply := &tg.MessagesMessages{Users: []tg.UserClass{&tg.User{ID: 42, Min: true}}}
	users, _ := withReplyEntities(reply, held, nil)
	if users[42].Username != "alice_tg" {
		t.Errorf("username = %q, want the full entity kept", users[42].Username)
	}
}
