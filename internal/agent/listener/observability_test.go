package listener

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/gotd/td/tg"

	"github.com/mctlhq/mctl-telegram/internal/db"
)

// captureLogs routes the default slog logger into a buffer at Debug level for
// the duration of a test. The tests below must not run in parallel: the
// default logger is process-wide.
func captureLogs(t *testing.T) *lockedBuffer {
	t.Helper()
	buf := &lockedBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A listener-enabled profile without a usable hosted account used to be
// skipped without a word. It must now be reported once per condition, not on
// every tick, and reported again if the condition comes back after a fix.
func TestReconcile_ReportsEnabledProfileWithoutAccountOnce(t *testing.T) {
	logs := captureLogs(t)
	ctx := context.Background()
	l := New(nil, nil, nil, nil)
	pool := &fakePool{}
	res := &fakeResolver{profiles: []db.AgentProfile{{UserID: 7}}, tgIDs: map[int64]int64{}}

	reconcile(ctx, l, pool, res)
	reconcile(ctx, l, pool, res)
	reconcile(ctx, l, pool, res)
	if got := strings.Count(logs.String(), "has no live listener"); got != 1 {
		t.Fatalf("warn count over three ticks = %d, want 1\n%s", got, logs.String())
	}
	if !strings.Contains(logs.String(), "no active hosted Telegram account") || !strings.Contains(logs.String(), "user_id=7") {
		t.Fatalf("warn lacks reason or user id\n%s", logs.String())
	}

	// The account appears: tracked, and the skip memory is cleared.
	res.tgIDs[7] = 1007
	reconcile(ctx, l, pool, res)
	if !strings.Contains(logs.String(), "agent supervisor: tracking account") {
		t.Fatalf("no tracking line once the account resolves\n%s", logs.String())
	}
	// Tracking is announced once, not on every later tick.
	reconcile(ctx, l, pool, res)
	if got := strings.Count(logs.String(), "agent supervisor: tracking account"); got != 1 {
		t.Fatalf("tracking line count = %d, want 1", got)
	}

	// The account vanishes again: the condition is reported again.
	delete(res.tgIDs, 7)
	reconcile(ctx, l, pool, res)
	if got := strings.Count(logs.String(), "has no live listener"); got != 2 {
		t.Fatalf("warn count after the account vanished = %d, want 2\n%s", got, logs.String())
	}
}

// Every silent exit of onMessage now says why, and none of them carries the
// message text.
func TestOnMessage_SilentExitsExplainThemselves(t *testing.T) {
	ctx := context.Background()
	l, _, acct := newTestListener(t, nil)
	if !l.SetAccountProfile(acct.userID, acct.tgID, "999") {
		t.Fatal("set account profile")
	}
	live, ok := l.get(acct.userID)
	if !ok {
		t.Fatal("listener account missing")
	}
	entities := ents(&tg.User{ID: recruit, Username: "anna_hr", FirstName: "Anna"})

	cases := []struct {
		name string
		msg  *tg.Message
		want string
	}{
		{
			name: "sender outside the allowlist",
			msg:  &tg.Message{Date: recent(), ID: 42, PeerID: &tg.PeerUser{UserID: recruit}, Message: "SECRET-BODY-1"},
			want: "sender not in the allowlist",
		},
		{
			name: "message with neither text nor attachment",
			msg:  &tg.Message{Date: recent(), ID: 43, PeerID: &tg.PeerUser{UserID: recruit}},
			want: "message not agent-relevant",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			if err := l.onMessage(ctx, live, entities, tc.msg, false); err != nil {
				t.Fatalf("onMessage: %v", err)
			}
			out := logs.String()
			if !strings.Contains(out, "agent listener: update received") {
				t.Fatalf("no entry line\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("missing %q\n%s", tc.want, out)
			}
			if strings.Contains(out, "SECRET-BODY") {
				t.Fatalf("log carries the message body\n%s", out)
			}
		})
	}
}

func TestOnMessage_HiddenChatExplainsItself(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	if !l.SetAccountProfile(acct.userID, acct.tgID, "") {
		t.Fatal("set account profile")
	}
	live, _ := l.get(acct.userID)
	if err := store.HideDialog(ctx, acct.userID, fmt.Sprintf("user:%d", recruit), "Alice"); err != nil {
		t.Fatalf("hide dialog: %v", err)
	}
	logs := captureLogs(t)
	msg := &tg.Message{Date: recent(), ID: 44, PeerID: &tg.PeerUser{UserID: recruit}, Message: "SECRET-BODY-2"}
	if err := l.onMessage(ctx, live, ents(&tg.User{ID: recruit, FirstName: "Anna"}), msg, false); err != nil {
		t.Fatalf("onMessage: %v", err)
	}
	out := logs.String()
	if !strings.Contains(out, "chat is hidden on the manage page") {
		t.Fatalf("hidden chat not explained\n%s", out)
	}
	if strings.Contains(out, "SECRET-BODY") {
		t.Fatalf("log carries the message body\n%s", out)
	}
}

// A profile that is switched off while it is in the skipped state must forget
// that state: switched on again, it is a new condition and is reported again.
func TestReconcile_DisabledProfileForgetsItsSkipReason(t *testing.T) {
	logs := captureLogs(t)
	ctx := context.Background()
	l := New(nil, nil, nil, nil)
	pool := &fakePool{}
	res := &fakeResolver{profiles: []db.AgentProfile{{UserID: 7}}, tgIDs: map[int64]int64{}}

	reconcile(ctx, l, pool, res)
	res.profiles = nil
	reconcile(ctx, l, pool, res)
	res.profiles = []db.AgentProfile{{UserID: 7}}
	reconcile(ctx, l, pool, res)
	if got := strings.Count(logs.String(), "has no live listener"); got != 2 {
		t.Fatalf("warn count after off and on = %d, want 2\n%s", got, logs.String())
	}
}

// A message in a conversation the owner took over is ingested, its job is
// marked ignored at once, and the sender gets no answer. That used to leave no
// trace at all; it must now say which conversation and which state.
func TestOnMessage_IngestOutcomeIsLogged(t *testing.T) {
	ctx := context.Background()
	l, store, acct := newTestListener(t, nil)
	if !l.SetAccountProfile(acct.userID, acct.tgID, "") {
		t.Fatal("set account profile")
	}
	live, _ := l.get(acct.userID)
	entities := ents(&tg.User{ID: recruit, Username: "anna_hr", FirstName: "Anna"})
	send := func(id int, text string) string {
		t.Helper()
		logs := captureLogs(t)
		msg := &tg.Message{Date: recent(), ID: id, PeerID: &tg.PeerUser{UserID: recruit}, Message: text}
		if err := l.onMessage(ctx, live, entities, msg, false); err != nil {
			t.Fatalf("onMessage: %v", err)
		}
		return logs.String()
	}

	// Active conversation: queued, and nothing is reported as ignored.
	out := send(50, "SECRET-BODY-3")
	if !strings.Contains(out, "agent listener: job queued") {
		t.Fatalf("queued job not reported\n%s", out)
	}
	if strings.Contains(out, "conversation is not active") {
		t.Fatalf("active conversation reported as inactive\n%s", out)
	}

	// The same message delivered again is a no-op and says so.
	if out := send(50, "SECRET-BODY-3"); !strings.Contains(out, "already ingested") {
		t.Fatalf("redelivery not reported\n%s", out)
	}

	// The owner takes the conversation over: the next message is ignored, and
	// the log names the state.
	conv, err := store.GetConversationByPeer(ctx, acct.userID, recruit)
	if err != nil {
		t.Fatalf("get conversation: %v", err)
	}
	if err := store.SetConversationState(ctx, acct.userID, conv.ID, db.ConversationTakenOver); err != nil {
		t.Fatalf("set state: %v", err)
	}
	out = send(51, "SECRET-BODY-4")
	if !strings.Contains(out, "job ignored, conversation is not active") || !strings.Contains(out, "state=taken_over") {
		t.Fatalf("ignored job not explained\n%s", out)
	}
	if strings.Contains(out, "SECRET-BODY") {
		t.Fatalf("log carries the message body\n%s", out)
	}
	var status string
	if err := store.DB.QueryRowContext(ctx,
		`SELECT status FROM agent_jobs WHERE user_id = $1 ORDER BY id DESC LIMIT 1`, acct.userID,
	).Scan(&status); err != nil {
		t.Fatalf("job status: %v", err)
	}
	if status != db.JobIgnored {
		t.Fatalf("job status = %q, want %q: the log must describe what the store really did", status, db.JobIgnored)
	}
}
