package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/config"
)

func mintNamedPool(t *testing.T, name string) string {
	t.Helper()
	iss, err := localjwt.NewIssuer([]byte(managedTestSecret), "https://tg.example.test")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := iss.Mint(localjwt.Claims{
		Subject: localjwt.PoolSubjectPrefix + name, Audience: []string{localjwt.PoolAudience},
		Jti: "jti-" + name, OriginalIssuedAt: time.Now().Unix(),
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// #1644: with the default pool names, the managed claim route answers only
// the managed worker's token. The PA worker's token, signed with the same
// key, claims nothing and leaves the job pending.
// Mutation: drop the accepted-names check in PoolProvider.Authenticate.
func TestPoolScope_ManagedRouteRefusesOtherPools(t *testing.T) {
	t.Setenv("AUTH_MODE", "local-jwt")
	t.Setenv("OAUTH_JWT_SIGNING_KEY", managedTestSecret)
	t.Setenv("PUBLIC_BASE_URL", "https://tg.example.test")
	t.Setenv("MANAGED_RUNTIME_ENABLED", "true")
	t.Setenv("AGENT_ENABLED", "true")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := newManagedSurfaceWith(t, cfg)
	s.seedManaged(9501, 1)

	for _, name := range []string{"agent-worker-pa", "agent-worker-pa-preview", "main"} {
		if code, jobs := s.claim(mintNamedPool(t, name)); code != http.StatusUnauthorized || len(jobs) != 0 {
			t.Fatalf("pool %q on the managed route: claim = %d %+v, want 401", name, code, jobs)
		}
	}
	if code, jobs := s.claim(mintNamedPool(t, "agent-worker-managed")); code != http.StatusOK || len(jobs) != 1 {
		t.Fatalf("managed pool: claim = %d %+v, want one job", code, jobs)
	}
}

// #1644: the verifier the PA claim route is built on, with the default
// names, refuses the managed worker's token.
func TestPoolScope_PAVerifierRefusesManagedPool(t *testing.T) {
	t.Setenv("AUTH_MODE", "local-jwt")
	t.Setenv("OAUTH_JWT_SIGNING_KEY", managedTestSecret)
	t.Setenv("PUBLIC_BASE_URL", "https://tg.example.test")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := newManagedSurfaceWith(t, cfg)
	p, err := localjwt.NewPoolProvider(localjwt.PoolProviderConfig{
		Secret: []byte(managedTestSecret), ExpectedIssuer: "https://tg.example.test",
		RevocationCache: s.rc, Names: cfg.PAPoolNames,
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"agent-worker-pa": true, "agent-worker-pa-preview": true,
		"agent-worker-managed": false, "agent-worker-managed-preview": false,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/pa/v1/jobs/claim", nil)
		req.Header.Set("Authorization", "Bearer "+mintNamedPool(t, name))
		id, err := p.Authenticate(req)
		if got := err == nil && id != nil; got != want {
			t.Errorf("pool %q on the PA route: accepted = %v (err %v), want %v", name, got, err, want)
		}
	}
}
