package oauth

import (
	"html/template"
	"net/http"
	"net/url"
	"time"
)

// consumedEnable remembers an enable_access flow that finished. finishEnable
// deletes the session, so without this a page re-submitted after success (the
// browser's back button, a restored tab, an app reopening a cached page) got
// a 400 "session has expired" although the user was connected, and nothing
// was logged. It holds the client label only, never the identity.
type consumedEnable struct {
	at  time.Time
	app string
}

// rememberConsumedEnable records tok as finished. The caller holds s.mu. The
// map is bounded like s.enables: by MaxPendingEnable, oldest evicted first,
// and swept after CodeTTL.
func (s *Server) rememberConsumedEnable(tok, redirectURI string) {
	if tok == "" {
		return
	}
	if s.enablesDone == nil {
		s.enablesDone = map[string]consumedEnable{}
	}
	if s.cfg.MaxPendingEnable > 0 && len(s.enablesDone) >= s.cfg.MaxPendingEnable {
		var oldestKey string
		var oldestAt time.Time
		for k, d := range s.enablesDone {
			if oldestKey == "" || d.at.Before(oldestAt) {
				oldestKey, oldestAt = k, d.at
			}
		}
		delete(s.enablesDone, oldestKey)
	}
	app := "your app"
	if u, err := url.Parse(redirectURI); err == nil && u.Host != "" {
		app = connectAppName(u.Host)
	}
	s.enablesDone[tok] = consumedEnable{at: s.clock(), app: app}
}

var enableDoneTemplate = template.Must(template.New("enableDone").Parse(enableHead + `    <h1>Sign-in already completed</h1>
    <p>This sign-in finished earlier, so this page is out of date. You do not need to sign in again.</p>
    <p>Return to {{.AppName}}. If {{.AppName}} does not show Telegram as connected, start the connection again from {{.AppName}}.</p>
    <p class="meta">You can close this tab.</p>
` + enableFoot))

type enableDonePage struct {
	AppName string
}

// renderEnableMissing answers an enable_access request whose session is not
// live. A finished session gets the "already completed" page (200); anything
// else keeps the "expired" page (400). Both log the reason, never the token.
func (s *Server) renderEnableMissing(w http.ResponseWriter, tok, route string) {
	reason := "unknown_session"
	var done consumedEnable
	found := false
	s.mu.Lock()
	switch {
	case tok == "":
		reason = "missing_token"
	default:
		if d, ok := s.enablesDone[tok]; ok && s.clock().Sub(d.at) <= s.cfg.CodeTTL {
			done, found = d, true
		} else if _, ok := s.enables[tok]; ok {
			reason = "expired_session"
		}
	}
	s.mu.Unlock()
	if found {
		s.logger().Info("enable: request for an already completed sign-in", "route", route)
		renderEnable(w, http.StatusOK, enableDoneTemplate, enableDonePage{AppName: done.app}, "")
		return
	}
	s.logger().Warn("enable: request for a missing sign-in session", "route", route, "reason", reason)
	renderEnableError(w, "This sign-in session has expired. Close this page and reconnect from your MCP client.")
}
