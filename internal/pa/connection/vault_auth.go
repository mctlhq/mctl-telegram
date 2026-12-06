package connection

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// kubernetesAuth is the TransitKEK token source on a cluster: it logs in to
// Vault's Kubernetes auth method with the pod's projected service account
// token and caches the client token for most of its lease. Only the role
// bound to the mctl-telegram service account can then call the transit key
// (threat model T3: "only the service role can call unwrap").
type kubernetesAuth struct {
	base    string
	mount   string
	role    string
	jwtPath string
	client  *http.Client
	// now is time.Now; tests replace it.
	now func() time.Time

	mu      sync.Mutex
	token   string
	renewAt time.Time
}

// Token lifetimes: a token is reused until three quarters of its lease have
// passed, never for less than minTokenReuse (a short lease would otherwise
// mean a login per call), and a lease of 0 (a non-expiring token) is still
// renewed after maxTokenReuse so a revoked role takes effect.
const (
	minTokenReuse = 30 * time.Second
	maxTokenReuse = 30 * time.Minute
	maxJWTSize    = 16 << 10
)

// Token returns a cached Vault token or logs in for a new one.
func (a *kubernetesAuth) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	if a.token != "" && now.Before(a.renewAt) {
		return a.token, nil
	}
	tok, lease, err := a.login(ctx)
	if err != nil {
		a.token = ""
		return "", err
	}
	reuse := lease * 3 / 4
	if lease <= 0 || reuse > maxTokenReuse {
		reuse = maxTokenReuse
	}
	if reuse < minTokenReuse {
		reuse = minTokenReuse
	}
	// The floor never keeps a token past its own lease.
	if lease > 0 && reuse > lease {
		reuse = lease
	}
	a.token, a.renewAt = tok, now.Add(reuse)
	return tok, nil
}

// Invalidate drops the cached token if it is the one Vault refused; a
// token a concurrent call has logged in for since is kept.
func (a *kubernetesAuth) Invalidate(refused string) {
	a.mu.Lock()
	if a.token == refused {
		a.token = ""
	}
	a.mu.Unlock()
}

func (a *kubernetesAuth) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *kubernetesAuth) login(ctx context.Context) (string, time.Duration, error) {
	jwt, err := readJWT(a.jwtPath)
	if err != nil {
		return "", 0, err
	}
	b, err := json.Marshal(map[string]string{"role": a.role, "jwt": jwt})
	if err != nil {
		return "", 0, errors.New("pa connection: vault login: encode")
	}
	endpoint := a.base + "/v1/auth/" + a.mount + "/login"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return "", 0, errors.New("pa connection: vault login: request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return "", 0, errors.New("pa connection: vault login: request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxVaultBody+1))
	if err != nil || len(data) > maxVaultBody {
		return "", 0, errors.New("pa connection: vault login: unreadable response")
	}
	if resp.StatusCode != http.StatusOK {
		// The body is never included: it may echo the request.
		return "", 0, fmt.Errorf("pa connection: vault login: status %d", resp.StatusCode)
	}
	var out struct {
		Auth *struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int64  `json:"lease_duration"`
		} `json:"auth"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", 0, errors.New("pa connection: vault login: malformed response")
	}
	if out.Auth == nil || strings.TrimSpace(out.Auth.ClientToken) == "" {
		return "", 0, errors.New("pa connection: vault login: no client token")
	}
	return out.Auth.ClientToken, time.Duration(out.Auth.LeaseDuration) * time.Second, nil
}

// readJWT reads the projected service account token. A missing, empty or
// oversized file is an error, never an empty credential.
func readJWT(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("pa connection: vault login: service account token unreadable")
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxJWTSize+1))
	if err != nil || len(b) > maxJWTSize {
		return "", errors.New("pa connection: vault login: service account token unreadable")
	}
	jwt := strings.TrimSpace(string(b))
	if jwt == "" {
		return "", errors.New("pa connection: vault login: service account token is empty")
	}
	return jwt, nil
}
