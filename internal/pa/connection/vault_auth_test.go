package connection_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa/connection"
)

// fakeVaultK8s serves Kubernetes auth login plus the transit engine. A login
// succeeds only for role pa-telegram with the current JWT, and each login
// issues a new token; transit accepts only the latest token.
type fakeVaultK8s struct {
	jwt      atomic.Value // string
	logins   atomic.Int32
	transits atomic.Int32
	current  atomic.Value // string
	noToken  atomic.Bool
}

func (f *fakeVaultK8s) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case r.URL.Path == "/v1/auth/kubernetes/login":
		n := f.logins.Add(1)
		if body["role"] != "pa-telegram" || body["jwt"] != f.jwt.Load().(string) {
			http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)
			return
		}
		tok := "vault-token-" + string(rune('a'+n))
		if f.noToken.Load() {
			tok = ""
		}
		f.current.Store(tok)
		_ = json.NewEncoder(w).Encode(map[string]any{"auth": map[string]any{"client_token": tok, "lease_duration": 3600}})
	case strings.HasPrefix(r.URL.Path, "/v1/transit/"):
		f.transits.Add(1)
		cur, _ := f.current.Load().(string)
		if cur == "" || r.Header.Get("X-Vault-Token") != cur {
			http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/v1/transit/encrypt/pa-connections":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"ciphertext": "vault:v1:" + body["plaintext"]}})
		case "/v1/transit/decrypt/pa-connections":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"plaintext": strings.TrimPrefix(body["ciphertext"], "vault:v1:")}})
		default:
			http.NotFound(w, r)
		}
	default:
		http.NotFound(w, r)
	}
}

func writeJWT(t *testing.T, dir, v string) string {
	t.Helper()
	p := filepath.Join(dir, "token")
	if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func newK8sTransit(t *testing.T, fv *fakeVaultK8s, jwtPath string) connection.KEK {
	t.Helper()
	srv := httptest.NewServer(fv)
	t.Cleanup(srv.Close)
	// The test server is http on 127.0.0.1, which the address rule refuses,
	// so the client rewrites an in-cluster address to it.
	target := srv.URL
	client := &http.Client{Transport: rewriteTransport{target: target}}
	kek, err := connection.NewKEK(connection.KEKConfig{Mode: connection.KEKModeTransit, Transit: connection.TransitConfig{
		Address: "http://vault.vault.svc.cluster.local:8200", Mount: "transit", KeyName: "pa-connections",
		AuthMount: "kubernetes", Role: "pa-telegram", JWTPath: jwtPath, HTTPClient: client,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return kek
}

type rewriteTransport struct{ target string }

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "vault.vault.svc.cluster.local:8200" || r.URL.Scheme != "http" {
		return nil, errors.New("unexpected vault address " + r.URL.String())
	}
	u := *r.URL
	u.Scheme, u.Host = "http", strings.TrimPrefix(rt.target, "http://")
	r2 := r.Clone(r.Context())
	r2.URL = &u
	return http.DefaultTransport.RoundTrip(r2)
}

// TestTransitKEK_KubernetesAuth: the KEK logs in with the projected service
// account token, reuses the Vault token across calls, logs in again after
// Vault refuses it, and fails closed on a missing or empty token file or a
// login that returns no client token.
func TestTransitKEK_KubernetesAuth(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fv := &fakeVaultK8s{}
	fv.jwt.Store("sa-jwt-1")
	kek := newK8sTransit(t, fv, writeJWT(t, dir, "sa-jwt-1"))

	dek := bytes.Repeat([]byte{9}, 32)
	wrapped, err := kek.Wrap(ctx, dek)
	if err != nil {
		t.Fatal(err)
	}
	got, err := kek.Unwrap(ctx, wrapped)
	if err != nil || !bytes.Equal(got, dek) {
		t.Fatalf("round trip: %v", err)
	}
	if n := fv.logins.Load(); n != 1 {
		t.Fatalf("logins = %d, want 1 (token reused)", n)
	}

	// Vault revokes the token: the call fails, the cached token is dropped,
	// and the next call logs in again with the rotated JWT file.
	fv.current.Store("revoked")
	if _, err := kek.Unwrap(ctx, wrapped); !errors.Is(err, connection.ErrUnreadable) {
		t.Fatalf("unwrap with a revoked token: %v", err)
	}
	fv.jwt.Store("sa-jwt-2")
	writeJWT(t, dir, "sa-jwt-2")
	if got, err := kek.Unwrap(ctx, wrapped); err != nil || !bytes.Equal(got, dek) {
		t.Fatalf("unwrap after re-login: %v", err)
	}
	if n := fv.logins.Load(); n != 2 {
		t.Fatalf("logins = %d, want 2", n)
	}

	t.Run("login refused", func(t *testing.T) {
		fv := &fakeVaultK8s{}
		fv.jwt.Store("other")
		kek := newK8sTransit(t, fv, writeJWT(t, t.TempDir(), "sa-jwt-1"))
		if _, err := kek.Wrap(ctx, dek); err == nil {
			t.Fatal("wrap with a refused login succeeded")
		}
		if fv.transits.Load() != 0 {
			t.Fatal("transit was called without a token")
		}
	})
	t.Run("empty token file", func(t *testing.T) {
		fv := &fakeVaultK8s{}
		fv.jwt.Store("")
		kek := newK8sTransit(t, fv, writeJWT(t, t.TempDir(), ""))
		if _, err := kek.Wrap(ctx, dek); err == nil || fv.logins.Load() != 0 {
			t.Fatalf("empty JWT: err %v, logins %d", err, fv.logins.Load())
		}
	})
	t.Run("missing token file", func(t *testing.T) {
		fv := &fakeVaultK8s{}
		kek := newK8sTransit(t, fv, filepath.Join(t.TempDir(), "absent"))
		if _, err := kek.Wrap(ctx, dek); err == nil || fv.logins.Load() != 0 {
			t.Fatalf("missing JWT: err %v, logins %d", err, fv.logins.Load())
		}
	})
	t.Run("login without client token", func(t *testing.T) {
		fv := &fakeVaultK8s{}
		fv.jwt.Store("sa-jwt-1")
		fv.noToken.Store(true)
		kek := newK8sTransit(t, fv, writeJWT(t, t.TempDir(), "sa-jwt-1"))
		if _, err := kek.Wrap(ctx, dek); err == nil || fv.transits.Load() != 0 {
			t.Fatalf("no client token: err %v, transit calls %d", err, fv.transits.Load())
		}
	})
}

// TestTransitConfig_AddressRule: https anywhere; plain http only to a
// .svc.cluster.local host (the accepted F15 residual); everything else is
// refused, including lookalike hosts.
func TestTransitConfig_AddressRule(t *testing.T) {
	base := connection.TransitConfig{Mount: "transit", KeyName: "pa-connections", AuthMount: "kubernetes", Role: "pa-telegram", JWTPath: "/var/run/secrets/vault/token"}
	for addr, ok := range map[string]bool{
		"https://vault.example":                          true,
		"http://vault.vault.svc.cluster.local:8200":      true,
		"http://VAULT.vault.svc.cluster.local:8200":      true,
		"http://vault.example":                           false,
		"http://vault.vault.svc:8200":                    false,
		"http://svc.cluster.local":                       false,
		"http://.svc.cluster.local":                      false,
		"http://vault.svc.cluster.local.evil.example":    false,
		"http://vault.vault.svc.cluster.local:8200/v1":   false,
		"http://user@vault.vault.svc.cluster.local:8200": false,
		"http://vault.vault.svc.cluster.local:8200?x=1":  false,
		"ftp://vault.vault.svc.cluster.local":            false,
		"":                                               false,
	} {
		c := base
		c.Address = addr
		_, err := connection.ValidateTransitConfig(c)
		if ok != (err == nil) {
			t.Errorf("%q: err %v, want ok=%v", addr, err, ok)
		}
	}
	for name, mut := range map[string]func(*connection.TransitConfig){
		"no auth mount":     func(c *connection.TransitConfig) { c.AuthMount = "" },
		"no role":           func(c *connection.TransitConfig) { c.Role = "" },
		"role with a slash": func(c *connection.TransitConfig) { c.Role = "a/b" },
		"relative jwt path": func(c *connection.TransitConfig) { c.JWTPath = "token" },
		"no jwt path":       func(c *connection.TransitConfig) { c.JWTPath = "" },
	} {
		c := base
		c.Address = "https://vault.example"
		mut(&c)
		if _, err := connection.ValidateTransitConfig(c); !errors.Is(err, connection.ErrKEKConfig) {
			t.Errorf("%s: err %v, want ErrKEKConfig", name, err)
		}
	}
}
