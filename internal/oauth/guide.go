package oauth

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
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

func guideHint(r *http.Request, now time.Time) (source, path, binding string) {
	cookies := r.CookiesNamed(guideCookie)
	if len(cookies) != 1 {
		return
	}
	raw := cookies[0].Value
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || len(parts[2]) != 13 {
		return
	}
	until, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || until <= now.UnixMilli() || until > now.Add(30*time.Minute).UnixMilli() {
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
	source, _, snap.GuideBinding = guideHint(r, now)
	return acquisition.Marshal(snap), source
}

func (s *Server) signupSource(r *http.Request, pending *pendingAuth) *db.Acquisition {
	now := s.clock()
	snap := acquisitionForCallback(pending, now)
	record := toDBAcquisition(snap)
	// Do not carry a stale choice across revocation, a different browser,
	// a new choice, or an expired OAuth flow. Only the first MCP sign-in persists this.
	source, path, binding := guideHint(r, now)
	if binding != "" && binding == snap.GuideBinding && !snap.CapturedAt.After(now) && now.Sub(snap.CapturedAt) < 30*time.Minute {
		record.State = db.AcquisitionAttributed
		record.LandingPath = path
		record.UTMSource = source
	}
	return record
}
