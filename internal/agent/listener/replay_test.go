package listener

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gotd/td/tg"

	"github.com/mctlhq/mctl-telegram/internal/db"
)

// fakeHistory answers the chat history read of the age check.
type fakeHistory struct {
	res      tg.MessagesMessagesClass
	err      error
	requests []*tg.MessagesGetHistoryRequest
}

func (f *fakeHistory) MessagesGetHistory(_ context.Context, r *tg.MessagesGetHistoryRequest) (tg.MessagesMessagesClass, error) {
	f.requests = append(f.requests, r)
	return f.res, f.err
}

func countJobs(t *testing.T, store *db.Store) int {
	t.Helper()
	var n int
	if err := store.DB.QueryRowContext(context.Background(), `SELECT count(*) FROM agent_jobs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func listeningProfile(t *testing.T, store *db.Store, userID int64, excludes string, installedAt time.Time) {
	t.Helper()
	ctx := context.Background()
	if err := store.UpsertAgentProfile(ctx, db.AgentProfile{UserID: userID, ListenerEnabled: true, AudienceExcludes: excludes}); err != nil {
		t.Fatal(err)
	}
	if !installedAt.IsZero() {
		if err := store.UpdateAgentProfileFields(ctx, userID, db.AgentProfileUpdate{ResetInstalledAt: &installedAt}); err != nil {
			t.Fatal(err)
		}
	}
}

func inbound(id int, at time.Time) *tg.Message {
	return &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: recruit}, Message: "Are you open to offers?", Date: int(at.Unix())}
}

func stranger() tg.Entities {
	return ents(&tg.User{ID: recruit, FirstName: "Alice", AccessHash: 777})
}

func TestReplay_MessageSentBeforeListeningMakesNoJob(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	listeningProfile(t, store, acct.userID, "", time.Time{})

	if err := l.onMessage(ctx, acct, stranger(), inbound(1, time.Now().Add(-time.Hour)), false); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(t, store); n != 0 {
		t.Fatalf("jobs for a message sent before listening = %d, want 0", n)
	}
	if err := l.onMessage(ctx, acct, stranger(), inbound(2, time.Now().Add(time.Second)), false); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(t, store); n != 1 {
		t.Fatalf("jobs for a current message = %d, want 1", n)
	}
}

// The age limit holds on its own for a profile whose enable time was never
// recorded.
func TestReplay_MessageOlderThanLimitMakesNoJob(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	if err := l.onMessage(ctx, acct, stranger(), inbound(1, time.Now().Add(-maxUpdateAge-time.Minute)), false); err != nil {
		t.Fatal(err)
	}
	undated := inbound(2, time.Now())
	undated.Date = 0
	if err := l.onMessage(ctx, acct, stranger(), undated, false); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(t, store); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
	if err := l.onMessage(ctx, acct, stranger(), inbound(3, time.Now().Add(-time.Hour)), false); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(t, store); n != 1 {
		t.Fatalf("jobs for a message inside the limit = %d, want 1", n)
	}
}

func savedMessage(id int, text string, at time.Time) *tg.Message {
	return &tg.Message{ID: id, PeerID: &tg.PeerUser{UserID: selfTG}, Message: text, Date: int(at.Unix())}
}

func TestReplay_OldSavedCommandsAreNotRun(t *testing.T) {
	ctx := context.Background()
	router := &recordingRouter{}
	l, store, acct := newTestListener(t, router)
	listeningProfile(t, store, acct.userID, "", time.Time{})

	// Sent before listening: neither the push path nor the history poller
	// runs it, and the poller still moves past it.
	old := time.Now().Add(-time.Hour)
	if err := l.onMessage(ctx, acct, ents(), savedMessage(10, "/mctl continue 5", old), false); err != nil {
		t.Fatal(err)
	}
	if err := store.AdvanceSavedCommandCursor(ctx, acct.userID, 10); err != nil {
		t.Fatal(err)
	}
	api := &fakeHistory{res: &tg.MessagesMessages{Messages: []tg.MessageClass{
		savedMessage(11, "/mctl approve ABC123", old),
		savedMessage(12, "/mctl pause", old),
	}}}
	if err := l.pollSavedHistory(ctx, acct, api); err != nil {
		t.Fatal(err)
	}
	if router.calls != 0 {
		t.Fatalf("router calls = %d (%q), want 0", router.calls, router.text)
	}
	if cursor, _, err := store.GetSavedCommandCursor(ctx, acct.userID); err != nil || cursor != 12 {
		t.Fatalf("cursor = %d, %v, want 12", cursor, err)
	}
	if err := l.onMessage(ctx, acct, ents(), savedMessage(13, "/mctl status", time.Now().Add(time.Second)), false); err != nil {
		t.Fatal(err)
	}
	if router.calls != 1 {
		t.Fatalf("current command calls = %d, want 1", router.calls)
	}
}

// Past the age limit, a command that only restricts the agent still runs and
// one that lets it act does not.
func TestReplay_LateRestrictingCommandStillRuns(t *testing.T) {
	ctx := context.Background()
	late := time.Now().Add(-maxUpdateAge - time.Hour)
	for text, want := range map[string]int{
		"/mctl pause": 1, "/mctl takeover 5": 1, "/mctl reject ABC123": 1,
		"/mctl unpause": 0, "/mctl continue 5": 0, "/mctl approve ABC123": 0,
	} {
		router := &recordingRouter{}
		l, _, acct := newTestListener(t, router)
		if err := l.onMessage(ctx, acct, ents(), savedMessage(10, text, late), false); err != nil {
			t.Fatal(err)
		}
		if router.calls != want {
			t.Errorf("%s: router calls = %d, want %d", text, router.calls, want)
		}
	}
}

func TestReplay_LateEditWithdrawsDraftWithoutNewJob(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	sent := time.Now().Add(-time.Hour)
	if err := l.onMessage(ctx, acct, stranger(), inbound(1, sent), false); err != nil {
		t.Fatal(err)
	}
	conv, err := store.GetConversationByPeer(ctx, acct.userID, recruit)
	if err != nil {
		t.Fatal(err)
	}
	var jobID int64
	if err := store.DB.QueryRowContext(ctx, `SELECT id FROM agent_jobs`).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	actionID, err := store.InsertAgentAction(ctx, db.AgentAction{
		JobID: jobID, Attempt: claimAttemptForJob(t, store, acct.userID, jobID),
		ConversationID: conv.ID, UserID: acct.userID, ActionType: db.ActionTypeReply,
		Payload: "Draft", PolicyDecision: db.PolicyRequireApproval,
		Status: db.ActionPendingApproval, ApprovalCode: "LATE01",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Listening is switched on after the message: its edit is a replay.
	listeningProfile(t, store, acct.userID, "", time.Time{})
	edit := inbound(1, sent)
	edit.Message = "changed"
	edit.SetEditDate(int(time.Now().Unix()) + 1)
	if err := l.onMessage(ctx, acct, stranger(), edit, true); err != nil {
		t.Fatal(err)
	}
	if n := countJobs(t, store); n != 1 {
		t.Fatalf("jobs = %d, want only the original", n)
	}
	action, err := store.GetAgentAction(ctx, acct.userID, actionID)
	if err != nil {
		t.Fatal(err)
	}
	if action.Status != db.ActionDenied {
		t.Fatalf("draft status = %q, want denied", action.Status)
	}
}

// A conversation row is only as old as the first message the listener saw.
// Whether the chat is new comes from Telegram's history (#1647).
func TestReplay_ChatAgeComesFromHistory(t *testing.T) {
	ctx := context.Background()
	installed := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	older := &tg.MessagesMessagesSlice{Count: 3, Messages: []tg.MessageClass{
		&tg.Message{ID: 1, PeerID: &tg.PeerUser{UserID: recruit}, Message: "from last year", Date: int(installed.Add(-time.Hour).Unix())},
	}}
	empty := &tg.MessagesMessages{}
	for name, tc := range map[string]struct {
		excludes string
		history  *fakeHistory
		jobs     int
	}{
		"older history, new chats only":      {"existing_chats", &fakeHistory{res: older}, 0},
		"older history, existing chats only": {"new_chats", &fakeHistory{res: older}, 1},
		"no history, new chats only":         {"existing_chats", &fakeHistory{res: empty}, 1},
		"no history, existing chats only":    {"new_chats", &fakeHistory{res: empty}, 0},
		"read failed":                        {"existing_chats", &fakeHistory{err: errors.New("FLOOD_WAIT")}, 0},
		"not modified is not empty":          {"existing_chats", &fakeHistory{res: &tg.MessagesMessagesNotModified{}}, 0},
		"no client":                          {"existing_chats", nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			l, store, acct := newTestListener(t, nil)
			listeningProfile(t, store, acct.userID, tc.excludes, installed)
			if tc.history != nil {
				l.setHistory(acct, tc.history)
			}
			if err := l.onMessage(ctx, acct, stranger(), inbound(50, time.Now().Add(time.Second)), false); err != nil {
				t.Fatal(err)
			}
			if n := countJobs(t, store); n != tc.jobs {
				t.Fatalf("jobs = %d, want %d", n, tc.jobs)
			}
			if tc.history != nil {
				req := tc.history.requests[0]
				peer, ok := req.Peer.(*tg.InputPeerUser)
				if !ok || peer.UserID != recruit || peer.AccessHash != 777 || req.OffsetDate != int(installed.Unix()) || req.Limit != 1 {
					t.Fatalf("history request = %+v", req)
				}
			}
		})
	}
}

// A failed read records nothing, so the next message asks again; an answer
// is recorded and not asked twice.
func TestReplay_HistoryAnswerIsRemembered(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	listeningProfile(t, store, acct.userID, "existing_chats", time.Now().Add(-time.Hour))
	api := &fakeHistory{err: errors.New("timeout")}
	l.setHistory(acct, api)
	deliver := func(id int) {
		t.Helper()
		if err := l.onMessage(ctx, acct, stranger(), inbound(id, time.Now().Add(time.Second)), false); err != nil {
			t.Fatal(err)
		}
	}
	deliver(1)
	api.err, api.res = nil, &tg.MessagesMessages{}
	deliver(2)
	deliver(3)
	if len(api.requests) != 2 || countJobs(t, store) != 2 {
		t.Fatalf("reads = %d, jobs = %d, want 2 and 2", len(api.requests), countJobs(t, store))
	}
}
