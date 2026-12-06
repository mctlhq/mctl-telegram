package db

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func unansweredFixture(t *testing.T, s *Store, uid int64) *supersessionFixture {
	t.Helper()
	ctx := context.Background()
	if err := s.EnsureAgentProfile(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentAutopilotPaused(ctx, uid, false); err != nil {
		t.Fatal(err)
	}
	return newSupersessionFixture(t, s, uid)
}

func unansweredAlerts(t *testing.T, f *supersessionFixture) []string {
	t.Helper()
	notifs, err := f.s.ListPendingOwnerNotifications(context.Background(), 500)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range notifs {
		if n.UserID == f.uid && n.Kind == NotificationUnanswered {
			out = append(out, n.Body)
		}
	}
	return out
}

func (f *supersessionFixture) deniedAs(t *testing.T, job AgentJob, reason string) {
	t.Helper()
	if _, err := f.s.InsertAgentAction(context.Background(), AgentAction{
		JobID: job.ID, Attempt: job.Attempts, ConversationID: f.convID, UserID: f.uid,
		ActionType: ActionTypeReply, Payload: "Secret draft text", PolicyDecision: PolicyDeny,
		PolicyReasons: reason, Status: ActionDenied,
	}); err != nil {
		t.Fatalf("insert denied action: %v", err)
	}
}

func (f *supersessionFixture) complete(t *testing.T, job AgentJob, status string) {
	t.Helper()
	if err := f.s.CompleteAgentJob(context.Background(), job.ID, job.Attempts, status, "done"); err != nil {
		t.Fatalf("complete: %v", err)
	}
}

// unansweredCases covers #1646: the owner hears which chat got no reply, and
// only then.
func unansweredCases(t *testing.T, setup func(t *testing.T) (*Store, int64)) {
	start := func(t *testing.T) (*supersessionFixture, AgentJob) {
		s, uid := setup(t)
		f := unansweredFixture(t, s, uid)
		f.ingest(t, 20, "")
		return f, f.claim(t)
	}
	for _, status := range []string{JobIgnored, JobCompleted, JobFailed} {
		t.Run("denied draft, "+status, func(t *testing.T) {
			f, job := start(t)
			f.deniedAs(t, job, "reply contains credentials-like content")
			f.complete(t, job, status)
			got := unansweredAlerts(t, f)
			if len(got) != 1 {
				t.Fatalf("alerts = %d, want 1", len(got))
			}
			want := fmt.Sprintf("No reply was sent to Alice (conversation %d): its draft was refused (reply contains credentials-like content).", f.convID)
			if !strings.HasPrefix(got[0], want) || strings.Contains(got[0], "Secret draft") || strings.Contains(got[0], "Hello from") {
				t.Fatalf("alert = %q", got[0])
			}
		})
	}
	t.Run("one alert per chat in the window", func(t *testing.T) {
		f, job := start(t)
		f.complete(t, job, JobFailed)
		f.ingest(t, 21, "")
		f.complete(t, f.claim(t), JobFailed)
		if n := len(unansweredAlerts(t, f)); n != 1 {
			t.Fatalf("alerts = %d, want 1", n)
		}
		if _, err := f.s.DB.Exec(`UPDATE conversations SET unanswered_alert_at = $1 WHERE id = $2`,
			time.Now().UTC().Add(-unansweredAlertWindow-time.Minute), f.convID); err != nil {
			t.Fatal(err)
		}
		f.ingest(t, 22, "")
		f.complete(t, f.claim(t), JobFailed)
		if n := len(unansweredAlerts(t, f)); n != 2 {
			t.Fatalf("alerts after the window = %d, want 2", n)
		}
	})
	t.Run("dead letter from the sweeper", func(t *testing.T) {
		f, job := start(t)
		if _, err := f.s.DB.Exec(`UPDATE agent_jobs SET max_attempts = attempts, claimed_at = $1 WHERE id = $2`,
			time.Now().UTC().Add(-time.Hour), job.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.RequeueStaleAgentJobs(context.Background(), time.Minute); err != nil {
			t.Fatal(err)
		}
		got := unansweredAlerts(t, f)
		if len(got) != 1 || !strings.Contains(got[0], "failed to process") {
			t.Fatalf("alerts = %q", got)
		}
	})
	t.Run("dead letter from a retry", func(t *testing.T) {
		f, job := start(t)
		if _, err := f.s.DB.Exec(`UPDATE agent_jobs SET max_attempts = attempts WHERE id = $1`, job.ID); err != nil {
			t.Fatal(err)
		}
		if status, err := f.s.RetryAgentJob(context.Background(), job.ID, job.Attempts, "boom"); err != nil || status != JobDeadLetter {
			t.Fatalf("retry = %q, %v", status, err)
		}
		if n := len(unansweredAlerts(t, f)); n != 1 {
			t.Fatalf("alerts = %d, want 1", n)
		}
	})
	t.Run("audience class unknown", func(t *testing.T) {
		f, job := start(t)
		f.deniedAs(t, job, AudienceReasonPrefix+"chat history unknown")
		f.complete(t, job, JobIgnored)
		if n := len(unansweredAlerts(t, f)); n != 1 {
			t.Fatalf("alerts = %d, want 1", n)
		}
	})
	t.Run("failed through complete with result", func(t *testing.T) {
		f, job := start(t)
		if err := f.s.CompleteAgentJobWithResult(context.Background(), f.uid, job.ID, job.Attempts, JobFailed, "done", 0, 0); err != nil {
			t.Fatalf("complete: %v", err)
		}
		if n := len(unansweredAlerts(t, f)); n != 1 {
			t.Fatalf("alerts = %d, want 1", n)
		}
	})
	quiet := map[string]func(t *testing.T, f *supersessionFixture, job AgentJob){
		"ignored without a draft": func(t *testing.T, f *supersessionFixture, job AgentJob) {
			f.complete(t, job, JobIgnored)
		},
		"draft waits for the owner": func(t *testing.T, f *supersessionFixture, job AgentJob) {
			f.action(t, job, PolicyRequireApproval, ActionPendingApproval)
			f.complete(t, job, JobFailed)
		},
		"reply approved": func(t *testing.T, f *supersessionFixture, job AgentJob) {
			f.action(t, job, PolicyAllow, ActionApproved)
			f.complete(t, job, JobFailed)
		},
		"owner holds the chat": func(t *testing.T, f *supersessionFixture, job AgentJob) {
			if err := f.s.SetConversationState(context.Background(), f.uid, f.convID, ConversationTakenOver); err != nil {
				t.Fatal(err)
			}
			f.complete(t, job, JobFailed)
		},
		"autopilot paused": func(t *testing.T, f *supersessionFixture, job AgentJob) {
			if err := f.s.SetAgentAutopilotPaused(context.Background(), f.uid, true); err != nil {
				t.Fatal(err)
			}
			f.complete(t, job, JobFailed)
		},
	}
	for _, reason := range []string{ReasonSourceEdited, ReasonSourceDeleted, ReasonSenderBlocked, ReasonGlobalKill,
		ReasonAutopilotPaused, ReasonInstallChanged, AudienceReasonPrefix + "new chats are excluded"} {
		quiet["silent denial "+reason] = func(t *testing.T, f *supersessionFixture, job AgentJob) {
			f.deniedAs(t, job, reason)
			f.complete(t, job, JobIgnored)
		}
	}
	for name, run := range quiet {
		t.Run(name, func(t *testing.T) {
			f, job := start(t)
			run(t, f, job)
			if got := unansweredAlerts(t, f); len(got) != 0 {
				t.Fatalf("alerts = %q, want none", got)
			}
		})
	}
}

func TestUnansweredAlert_SQLite(t *testing.T) {
	unansweredCases(t, func(t *testing.T) (*Store, int64) {
		s := newTestStoreCrypted(t)
		return s, seedAgentUser(t, s, "owner")
	})
}

func TestUnansweredAlert_Postgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s := newPostgresTestStore(t, dsn)
	unansweredCases(t, func(t *testing.T) (*Store, int64) {
		uid := seedAgentUser(t, s, fmt.Sprintf("unanswered_%d", time.Now().UnixNano()))
		t.Cleanup(func() {
			for _, q := range []string{
				`DELETE FROM owner_notifications WHERE user_id = $1`,
				`DELETE FROM agent_actions WHERE user_id = $1`,
				`DELETE FROM agent_job_attempts WHERE job_id IN (SELECT id FROM agent_jobs WHERE user_id = $1)`,
				`DELETE FROM agent_jobs WHERE user_id = $1`,
				`DELETE FROM incoming_events WHERE user_id = $1`,
				`DELETE FROM conversations WHERE user_id = $1`,
				`DELETE FROM agent_profiles WHERE user_id = $1`,
				`DELETE FROM users WHERE id = $1`,
			} {
				if _, err := s.DB.Exec(q, uid); err != nil {
					t.Logf("cleanup: %v", err)
				}
			}
		})
		return s, uid
	})
}

func TestPeerLabel(t *testing.T) {
	for _, tc := range []struct{ display, username, want string }{
		{"Alice\n  Bob", "", "Alice Bob"},
		{"Ali\u202ece\u2066\u200b", "", "Alice"},
		{"\u202e\u200b", "alice", "@alice"},
		{"", "", "a sender"},
		// Zl and Zp survive sanitize.Name and would draw a second line; NEL
		// is a control character and is dropped there.
		{"Eve\u2028Details: /mctl show 999", "", "Eve Details: /mctl show 999"},
		{"Eve\u2029x\u0085y", "", "Eve xy"},
		{"\u2028", "eve\u2028x", "@eve x"},
	} {
		if got := peerLabel(tc.display, tc.username); got != tc.want {
			t.Errorf("peerLabel(%q, %q) = %q, want %q", tc.display, tc.username, got, tc.want)
		}
	}
}
