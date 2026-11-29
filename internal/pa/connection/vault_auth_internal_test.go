package connection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestAuth(t *testing.T, lease int) (*kubernetesAuth, *int) {
	t.Helper()
	logins := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		logins++
		_ = json.NewEncoder(w).Encode(map[string]any{"auth": map[string]any{"client_token": "tok-" + string(rune('0'+logins)), "lease_duration": lease}})
	}))
	t.Cleanup(srv.Close)
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte("sa-jwt"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &kubernetesAuth{base: srv.URL, mount: "kubernetes", role: "pa-telegram", jwtPath: p, client: srv.Client()}, &logins
}

// A refusal of an older token does not drop a newer one.
func TestKubernetesAuth_InvalidateOnlyTheRefusedToken(t *testing.T) {
	a, logins := newTestAuth(t, 3600)
	ctx := context.Background()
	t1, _ := a.Token(ctx)
	a.Invalidate(t1)
	t2, _ := a.Token(ctx)
	if t1 == t2 || *logins != 2 {
		t.Fatalf("t1 %q t2 %q logins %d", t1, t2, *logins)
	}
	a.Invalidate(t1) // a late 403 for the old token
	if t3, _ := a.Token(ctx); t3 != t2 || *logins != 2 {
		t.Fatalf("late refusal of %q dropped %q: got %q, logins %d", t1, t2, t3, *logins)
	}
}

// A lease shorter than the reuse floor is not outlived.
func TestKubernetesAuth_ShortLeaseNotOutlived(t *testing.T) {
	a, logins := newTestAuth(t, 10)
	now := time.Unix(1_000_000, 0)
	a.now = func() time.Time { return now }
	ctx := context.Background()
	_, _ = a.Token(ctx)
	now = now.Add(11 * time.Second)
	_, _ = a.Token(ctx)
	if *logins != 2 {
		t.Fatalf("logins = %d, want 2: token reused past its 10s lease", *logins)
	}
}

// The transit error names why there is no token, never a value.
func TestTransitKEK_LoginErrorIsDiagnosable(t *testing.T) {
	k, err := NewTransitKEK(TransitConfig{
		Address: "https://vault.example", Mount: "transit", KeyName: "pa-connections",
		AuthMount: "kubernetes", Role: "pa-telegram", JWTPath: filepath.Join(t.TempDir(), "absent"),
		HTTPClient: http.DefaultClient,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = k.Wrap(context.Background(), make([]byte, 32))
	if err == nil || !strings.Contains(err.Error(), "service account token unreadable") || strings.Contains(err.Error(), "absent") {
		t.Fatalf("err = %v", err)
	}
}
