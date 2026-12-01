package pa_test

// rate_withdrawal_cards_test.go: approval Cancel and permission Revoke run
// past a spent rate window; Approve does not, and is not consumed.

import (
	"slices"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/pa"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
	"github.com/mctlhq/mctl-telegram/internal/pa/output/safetext"
)

// spendWindow leaves principal's rate window with count updates in it.
func (e *cardEnv) spendWindow(principal int64, count int) {
	e.t.Helper()
	if _, err := e.store.DB.Exec(`INSERT INTO pa_rate(principal, window_start_ms, count) VALUES($1, $2, $3)
		ON CONFLICT (principal) DO UPDATE SET window_start_ms = $2, count = $3`,
		principal, e.h.Now().UnixMilli(), count); err != nil {
		e.t.Fatal(err)
	}
}

func TestApprovalCard_CancelRunsPastTheRateLimit(t *testing.T) {
	forEachDialect(t, func(t *testing.T, s *db.Store) {
		e := newCardEnv(t, s)
		row := e.emit(writeArgs)
		e.spendWindow(alice, jobs.DefaultRateMessages)

		if r := e.press(alice, row.approve); r != pa.ReplyRateLimited {
			t.Fatalf("approve past the limit: %q", r)
		}
		if got := e.approvals(alice); got[0].status != "pending" || e.handed() != 0 {
			t.Fatalf("approve past the limit ran: %+v", got)
		}
		if got := e.cardCallbacks(alice); !slices.Equal(got, []string{pa.ActionApprovalApprove, pa.ActionApprovalCancel}) {
			t.Fatalf("a refused press consumed a button: %v", got)
		}
		if r := e.press(alice, row.cancel); r != pa.ReplyApprovalCancelled {
			t.Fatalf("cancel past the limit: %q", r)
		}
		if got := e.approvals(alice); got[0].status != "cancelled" {
			t.Fatalf("approval %+v", got)
		}
		e.noCalls()
	})
}

func TestPermissions_RevokeRunsPastTheRateLimit(t *testing.T) {
	forEachDialect(t, func(t *testing.T, s *db.Store) {
		e := newPermEnv(t, s)
		grant := e.button(e.one(alice, "/permissions grant "+permTool+" dev-1 5"), safetext.LabelPermissionGrant)
		if r := e.press(alice, grant); r != pa.ReplyPermissionGranted {
			t.Fatalf("grant: %q", r)
		}
		rows := e.rows()
		if len(rows) != 1 {
			t.Fatalf("rows %+v", rows)
		}
		var id string
		if err := s.DB.QueryRow(`SELECT id FROM pa_permissions WHERE principal = $1`, alice).Scan(&id); err != nil {
			t.Fatal(err)
		}
		// A grant screen issued before the window was spent stays refused.
		second := e.button(e.one(alice, "/permissions grant "+permTool+" dev-2 5"), safetext.LabelPermissionGrant)
		e.spendWindow(alice, jobs.DefaultRateMessages)
		if r := e.press(alice, second); r != pa.ReplyRateLimited {
			t.Fatalf("grant past the limit: %q", r)
		}
		if len(e.rows()) != 1 {
			t.Fatalf("a grant ran past the limit: %+v", e.rows())
		}
		// Muted: a revoke that has no button to offer is not answered.
		e.spendWindow(alice, 2*jobs.DefaultRateMessages)
		for _, text := range []string{"/permissions revoke", "/permissions revoke prm_madeup", "/permissions revoke a b"} {
			if msgs := e.say(alice, text); len(msgs) != 0 {
				t.Fatalf("%q past twice the limit was answered: %+v", text, msgs)
			}
		}
		revoke := e.button(e.one(alice, "/permissions revoke "+id), safetext.LabelPermissionRevoke)
		if r := e.press(alice, revoke); r != "" {
			t.Fatalf("a muted revoke was answered: %q", r)
		}
		var active int
		if err := s.DB.QueryRow(`SELECT count(*) FROM pa_permissions WHERE principal = $1 AND revoked_at_ms = 0`, alice).Scan(&active); err != nil {
			t.Fatal(err)
		}
		if active != 0 {
			t.Fatalf("%d permissions still active", active)
		}
	})
}
