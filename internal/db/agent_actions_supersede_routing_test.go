package db

import (
	"context"
	"strings"
	"testing"
)

// A denial the job may redraft away is forwarded only if the job ends with it
// (#1646); a final one is forwarded when recorded.
func TestRedraftableDenialRoutesAtCompletion(t *testing.T) {
	const shape = "shape reason"
	for _, tc := range []struct {
		name            string
		reason          string
		redraft         bool
		atInsert, atEnd int
	}{
		{name: "redrafted and allowed", reason: shape, redraft: true},
		{name: "left denied", reason: shape, atEnd: 1},
		{name: "final denial", reason: "other reason", atInsert: 1, atEnd: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newTurnFixture(t, nil)
			f.s.operatorRouting = true
			f.ingest(t, 555, 10, 5, 0)
			jobs := f.claim(t, 1)
			if len(jobs) != 1 {
				t.Fatalf("claim = %+v", jobs)
			}
			a := AgentAction{
				JobID: jobs[0].ID, Attempt: jobs[0].Attempts, UserID: jobs[0].UserID, ActionType: ActionTypeReply,
				Payload: "draft", PolicyDecision: PolicyDeny, PolicyReasons: tc.reason, Status: ActionDenied,
				SupersedeDeniedReasons: []string{shape},
			}
			denied := func(want int) {
				t.Helper()
				rows, err := f.s.PendingOutbox(ctx, 10)
				if err != nil {
					t.Fatalf("outbox: %v", err)
				}
				n := 0
				for _, r := range rows {
					if strings.Contains(r.Envelope, RoutePolicyDeny) {
						n++
					}
				}
				if n != want {
					t.Fatalf("policy_deny rows = %d, want %d", n, want)
				}
			}
			if _, err := f.s.InsertAgentAction(ctx, a); err != nil {
				t.Fatalf("insert: %v", err)
			}
			denied(tc.atInsert)
			if tc.redraft {
				a.PolicyDecision, a.PolicyReasons, a.Status = PolicyAllow, "", ActionApproved
				if _, err := f.s.InsertAgentAction(ctx, a); err != nil {
					t.Fatalf("redraft: %v", err)
				}
			}
			if err := f.s.CompleteAgentJob(ctx, a.JobID, a.Attempt, JobCompleted, ""); err != nil {
				t.Fatalf("complete: %v", err)
			}
			denied(tc.atEnd)
		})
	}
}
