package oauth

import (
	"context"
	"net/http"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/audience"
)

// audienceWriteTimeout bounds how long counting may delay a sign-in.
const audienceWriteTimeout = time.Second

// countAudience adds one completed sign-in to the monthly country and
// language counters. r must be the request from the person's browser. It is
// best effort: a failure is counted and logged, without header values, and
// the sign-in goes on. See docs/design/connect-audience-counters.md.
func (s *Server) countAudience(r *http.Request, telegramID int64) {
	if r.Header.Get("Sec-GPC") == "1" || s.cfg.CanaryTelegramIDs.Contains(telegramID) ||
		(s.cfg.DemoReviewerEnabled && telegramID == s.cfg.DemoReviewerTGID) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), audienceWriteTimeout)
	defer cancel()
	err := s.store.RecordConnectAudience(ctx, s.clock(),
		audience.Country(r.Header.Get("CF-IPCountry")),
		audience.Language(r.Header.Get("Accept-Language")))
	if err != nil {
		s.logger().Warn("oauth: connect audience count failed", "err", err)
		if s.metrics != nil {
			s.metrics.CountConnectAudienceWriteError()
		}
	}
}
