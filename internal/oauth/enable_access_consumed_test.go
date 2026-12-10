package oauth

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestEnableAccess_ResubmitAfterSuccessSaysCompleted(t *testing.T) {
	_, mux := newEnableTestServer(t, stubLogin(false, nil))
	es := driveToPhone(t, mux)
	postForm(t, mux, "/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}})
	authCodeRedirect(t, postForm(t, mux, "/oauth/telegram/enable_access/code", url.Values{"es": {es}, "code": {"12345"}}))

	// The browser's back button re-posts the phone form, and a restored tab
	// the code form: both must say the sign-in is done, not that it expired.
	for _, step := range []struct {
		path string
		form url.Values
	}{
		{"/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}}},
		{"/oauth/telegram/enable_access/code", url.Values{"es": {es}, "code": {"12345"}}},
		{"/oauth/telegram/enable_access/password", url.Values{"es": {es}, "password": {"x"}}},
	} {
		rec := postForm(t, mux, step.path, step.form)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, "Sign-in already completed") {
			t.Fatalf("%s after success = %d, want 200 completed page: %s", step.path, rec.Code, body)
		}
		if !strings.Contains(body, "Return to Claude") || strings.Contains(body, "expired") {
			t.Errorf("%s: completed page should name the client and not say expired: %s", step.path, body)
		}
	}
}

func TestEnableAccess_CompletedMarkerExpiresWithCodeTTL(t *testing.T) {
	srv, mux := newEnableTestServer(t, stubLogin(false, nil))
	es := driveToPhone(t, mux)
	postForm(t, mux, "/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}})
	authCodeRedirect(t, postForm(t, mux, "/oauth/telegram/enable_access/code", url.Values{"es": {es}, "code": {"12345"}}))

	later := time.Now().Add(srv.cfg.CodeTTL + time.Minute)
	srv.clock = func() time.Time { return later }
	rec := postForm(t, mux, "/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "expired") {
		t.Fatalf("after CodeTTL = %d, want 400 expired", rec.Code)
	}

	srv.sweep(later)
	srv.mu.Lock()
	_, kept := srv.enablesDone[es]
	srv.mu.Unlock()
	if kept {
		t.Fatal("sweep kept a completed marker older than CodeTTL")
	}
}

func TestEnableAccess_UnknownTokenStillExpired(t *testing.T) {
	_, mux := newEnableTestServer(t, stubLogin(false, nil))
	for _, form := range []url.Values{{"es": {"bogus-token"}}, {}} {
		rec := postForm(t, mux, "/oauth/telegram/enable_access/start", form)
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "already completed") {
			t.Fatalf("form %v = %d, want 400 expired", form, rec.Code)
		}
	}
}

func TestRememberConsumedEnable_BoundedByMaxPending(t *testing.T) {
	srv, _ := newEnableTestServer(t, stubLogin(false, nil))
	srv.cfg.MaxPendingEnable = 2
	t0 := time.Now()
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for i, tok := range []string{"a", "b", "c"} {
		srv.clock = func() time.Time { return t0.Add(time.Duration(i) * time.Second) }
		srv.rememberConsumedEnable(tok, "https://chatgpt.com/connector/oauth/x")
	}
	if len(srv.enablesDone) != 2 {
		t.Fatalf("len = %d, want 2", len(srv.enablesDone))
	}
	if _, ok := srv.enablesDone["a"]; ok {
		t.Fatal("oldest marker was not evicted")
	}
	if got := srv.enablesDone["c"].app; got != "ChatGPT" {
		t.Fatalf("app = %q, want ChatGPT", got)
	}
}
