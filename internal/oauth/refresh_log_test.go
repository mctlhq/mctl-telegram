package oauth

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/db"
)

// A refused refresh must say why in the log: the response is terse and an
// expired family is swept, so nothing else records the cause.
func TestToken_RefreshRefusalIsLogged(t *testing.T) {
	srv := newTestServer(t)
	mux := newMockRouter()
	srv.Register(mux)
	var buf bytes.Buffer
	srv.log = slog.New(slog.NewTextHandler(&buf, nil))

	first := authCodeTokens(t, srv, mux)["refresh_token"].(string)

	refresh := func(token, clientID string) string {
		t.Helper()
		buf.Reset()
		doTokenRequest(t, mux, url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {token},
			"client_id":     {clientID},
		})
		out := buf.String()
		if token != "" && strings.Contains(out, token) {
			t.Fatalf("log carries the refresh token: %s", out)
		}
		return out
	}
	want := func(out, reason string) {
		t.Helper()
		if !strings.Contains(out, "reason="+reason) {
			t.Errorf("log = %q, want reason=%s", out, reason)
		}
	}

	want(refresh("", "claude"), "missing_parameters")
	want(refresh("no-such-token", "claude"), "unknown_token")
	want(refresh(first, "someone-else"), "client_id_mismatch")

	// A client that puts its refresh token in client_id must not get it logged.
	for _, out := range []string{
		refresh(first, first),
		refresh("claude.ai", first),
		refresh("no-such-token", "https://client.example/c.json?token="+first),
	} {
		if strings.Contains(out, first) {
			t.Fatalf("log carries the refresh token: %s", out)
		}
	}
	// A known prefix does not make free text loggable.
	for _, id := range []string{"tgdcr_12025550123", "tgmcp_12025550123", strings.Repeat("x", 4*refreshLogClientIDMax)} {
		out := refresh("no-such-token", id)
		want(out, "unknown_token")
		if strings.Contains(out, id) || !strings.Contains(out, "client_id=unrecognized") {
			t.Errorf("log = %q, want an unknown client_id withheld", out)
		}
	}
	// A client this server knows is named.
	if out := refresh("no-such-token", ConnectClientID); !strings.Contains(out, "client_id="+ConnectClientID) {
		t.Errorf("log = %q, want the known client named", out)
	}

	base := time.Now()
	refresh(first, "claude.ai") // rotates first; its replay past the window is reuse
	srv.clock = func() time.Time { return base.Add(2 * rotationGraceWindow) }
	out := refresh(first, "claude.ai")
	want(out, "reuse_detected")
	if !strings.Contains(out, "family_id=") || !strings.Contains(out, "user_id=") {
		t.Errorf("log = %q, want the family and the user of the matched token", out)
	}

	second := authCodeTokens(t, srv, mux)["refresh_token"].(string)
	srv.clock = func() time.Time { return base.Add(srv.cfg.RefreshTokenTTL + time.Hour) }
	want(refresh(second, "claude.ai"), "expired")
}

// A registration that cannot be read must not be reported as absent.
func TestPresentedClientID_LookupFailureIsUnverified(t *testing.T) {
	ctx := context.Background()
	id := dynamicClientIDPrefix + "not-registered"

	if got := newTestServer(t).presentedClientID(ctx, id, false); got != "unrecognized" {
		t.Errorf("absent client = %q, want unrecognized", got)
	}
	// The SQLite test store has no registration table, so in database mode
	// every read fails with something other than "not found".
	srv := newTestServer(t, func(c *Config) { c.UseDBForOAuth = true })
	if got := srv.presentedClientID(ctx, id, false); got != "unverified" {
		t.Errorf("failed lookup = %q, want unverified", got)
	}
}

// Neither the path nor the query of a URL client_id reaches the log.
func TestLogClientID_URLKeepsHostOnly(t *testing.T) {
	id := "https://client.example/private-segment/c.json?key=private-query"
	got := logClientID(id)
	if !strings.HasPrefix(got, "https://client.example#") || strings.Contains(got, "private") {
		t.Errorf("logClientID = %q, want the host and a fingerprint", got)
	}
	if got == logClientID("https://client.example/other.json") {
		t.Errorf("two clients on one host share %q", got)
	}
	if got := logClientID(strings.Repeat("a", 2*refreshLogClientIDMax)); len(got) != refreshLogClientIDMax {
		t.Errorf("length = %d, want %d", len(got), refreshLogClientIDMax)
	}
}

// The warnings written outside logRefreshRefused shorten a URL client_id too.
func TestToken_RefreshCeilingRefusalShortensURLClientID(t *testing.T) {
	const id = "https://client.example/private-segment/c.json"
	srv := newTestServer(t, func(c *Config) {
		c.ClientProfiles.ScopeCeilingByClientID = map[string][]string{id: {"admin:users:read"}}
	})
	mux := newMockRouter()
	srv.Register(mux)
	var buf bytes.Buffer
	srv.log = slog.New(slog.NewTextHandler(&buf, nil))

	ctx := context.Background()
	uid, err := srv.store.EnsureUserByTelegramID(ctx, 42, "alice_tg", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.store.SaveRefreshToken(ctx, "synthetic-refresh", db.RefreshToken{
		FamilyID: "fam", UserID: uid, ClientID: id, TelegramID: 42,
		Scope: "telegram:dialogs:read", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	doTokenRequest(t, mux, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {"synthetic-refresh"},
		"client_id":     {id},
	})
	out := buf.String()
	if !strings.Contains(out, "reason=scope_ceiling") || strings.Contains(out, "private-segment") {
		t.Errorf("log = %q, want the ceiling refusal without the client_id path", out)
	}
}
