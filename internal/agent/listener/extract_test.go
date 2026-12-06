package listener

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/mctlhq/mctl-telegram/internal/db"
)

const (
	selfTG   = int64(100)
	ownerUID = int64(7)
	recruit  = int64(555)
)

func ents(users ...*tg.User) tg.Entities {
	m := make(map[int64]*tg.User, len(users))
	for _, u := range users {
		m[u.ID] = u
	}
	return tg.Entities{Users: m}
}

func TestExtractMessage_IncomingPrivate(t *testing.T) {
	msg := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "Здравствуйте"}
	got, ok := ExtractMessage(ownerUID, selfTG, msg, ents(&tg.User{ID: recruit, Username: "anna_hr", FirstName: "Anna"}), false)
	if !ok || got.Event.Kind != db.EventKindPrivateMessage || got.Event.EventID != "evt:v1:100:555:42" {
		t.Fatalf("event = %#v, ok=%v", got.Event, ok)
	}
	username, display := senderIdentityFromMeta(got.Event.Meta)
	if username != "anna_hr" || display != "Anna" {
		t.Fatalf("identity = %q/%q", username, display)
	}
}

func TestExtractMessage_EditGetsDistinctEventID(t *testing.T) {
	base := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "v1", Date: 1000}
	fresh, _ := ExtractMessage(ownerUID, selfTG, base, ents(), false)
	edited := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "v2", Date: 1000}
	edited.SetEditDate(2000)
	got, ok := ExtractMessage(ownerUID, selfTG, edited, ents(), true)
	if !ok || got.Event.Kind != db.EventKindMessageEdit || got.Event.EventID == fresh.Event.EventID {
		t.Fatalf("edit = %#v, ok=%v", got.Event, ok)
	}
	if !strings.HasPrefix(got.Event.EventID, "evt:v1:100:555:42:e2000:") {
		t.Fatalf("edit event id = %q", got.Event.EventID)
	}
}

func TestExtractMessage_TwoEditsInSameSecondStayDistinct(t *testing.T) {
	first := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "first edit", Date: 1000}
	first.SetEditDate(2000)
	second := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "second edit", Date: 1000}
	second.SetEditDate(2000)
	a, _ := ExtractMessage(ownerUID, selfTG, first, ents(), true)
	b, _ := ExtractMessage(ownerUID, selfTG, second, ents(), true)
	if a.Event.EventID == b.Event.EventID {
		t.Fatalf("same-second edits collided: %q", a.Event.EventID)
	}
	redelivery, _ := ExtractMessage(ownerUID, selfTG, first, ents(), true)
	if redelivery.Event.EventID != a.Event.EventID {
		t.Fatalf("same edit redelivery changed id: %q vs %q", redelivery.Event.EventID, a.Event.EventID)
	}
}

func TestExtractMessage_SavedCommandAndOwnerTakeover(t *testing.T) {
	saved := &tg.Message{ID: 9, Out: true, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "/mctl status"}
	got, ok := ExtractMessage(ownerUID, selfTG, saved, ents(), false)
	if !ok || got.Event.Kind != db.EventKindSavedCommand || got.SavedCommandText != saved.Message {
		t.Fatalf("saved = %#v, ok=%v", got, ok)
	}
	upper := &tg.Message{ID: 10, Out: true, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "  /MCTL pause  "}
	if got, ok := ExtractMessage(ownerUID, selfTG, upper, ents(), false); !ok || got.Event.Kind != db.EventKindSavedCommand {
		t.Fatalf("case-insensitive command = %#v, ok=%v", got, ok)
	}
	ordinary := &tg.Message{ID: 11, Out: true, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "passport number and private note"}
	if _, ok := ExtractMessage(ownerUID, selfTG, ordinary, ents(), false); ok {
		t.Fatal("ordinary Saved Messages note must not be retained")
	}
	out := &tg.Message{ID: 12, Out: true, PeerID: &tg.PeerUser{UserID: recruit}, Message: "I'll take it", Date: 1000}
	got, ok = ExtractMessage(ownerUID, selfTG, out, ents(), false)
	if !ok || got.Event.Kind != db.EventKindOwnerOutgoing || got.SavedCommandText != "" {
		t.Fatalf("owner outgoing = %#v, ok=%v", got, ok)
	}
	if !got.SentAt.Equal(time.Unix(1000, 0)) {
		t.Fatalf("owner outgoing SentAt = %v, want the message date", got.SentAt)
	}
	// An edit of that message keeps the original send time (#953): editing
	// an old message is not fresh engagement.
	out.EditDate = 5000
	out.SetFlags()
	if got, ok := ExtractMessage(ownerUID, selfTG, out, ents(), true); !ok || !got.SentAt.Equal(time.Unix(1000, 0)) {
		t.Fatalf("edited owner outgoing SentAt = %v, ok=%v, want the original date", got.SentAt, ok)
	}
}

// TestExtractMessage_SavedCommandIgnoresOutFlag guards against a live
// regression found 2026-08-01 (mctl-telegram#354): the live push
// (UpdateNewMessage) does not reliably set Out=true for a genuine owner
// command in Saved Messages -- two consecutive real /mctl approve sends and
// this account's own SendMessage echo of its own notification all arrived
// with Out=false in the same session. A version of ExtractMessage gated on
// Out for the self-peer case misfiled these as ordinary inbound private
// messages, and the history-poller fallback's event_id-based dedup could
// never recover from that misfiling -- the command was lost permanently.
func TestExtractMessage_SavedCommandIgnoresOutFlag(t *testing.T) {
	command := &tg.Message{ID: 40, Out: false, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "/mctl approve RSVDWQ"}
	got, ok := ExtractMessage(ownerUID, selfTG, command, ents(), false)
	if !ok || got.Event.Kind != db.EventKindSavedCommand || got.SavedCommandText != command.Message {
		t.Fatalf("Out=false saved command = %#v, ok=%v", got, ok)
	}

	note := &tg.Message{ID: 41, Out: false, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "Draft reply awaiting approval..."}
	if _, ok := ExtractMessage(ownerUID, selfTG, note, ents(), false); ok {
		t.Fatal("Out=false non-command Saved Messages text must still not be retained")
	}

	forwarded := &tg.Message{ID: 42, Out: false, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "/mctl approve FORWARDED"}
	forwarded.SetFwdFrom(tg.MessageFwdHeader{Date: 1})
	if _, ok := ExtractMessage(ownerUID, selfTG, forwarded, ents(), false); ok {
		t.Fatal("Out=false forwarded message must still be rejected")
	}
}

func TestExtractMessage_RejectsIndirectSavedCommands(t *testing.T) {
	forwarded := &tg.Message{
		ID: 20, Out: true, PeerID: &tg.PeerUser{UserID: selfTG},
		Message: "/mctl approve FORWARDED",
	}
	forwarded.SetFwdFrom(tg.MessageFwdHeader{Date: 1})

	otherSavedPeer := &tg.Message{
		ID: 21, Out: true, PeerID: &tg.PeerUser{UserID: selfTG},
		Message: "/mctl approve OTHERPEER",
	}
	otherSavedPeer.SetSavedPeerID(&tg.PeerUser{UserID: recruit})

	otherAuthor := &tg.Message{
		ID: 22, Out: true, PeerID: &tg.PeerUser{UserID: selfTG},
		Message: "/mctl approve OTHERAUTHOR",
	}
	otherAuthor.SetFromID(&tg.PeerUser{UserID: recruit})

	for _, msg := range []*tg.Message{forwarded, otherSavedPeer, otherAuthor} {
		if _, ok := ExtractMessage(ownerUID, selfTG, msg, ents(), false); ok {
			t.Fatalf("indirect Saved Messages command accepted: id=%d", msg.ID)
		}
	}

	directWithSavedPeer := &tg.Message{
		ID: 23, Out: true, PeerID: &tg.PeerUser{UserID: selfTG},
		Message: "/mctl status",
	}
	directWithSavedPeer.SetSavedPeerID(&tg.PeerUser{UserID: selfTG})
	directWithSavedPeer.SetFromID(&tg.PeerUser{UserID: selfTG})
	if _, ok := ExtractMessage(ownerUID, selfTG, directWithSavedPeer, ents(), false); !ok {
		t.Fatal("direct owner-authored command with self saved_peer_id was rejected")
	}
}

// An edited Saved Messages message is never a command, on either path: the
// text under an already-seen message id is not what the owner sent.
func TestSavedCommand_EditedMessageIsNeverACommand(t *testing.T) {
	saved := func(text string) *tg.Message {
		return &tg.Message{ID: 7, PeerID: &tg.PeerUser{UserID: selfTG}, Message: text, Date: 1000}
	}
	// The control: the same text, as sent, is a command on both paths.
	if got, ok := ExtractMessage(ownerUID, selfTG, saved("/mctl approve 5"), ents(), false); !ok || got.Event.Kind != db.EventKindSavedCommand {
		t.Fatalf("sent command, live: %#v ok=%v", got.Event, ok)
	}
	if got, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, saved("/mctl approve 5")); !ok || got.Event.Kind != db.EventKindSavedCommand {
		t.Fatalf("sent command, history: %#v ok=%v", got.Event, ok)
	}

	edited := saved("/mctl approve 5")
	edited.SetEditDate(2000)
	if got, ok := ExtractMessage(ownerUID, selfTG, edited, ents(), true); ok {
		t.Fatalf("live edit became %q", got.Event.Kind)
	}
	// An edit update that carries no edit date is still an edit.
	if got, ok := ExtractMessage(ownerUID, selfTG, saved("/mctl approve 5"), ents(), true); ok {
		t.Fatalf("live edit without an edit date became %q", got.Event.Kind)
	}
	// The poller reads the message after its text was edited.
	if got, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, edited); ok {
		t.Fatalf("edited message in history became %q", got.Event.Kind)
	}
	// The same message arriving as new (a redelivery) is edited all the same.
	if got, ok := ExtractMessage(ownerUID, selfTG, edited, ents(), false); ok {
		t.Fatalf("edited message delivered as new became %q", got.Event.Kind)
	}

	// Telegram's own edit (edit_hide) leaves the sent text: history still
	// reads it as the command it was sent as, a live edit update does not
	// run it a second time.
	hidden := saved("/mctl approve 5")
	hidden.SetEditDate(2000)
	hidden.EditHide = true
	if got, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, hidden); !ok || got.Event.Kind != db.EventKindSavedCommand {
		t.Fatalf("edit_hide message in history: %#v ok=%v", got.Event, ok)
	}
	if got, ok := ExtractMessage(ownerUID, selfTG, hidden, ents(), true); ok {
		t.Fatalf("edit_hide live update became %q", got.Event.Kind)
	}
}

func TestExtractSavedHistoryMessage_IgnoresOutAppliesSameRules(t *testing.T) {
	// Out: false on purpose -- messages.getHistory against Peer: InputPeerSelf
	// does not reliably set it the way live push does (see
	// classifySavedCommand's doc comment). This function must classify a
	// genuine command regardless.
	direct := &tg.Message{ID: 30, Out: false, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "/mctl approve X1"}
	got, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, direct)
	if !ok || got.Event.Kind != db.EventKindSavedCommand {
		t.Fatalf("event = %#v, ok=%v", got.Event, ok)
	}

	wrongPeer := &tg.Message{ID: 31, PeerID: &tg.PeerUser{UserID: recruit}, Message: "/mctl approve X2"}
	if _, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, wrongPeer); ok {
		t.Fatal("message from a non-self peer was accepted")
	}

	forwarded := &tg.Message{ID: 32, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "/mctl approve X3"}
	forwarded.SetFwdFrom(tg.MessageFwdHeader{Date: 1})
	if _, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, forwarded); ok {
		t.Fatal("forwarded message was accepted")
	}

	note := &tg.Message{ID: 33, PeerID: &tg.PeerUser{UserID: selfTG}, Message: "ordinary private note"}
	if _, ok := ExtractSavedHistoryMessage(ownerUID, selfTG, note); ok {
		t.Fatal("non-command note was accepted")
	}
}

func TestExtractMessage_MediaOnlyOwnerMessageIsTakeover(t *testing.T) {
	out := &tg.Message{ID: 13, Out: true, PeerID: &tg.PeerUser{UserID: recruit}, Message: ""}
	got, ok := ExtractMessage(ownerUID, selfTG, out, ents(), false)
	if !ok || got.Event.Kind != db.EventKindOwnerOutgoing || got.Event.Body != "" {
		t.Fatalf("media-only takeover = %#v, ok=%v", got, ok)
	}
	self := &tg.Message{ID: 14, Out: true, PeerID: &tg.PeerUser{UserID: selfTG}, Message: ""}
	if _, ok := ExtractMessage(ownerUID, selfTG, self, ents(), false); ok {
		t.Fatal("blank Saved Messages item should not become a command")
	}
}

func TestExtractMessage_SkipsUnsupportedMessages(t *testing.T) {
	cases := []*tg.Message{
		{ID: 1, PeerID: &tg.PeerUser{UserID: recruit}},
		{ID: 1, PeerID: &tg.PeerUser{UserID: recruit}, Message: "   "},
		{ID: 1, PeerID: &tg.PeerChat{ChatID: 9}, Message: "hi"},
		{ID: 1, PeerID: &tg.PeerChannel{ChannelID: 9}, Message: "hi"},
		{ID: 1, Out: true, PeerID: &tg.PeerChat{ChatID: 9}, Message: "hi"},
	}
	for _, msg := range cases {
		if _, ok := ExtractMessage(ownerUID, selfTG, msg, ents(), false); ok {
			t.Fatalf("message should be skipped: %#v", msg)
		}
	}
	bot := &tg.Message{ID: 1, PeerID: &tg.PeerUser{UserID: recruit}, Message: "hi"}
	if _, ok := ExtractMessage(ownerUID, selfTG, bot, ents(&tg.User{ID: recruit, Bot: true}), false); ok {
		t.Fatal("bot message should be skipped")
	}
}

// TestExtractMessage_CapturesSenderAccessHash guards against the P1 found
// in round-4 review: the executor's send path needs a real access_hash to
// build a working InputPeerUser, and the only place that hash is ever
// available is the entity data on the peer's own incoming messages.
func TestExtractMessage_CapturesSenderAccessHash(t *testing.T) {
	msg := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "hi"}
	got, ok := ExtractMessage(ownerUID, selfTG, msg, ents(&tg.User{ID: recruit, AccessHash: 123456789}), false)
	if !ok {
		t.Fatal("expected ok")
	}
	if got.SenderAccessHash != 123456789 {
		t.Fatalf("SenderAccessHash = %d, want 123456789", got.SenderAccessHash)
	}
}

// TestExtractMessage_MinUserAccessHashIsIgnored guards against trusting a
// Telegram "min" user's access_hash — valid only for limited contexts (e.g.
// profile photos), not for messages.* RPCs, which would still return
// PEER_ID_INVALID for one. Persisting it would look like a fix while
// silently reintroducing the same failure.
func TestExtractMessage_MinUserAccessHashIsIgnored(t *testing.T) {
	u := &tg.User{ID: recruit, AccessHash: 123456789}
	u.SetMin(true)
	msg := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "hi"}
	got, ok := ExtractMessage(ownerUID, selfTG, msg, ents(u), false)
	if !ok {
		t.Fatal("expected ok")
	}
	if got.SenderAccessHash != 0 {
		t.Fatalf("SenderAccessHash = %d, want 0 (min user hash must be ignored)", got.SenderAccessHash)
	}
}

func TestExtractMessage_SenderFromFromID(t *testing.T) {
	msg := &tg.Message{ID: 5, PeerID: &tg.PeerUser{UserID: recruit}, FromID: &tg.PeerUser{UserID: 999}, Message: "hi"}
	got, ok := ExtractMessage(ownerUID, selfTG, msg, ents(), false)
	if !ok || got.Event.SenderTGID != 999 || got.Event.ChatTGID != recruit {
		t.Fatalf("sender/chat = %d/%d, ok=%v", got.Event.SenderTGID, got.Event.ChatTGID, ok)
	}
}

func TestSenderMeta_IsStrictJSON(t *testing.T) {
	meta := senderMeta(&tg.User{ID: 1, Username: "ann\a", FirstName: "A\v", LastName: "B", Contact: true})
	var decoded senderMetadata
	if err := json.Unmarshal([]byte(meta), &decoded); err != nil {
		t.Fatalf("invalid JSON %q: %v", meta, err)
	}
	if decoded.Username != "ann\a" || decoded.DisplayName != "A\v B" || !decoded.IsContact {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func TestSenderIdentityFromMeta_MalformedIsSafe(t *testing.T) {
	username, display := senderIdentityFromMeta(`{"username":`)
	if username != "" || display != "" {
		t.Fatalf("malformed meta returned %q/%q", username, display)
	}
}

// The contact flag is read only from a full user entity: a min entity, or
// none, leaves it unknown rather than reporting a non-contact.
func TestExtractMessage_SenderContact(t *testing.T) {
	msg := &tg.Message{ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "Hello"}
	cases := []struct {
		name string
		e    tg.Entities
		want string
	}{
		{"contact", ents(&tg.User{ID: recruit, FirstName: "Alice", Contact: true}), db.PeerContactYes},
		{"non-contact", ents(&tg.User{ID: recruit, FirstName: "Alice"}), db.PeerContactNo},
		{"min entity", ents(&tg.User{ID: recruit, FirstName: "Alice", Min: true}), ""},
		{"no entity", ents(), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ExtractMessage(ownerUID, selfTG, msg, tc.e, false)
			if !ok {
				t.Fatal("not extracted")
			}
			if got.SenderContact != tc.want {
				t.Fatalf("SenderContact = %q, want %q", got.SenderContact, tc.want)
			}
		})
	}
}
