package oauth

import (
	"context"
	"net/http"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/acquisition"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

// heardFromQuestionWindow limits the connect screen question to accounts
// created this recently, so an existing user who reconnects is not asked.
const heardFromQuestionWindow = 24 * time.Hour

// Start without a source unless the browser confirms a guide preference.
func toDBAcquisition(a acquisition.Snapshot) *db.Acquisition {
	return &db.Acquisition{
		State:      db.AcquisitionUnknown,
		MCPClient:  a.MCPClient,
		CapturedAt: a.CapturedAt,
	}
}

// shouldAskHeardFrom reports whether to show the optional question. A failed
// read hides it: the question is never worth a failed or noisy sign-in.
func (s *Server) shouldAskHeardFrom(ctx context.Context, uid int64) bool {
	ask, err := s.store.HeardFromUnanswered(ctx, uid, s.clock().Add(-heardFromQuestionWindow))
	if err != nil {
		s.logger().Warn("oauth: heard_from lookup failed", "err", err)
		return false
	}
	return ask
}

// recordHeardFrom stores the optional answer sent with the phone step, once.
// A missing or unlisted value stores nothing, and a failed write never blocks
// the sign-in. The caller holds es.lock.
func (s *Server) recordHeardFrom(r *http.Request, es *enableSession) {
	if !es.askHeardFrom {
		return
	}
	es.askHeardFrom = false
	answer := r.FormValue("heard_from")
	if !acquisition.ValidHeardFrom(answer) {
		return
	}
	if err := s.store.RecordHeardFrom(r.Context(), es.uid, answer); err != nil {
		s.logger().Warn("oauth: heard_from write failed", "err", err)
	}
}
