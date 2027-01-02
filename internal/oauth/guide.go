package oauth

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/acquisition"
	"github.com/mctlhq/mctl-telegram/internal/connectfunnel"
	"github.com/mctlhq/mctl-telegram/internal/db"
)

// A guide hint is a browser preference, never evidence of identity or permission.
// Accept only a closed vocabulary. In particular, neither the URL nor any
// campaign or referrer supplied by the browser is copied into an account.
const guideCookie = "__Host-mctl_tg_guide"

func guideHint(r *http.Request) (source, path, binding string) {
	cookies := r.CookiesNamed(guideCookie)
	if len(cookies) != 1 {
		return
	}
	raw := cookies[0].Value
	parts := strings.Split(raw, ".")
	// Max-Age controls browser expiry. A fresh random marker distinguishes
	// re-consent without comparing the browser clock with the server clock.
	if len(parts) != 3 || len(parts[2]) != 32 {
		return
	}
	if _, err := hex.DecodeString(parts[2]); err != nil {
		return
	}
	switch parts[0] {
	case "home":
		path = "/"
	case "docs":
		path = "/docs"
	case "claude", "chatgpt":
		path = "/docs/" + parts[0]
	default:
		return
	}
	switch parts[1] {
	case "google", "other", "unknown":
		sum := sha256.Sum256([]byte(raw))
		return "guide-" + parts[1], path, hex.EncodeToString(sum[:])
	}
	return "", "", ""
}

func (s *Server) guideSnapshot(r *http.Request, redirectURI string) (snapshot, source string) {
	now := s.clock()
	snap := acquisition.New(connectfunnel.ClientLabel(redirectURI), now)
	source, _, snap.GuideBinding = guideHint(r)
	return acquisition.Marshal(snap), source
}

func (s *Server) signupSource(r *http.Request, pending *pendingAuth) *db.Acquisition {
	now := s.clock()
	snap := acquisitionForCallback(pending, now)
	record := toDBAcquisition(snap)
	// Do not carry a stale choice across revocation, a different browser,
	// a new choice, or an expired OAuth flow. Only the first MCP sign-in persists this.
	source, path, binding := guideHint(r)
	if binding != "" && binding == snap.GuideBinding && !snap.CapturedAt.After(now) && now.Sub(snap.CapturedAt) < 30*time.Minute {
		record.State = db.AcquisitionAttributed
		record.LandingPath = path
		record.UTMSource = source
	}
	return record
}
