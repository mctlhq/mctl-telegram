package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// supersedeCases covers #1646: a job's denied draft gives way to a new one only
// for the listed reasons, and only to the attempt that holds the job.
func supersedeCases(t *testing.T, s *Store) {
	ctx := context.Background()
	const shape, other = "shape reason", "other reason"
	setup := func(t *testing.T, reason string) (AgentAction, int64) {
		t.Helper()
		uid := seedAgentUser(t, s, fmt.Sprintf("supersede-%d", time.Now().UnixNano()))
		seedJob(t, s, uid, fmt.Sprintf("evt:v1:%d:1:%d", uid, time.Now().UnixNano()))
		jobs, err := s.ClaimAgentJobs(ctx, "r", uid, RuntimeOwn, 1)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("claim: jobs=%d err=%v", len(jobs), err)
		}
		a := AgentAction{
			JobID: jobs[0].ID, Attempt: jobs[0].Attempts, UserID: uid, ActionType: ActionTypeReply,
			Payload: "draft", PolicyDecision: PolicyDeny, PolicyReasons: reason, Status: ActionDenied,
		}
		id, err := s.InsertAgentAction(ctx, a)
		if err != nil {
			t.Fatalf("insert denial: %v", err)
		}
		a.PolicyDecision, a.PolicyReasons, a.Status = PolicyAllow, "", ActionApproved
		a.SupersedeDeniedReasons = []string{shape}
		return a, id
	}
	t.Run("listed reason", func(t *testing.T) {
		a, old := setup(t, shape)
		id, err := s.InsertAgentAction(ctx, a)
		if err != nil || id == old {
			t.Fatalf("id=%d old=%d err=%v, want a new action", id, old, err)
		}
		if _, err := s.GetAgentAction(ctx, a.UserID, old); !errors.Is(err, ErrAgentActionNotFound) {
			t.Fatalf("old action: err=%v, want gone", err)
		}
	})
	t.Run("other reason", func(t *testing.T) {
		a, old := setup(t, other)
		if id, err := s.InsertAgentAction(ctx, a); err != nil || id != old {
			t.Fatalf("id=%d err=%v, want the existing %d", id, err, old)
		}
	})
	t.Run("stale attempt", func(t *testing.T) {
		a, old := setup(t, shape)
		a.Attempt++
		if id, err := s.InsertAgentAction(ctx, a); err != nil || id != old {
			t.Fatalf("id=%d err=%v, want the existing %d", id, err, old)
		}
	})
	t.Run("a send was attempted", func(t *testing.T) {
		a, old := setup(t, shape)
		if _, err := s.DB.ExecContext(ctx, `UPDATE agent_actions SET send_attempts = 1 WHERE id = $1`, old); err != nil {
			t.Fatalf("mark attempt: %v", err)
		}
		if id, err := s.InsertAgentAction(ctx, a); err != nil || id != old {
			t.Fatalf("id=%d err=%v, want the existing %d", id, err, old)
		}
	})
}

func TestSupersedeDeniedAction_SQLite(t *testing.T) {
	supersedeCases(t, newTestStoreCrypted(t))
}

func TestSupersedeDeniedAction_Postgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	supersedeCases(t, newPostgresTestStore(t, dsn))
}
