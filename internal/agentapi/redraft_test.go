package agentapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/db"
)

func proposeInJob(t *testing.T, h *testHarness, req proposeReplyRequest) actionResponse {
	t.Helper()
	w := h.do("POST", "/actions/propose_reply", req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var out actionResponse
	decodeBody(t, w, &out)
	return out
}

func claimedProposal(t *testing.T, h *testHarness, event string) proposeReplyRequest {
	t.Helper()
	conv := h.seedConversation(555)
	jobID := h.seedJob(event, conv.ID)
	claimed, err := h.store.ClaimAgentJobs(context.Background(), "test-replica", h.userID, db.RuntimeOwn, 1)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim: jobs=%+v err=%v", claimed, err)
	}
	return proposeReplyRequest{ConversationID: conv.ID, JobID: jobID, Attempt: claimed[0].Attempts, Intent: "discovery"}
}

func jobActions(t *testing.T, h *testHarness, jobID int64) int {
	t.Helper()
	var n int
	if err := h.store.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM agent_actions WHERE job_id = $1`, jobID).Scan(&n); err != nil {
		t.Fatalf("count actions: %v", err)
	}
	return n
}

// A draft denied only for its text may be corrected within the same job.
func TestHandleProposeReply_ShapeDenialAllowsARedraft(t *testing.T) {
	for name, bad := range map[string]string{
		"url":      "Details at https://example.com/role",
		"too long": strings.Repeat("a", 5000),
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.seedProfile(db.AgentModeGuarded)
			req := claimedProposal(t, h, "evt:v1:1:555:redraft")
			req.Text = bad
			first := proposeInJob(t, h, req)
			if first.Status != db.ActionDenied || first.Next != nextRedraft {
				t.Fatalf("first=%+v, want a redraftable denial", first)
			}
			req.Text = "Thanks for reaching out! What is the team working on?"
			second := proposeInJob(t, h, req)
			if second.Status == db.ActionDenied || second.ActionID == first.ActionID {
				t.Fatalf("second=%+v, want the corrected draft judged on its own", second)
			}
			if n := jobActions(t, h, req.JobID); n != 1 {
				t.Fatalf("actions=%d, want one per job", n)
			}
			// What the corrected draft decided is now the job's decision.
			req.Text = "Another draft"
			if third := proposeInJob(t, h, req); third.ActionID != second.ActionID {
				t.Fatalf("third=%+v, want the persisted action %d", third, second.ActionID)
			}
		})
	}
}

// Any other denial stays final, and the response says so.
func TestHandleProposeReply_OtherDenialIsFinal(t *testing.T) {
	h := newHarness(t)
	h.seedProfile(db.AgentModeOff)
	req := claimedProposal(t, h, "evt:v1:1:555:final")
	req.Text = "Thanks for reaching out!"
	first := proposeInJob(t, h, req)
	if first.Status != db.ActionDenied || first.Next != nextFinal {
		t.Fatalf("first=%+v, want a final denial", first)
	}
	h.seedProfile(db.AgentModeGuarded)
	req.Text = "A different draft"
	second := proposeInJob(t, h, req)
	if second.ActionID != first.ActionID || second.Status != db.ActionDenied || second.Next != nextFinal {
		t.Fatalf("second=%+v, want the persisted final denial %d", second, first.ActionID)
	}
}

// A call under a stale attempt must not remove the denial it cannot replace.
func TestInsertAgentAction_StaleAttemptKeepsTheDenial(t *testing.T) {
	h := newHarness(t)
	h.seedProfile(db.AgentModeGuarded)
	req := claimedProposal(t, h, "evt:v1:1:555:stale")
	req.Text = "Details at https://example.com/role"
	first := proposeInJob(t, h, req)
	req.Attempt++
	req.Text = "Corrected"
	if replay := proposeInJob(t, h, req); replay.ActionID != first.ActionID || replay.Status != db.ActionDenied {
		t.Fatalf("stale attempt=%+v, want the persisted denial %d", replay, first.ActionID)
	}
	got, err := h.store.GetAgentAction(context.Background(), h.userID, first.ActionID)
	if err != nil || got.Status != db.ActionDenied {
		t.Fatalf("denial after stale call: %+v err=%v", got, err)
	}
}
