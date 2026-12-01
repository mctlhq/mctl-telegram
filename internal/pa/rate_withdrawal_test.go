package pa

// rate_withdrawal_test.go: past the rate window's limit an update that only
// takes authority away still runs, and a refused command is not silent.

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
)

// switchLimiter answers every admission with the decision the test set.
type switchLimiter struct{ d *jobs.RateDecision }

func (l switchLimiter) AdmitMessage(context.Context, *sql.Tx, Principal) (jobs.RateDecision, error) {
	return *l.d, nil
}

func TestConversations_RateLimitNeverBlocksLinkWithdrawal(t *testing.T) {
	const alice = 100001
	nonce := strings.Repeat("A", 43)
	for name, over := range map[string]jobs.RateDecision{
		"first refusal": {Notify: true},
		"later refusal": {},
		"muted":         {Muted: true},
	} {
		t.Run(name, func(t *testing.T) {
			d := jobs.RateDecision{Allowed: true}
			h := newLinkHarnessWith(t, true, newTestAllowlist(), switchLimiter{&d})
			h.consent(alice)
			d = over

			// Withdrawals reach AfterCommit.
			if code := h.text(alice, "/disconnect tg"); code != http.StatusOK {
				t.Fatalf("/disconnect: %d", code)
			}
			if code := h.press(alice, LinkCancelPrefix+nonce); code != http.StatusOK {
				t.Fatalf("cancel: %d", code)
			}
			got, _ := h.actions()
			if len(got) != 2 || got[0].Command != CommandDisconnect || got[0].Arg != "tg" || !got[1].Button {
				t.Fatalf("actions past the limit: %+v", got)
			}
			for _, a := range got {
				if a.Muted != over.Muted {
					t.Fatalf("muted = %v, want %v: %+v", a.Muted, over.Muted, a)
				}
			}

			// Everything that adds or reads authority stays refused, and a
			// refused command is told until the window is muted.
			for _, tc := range []struct {
				send    func() int
				command bool
			}{
				{func() int { return h.text(alice, "/connect tg") }, true},
				{func() int { return h.text(alice, "/connections") }, true},
				{func() int { return h.press(alice, "pa:lc:"+nonce) }, false},
				{func() int { return h.press(alice, "no-such-button") }, false},
				{func() int { return h.text(alice, "hello") }, false},
			} {
				before := len(h.replies.replies)
				if code := tc.send(); code != http.StatusOK {
					t.Fatalf("status %d", code)
				}
				want := 0
				if over.Notify || (tc.command && !over.Muted) {
					want = 1
				}
				if n := len(h.replies.replies) - before; n != want {
					t.Fatalf("%d replies, want %d (command=%v)", n, want, tc.command)
				}
				if want == 1 && h.replies.last(alice).reply != ReplyRateLimited {
					t.Fatalf("reply %q", h.replies.last(alice).reply)
				}
			}
			if got, _ := h.actions(); len(got) != 2 {
				t.Fatalf("a refused update reached AfterCommit: %+v", got)
			}
		})
	}
}
