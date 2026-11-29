package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/canaryguard"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// signedInAs is the sign-in context of a user that exists in the store.
func signedInAs(t *testing.T, srv *Server, telegramID int64) oauthCtx {
	t.Helper()
	uid, err := srv.store.EnsureUserByTelegramID(context.Background(), telegramID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return oauthCtx{
		ClientID: "claude.ai", RedirectURI: "https://claude.ai/cb", TelegramID: telegramID,
		UserID: uid, SignInStartedAt: srv.clock(),
	}
}

func mintWith(t *testing.T, srv *Server, telegramID int64, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/oauth/telegram/callback", nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	if _, ok := srv.mintAuthCode(w, r, signedInAs(t, srv, telegramID)); !ok {
		t.Fatalf("mintAuthCode refused: %d %s", w.Code, w.Body.String())
	}
	return w
}

func audienceCounts(t *testing.T, srv *Server) []string {
	t.Helper()
	rows, err := srv.store.DB.Query(
		`SELECT dimension || ' ' || value || ' ' || count FROM connect_audience_monthly ORDER BY dimension, value`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

var browserHeaders = map[string]string{"CF-IPCountry": "ME", "Accept-Language": "ru-RU,ru;q=0.9"}

func TestConnectAudience_CompletedSignInIsCountedOncePerDimension(t *testing.T) {
	srv := newTestServer(t)
	mintWith(t, srv, danaTelegramID, browserHeaders)
	want := []string{"country ME 1", "language ru 1"}
	if got := audienceCounts(t, srv); !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %q, want %q", got, want)
	}
}

// Both ways a browser sign-in ends with a code reach the counting point.
func TestConnectAudience_BothCodeIssuersCount(t *testing.T) {
	srv := newTestServer(t)
	for _, issue := range []func(http.ResponseWriter, *http.Request, oauthCtx){
		srv.issueAuthCode,
		func(w http.ResponseWriter, r *http.Request, oc oauthCtx) {
			srv.issueAuthCodeWithoutSession(w, r, oc, false)
		},
	} {
		r := httptest.NewRequest(http.MethodGet, "/oauth/telegram/callback", nil)
		r.Header.Set("CF-IPCountry", "ME")
		issue(httptest.NewRecorder(), r, signedInAs(t, srv, danaTelegramID))
	}
	want := []string{"country ME 2", "language unknown 2"}
	if got := audienceCounts(t, srv); !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %q, want %q", got, want)
	}
}

func TestConnectAudience_FullBrowserSignInIsCounted(t *testing.T) {
	srv, mux := newEnableTestServer(t, stubLogin(false, nil))
	_, challenge := pkceVerifierAndChallenge()
	rec := callbackViaChi(t, mux, authorizeViaChi(t, mux, challenge))
	es := extractInputValue(t, rec.Body.String(), "es")
	if got := audienceCounts(t, srv); got != nil {
		t.Fatalf("counted before the sign-in completed: %q", got)
	}
	postForm(t, mux, "/oauth/telegram/enable_access/start", url.Values{"es": {es}, "phone": {"+14155551234"}})
	rec = postForm(t, mux, "/oauth/telegram/enable_access/code", url.Values{"es": {es}, "code": {"12345"}})
	if !strings.Contains(rec.Body.String(), "code=") {
		t.Fatalf("sign-in did not complete: %d %s", rec.Code, rec.Body.String())
	}
	want := []string{"country unknown 1", "language unknown 1"}
	if got := audienceCounts(t, srv); !reflect.DeepEqual(got, want) {
		t.Fatalf("counts = %q, want %q", got, want)
	}
}

func TestConnectAudience_NotCounted(t *testing.T) {
	const canary, demo = 500100777, 500100888
	srv := newTestServer(t, func(c *Config) {
		c.CanaryTelegramIDs = canaryguard.Set{canary: struct{}{}}
		c.DemoReviewerEnabled = true
		c.DemoReviewerUsername, c.DemoReviewerPassword, c.DemoReviewerTGID = "demo", "demo-password", demo
	})
	mintWith(t, srv, canary, browserHeaders)
	mintWith(t, srv, demo, browserHeaders)
	mintWith(t, srv, danaTelegramID, map[string]string{"CF-IPCountry": "ME", "Sec-GPC": "1"})
	if got := audienceCounts(t, srv); got != nil {
		t.Fatalf("counts = %q, want none", got)
	}
}

func TestConnectAudience_StoreFailureKeepsSignInAndIsCounted(t *testing.T) {
	srv := newTestServer(t)
	m := metrics.New()
	srv.WithMetrics(m)
	if _, err := srv.store.DB.Exec(`DROP TABLE connect_audience_monthly`); err != nil {
		t.Fatal(err)
	}
	mintWith(t, srv, danaTelegramID, browserHeaders) // fails the test if refused
	if got := testutil.ToFloat64(m.ConnectAudienceWriteErrorsTotal); got != 1 {
		t.Fatalf("write errors = %v, want 1", got)
	}
}
