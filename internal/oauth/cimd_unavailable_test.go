package oauth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
)

// cimdMetrics records the two CIMD counters (mctl-telegram#1675); the rest
// of metricsIface comes from flowMetrics.
type cimdMetrics struct {
	*flowMetrics
	mu          sync.Mutex
	unavailable [][2]string
	stale       []string
	init        [][]string
}

func (m *cimdMetrics) InitOAuthCIMDSeries(routes, causes, stages []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.init = [][]string{routes, causes, stages}
}

func newCIMDMetrics() *cimdMetrics { return &cimdMetrics{flowMetrics: &flowMetrics{}} }

func (m *cimdMetrics) CountOAuthCIMDUnavailable(route, cause string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unavailable = append(m.unavailable, [2]string{route, cause})
}

func (m *cimdMetrics) CountOAuthCIMDStaleServed(where string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stale = append(m.stale, where)
}

func (m *cimdMetrics) snapshot() ([][2]string, []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([][2]string(nil), m.unavailable...), append([]string(nil), m.stale...)
}

// Every retryable refusal is counted with the dependency or component that
// caused it, so the OAuth SLI can exclude exactly the client-host failures
// (document_fetch, jwks_fetch) and keep our own (rate_limited, jti_store).
// Refusals that observed the client (invalid document, failed assertion) are
// not retryable and are not counted.
func TestCIMD_UnavailableIsCountedByCause(t *testing.T) {
	fetchErr := fmt.Errorf("%w: status 503", cimd.ErrFetch)
	cases := []struct {
		name  string
		step  string
		err   error
		code  int
		cause string // "" = not counted
	}{
		{"document host down", cimdStepDocument, fetchErr, http.StatusServiceUnavailable, cimdCauseDocumentFetch},
		{"key set host down", cimdStepJWKS, fetchErr, http.StatusServiceUnavailable, cimdCauseJWKSFetch},
		{"our fetch budget", cimdStepDocument, cimd.ErrRateLimited, http.StatusServiceUnavailable, cimdCauseRateLimited},
		{"our fetch budget, key set", cimdStepJWKS, cimd.ErrRateLimited, http.StatusServiceUnavailable, cimdCauseRateLimited},
		{"our replay store", cimdStepOther, fmt.Errorf("%w: db down", errJTIStore), http.StatusServiceUnavailable, cimdCauseJTIStore},
		{"invalid document", cimdStepDocument, fmt.Errorf("%w: bad", cimd.ErrInvalidDocument), http.StatusBadRequest, ""},
		{"bad assertion", cimdStepJWKS, fmt.Errorf("%w: bad sig", cimd.ErrAssertion), http.StatusBadRequest, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := newTestServer(t)
			m := newCIMDMetrics()
			srv.WithMetrics(m)
			rec := httptest.NewRecorder()
			srv.writeCIMDTokenError(rec, srv.cimdFailure("token_refresh", cimdClientID, c.step, c.err))
			if rec.Code != c.code {
				t.Fatalf("status %d, want %d (%s)", rec.Code, c.code, rec.Body.String())
			}
			if c.code == http.StatusServiceUnavailable && rec.Header().Get("Retry-After") == "" {
				t.Fatal("a retryable refusal must carry Retry-After")
			}
			got, _ := m.snapshot()
			var want [][2]string
			if c.cause != "" {
				want = [][2]string{{tokenRoute, c.cause}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("counted %v, want %v", got, want)
			}
		})
	}
}

// End to end: a refresh refused because the client's document host is down
// is a 503 counted as document_fetch on /oauth/token, and the same at
// authorize is counted on /oauth/authorize.
func TestCIMD_DocumentOutageCountedOnBothRoutes(t *testing.T) {
	stub := &stubCIMD{}
	stub.set(platformDoc(), nil)
	srv := newTestServer(t, withCIMD(stub))
	m := newCIMDMetrics()
	srv.WithMetrics(m)
	mux := newMockRouter()
	srv.Register(mux)

	resp := authCodeTokensFor(t, srv, mux, cimdClientID, cimdCallback)
	rt, _ := resp["refresh_token"].(string)
	stub.set(platformDoc(), fmt.Errorf("%w: status 503", cimd.ErrFetch))
	rec := doTokenRequest(t, mux, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {cimdClientID}})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}

	_, challenge := pkceVerifierAndChallenge()
	q := url.Values{
		"response_type": {"code"}, "client_id": {cimdClientID}, "redirect_uri": {cimdCallback},
		"state": {"s"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	arec := httptest.NewRecorder()
	mux.serve("GET", "/oauth/authorize", arec, httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil))
	if arec.Code != http.StatusServiceUnavailable {
		t.Fatalf("authorize: %d %s", arec.Code, arec.Body.String())
	}

	got, stale := m.snapshot()
	want := [][2]string{{tokenRoute, cimdCauseDocumentFetch}, {authorizeRoute, cimdCauseDocumentFetch}}
	if !reflect.DeepEqual(got, want) || len(stale) != 0 {
		t.Fatalf("counted %v stale %v, want %v and no stale", got, stale, want)
	}
}

// A document the resolver served from its stale copy is used as usual (the
// refresh succeeds) and is counted, so a masked client host outage is still
// visible; it is not a refusal.
func TestCIMD_StaleDocumentIsServedAndCounted(t *testing.T) {
	stub := &stubCIMD{}
	stub.set(platformDoc(), nil)
	srv := newTestServer(t, withCIMD(stub))
	m := newCIMDMetrics()
	srv.WithMetrics(m)
	mux := newMockRouter()
	srv.Register(mux)

	resp := authCodeTokensFor(t, srv, mux, cimdClientID, cimdCallback)
	rt, _ := resp["refresh_token"].(string)
	stale := platformDoc()
	stale.StaleErr = fmt.Errorf("%w: status 503", cimd.ErrFetch)
	stub.set(stale, nil)
	rec := doTokenRequest(t, mux, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {cimdClientID}})
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh with a stale document: %d %s", rec.Code, rec.Body.String())
	}
	got, staleSeen := m.snapshot()
	if len(got) != 0 || !reflect.DeepEqual(staleSeen, []string{"token_refresh"}) {
		t.Fatalf("unavailable %v stale %v, want none and [token_refresh]", got, staleSeen)
	}
}

// WithMetrics exports every label value the code can emit, so the zero
// series cover each counted combination: every cause cimdFailure returns,
// both routes and every resolve site.
func TestCIMD_WithMetricsInitialisesEverySeries(t *testing.T) {
	srv := newTestServer(t)
	m := newCIMDMetrics()
	srv.WithMetrics(m)
	want := [][]string{
		{tokenRoute, authorizeRoute},
		{cimdCauseDocumentFetch, cimdCauseJWKSFetch, cimdCauseRateLimited, cimdCauseJTIStore, cimdCauseOther},
		{"authorize", "display_name", "token_code", "token_refresh"},
	}
	m.mu.Lock()
	got := m.init
	m.mu.Unlock()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("initialised %v, want %v", got, want)
	}
}
