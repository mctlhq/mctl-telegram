package paserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/pa"
)

// #1644: the PA claim route as BuildPA wires it refuses a pool outside
// PA_POOL_NAMES. Mutation: build its provider with the managed names, or drop
// the accepted-names check in PoolProvider.Authenticate.
func TestPAClaim_RefusesOtherPools(t *testing.T) {
	store := paTestStore(t)
	_, rt := buildEnabledPA(t, store)
	mux := chi.NewRouter()
	rt.Mount(mux)
	iss, err := localjwt.NewIssuer([]byte(testPASigningKey), testPABaseURL)
	if err != nil {
		t.Fatal(err)
	}
	claim := func(name string) int {
		tok, err := iss.Mint(localjwt.Claims{
			Subject: localjwt.PoolSubjectPrefix + name, Audience: []string{localjwt.PoolAudience},
			Jti: "jti-" + name, OriginalIssuedAt: time.Now().Unix(),
		}, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, pa.RouteClaim, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w.Code
	}
	if code := claim("agent-worker-managed"); code != http.StatusUnauthorized {
		t.Fatalf("managed pool on the PA claim route: %d, want 401", code)
	}
	if code := claim("main"); code != http.StatusNoContent {
		t.Fatalf("accepted pool on an empty queue: %d, want 204", code)
	}
}
