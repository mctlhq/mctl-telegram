package authn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	jwksTTL          = 10 * time.Minute
	jwksMinRefetch   = 30 * time.Second
	jwksMaxBytes     = 64 << 10
	jwksFetchTimeout = 5 * time.Second
)

// jwksCache holds the mctl-api public keys. The facade never holds a signing
// or shared secret: verification is asymmetric only.
type jwksCache struct {
	url    string
	client *http.Client
	now    func() time.Time

	// flight is a one-slot lock held for every fetch, so concurrent callers
	// share one and lastFailed always describes the latest attempt. A channel
	// rather than a mutex, so waiting for it ends with the caller's context.
	flight chan struct{}

	mu          sync.Mutex
	set         jose.JSONWebKeySet
	loaded      bool
	fetchedAt   time.Time
	lastAttempt time.Time
	// lastFailed: the latest attempt did not yield a key set.
	lastFailed bool
}

func newJWKSCache(url string, client *http.Client, now func() time.Time) *jwksCache {
	if client == nil {
		client = &http.Client{Timeout: jwksFetchTimeout}
	}
	return &jwksCache{url: url, client: client, now: now, flight: make(chan struct{}, 1)}
}

// lock takes flight, or gives up when ctx ends.
func (c *jwksCache) lock(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case c.flight <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// Both cases may have been ready at once.
	if err := ctx.Err(); err != nil {
		c.unlock()
		return err
	}
	return nil
}

func (c *jwksCache) unlock() { <-c.flight }

// Loaded reports whether a JWKS has been fetched successfully at least once.
func (c *jwksCache) Loaded() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loaded
}

// refresh fetches unconditionally, for startup and readiness. It obeys the
// caller's context. A caller whose context has ended sends nothing, and a read
// cut short by it (cancel or deadline; not jwksFetchTimeout) is not recorded: lastFailed describes the endpoint only.
func (c *jwksCache) refresh(ctx context.Context) error {
	if err := c.lock(ctx); err != nil {
		return err
	}
	defer c.unlock()
	c.mu.Lock()
	attempt, failed := c.lastAttempt, c.lastFailed
	c.mu.Unlock()
	err := c.fetch(ctx)
	if err != nil && ctx.Err() != nil {
		c.mu.Lock()
		c.lastAttempt, c.lastFailed = attempt, failed
		c.mu.Unlock()
	}
	return err
}

// fetch reads the key set within jwksFetchTimeout. The caller holds flight.
func (c *jwksCache) fetch(ctx context.Context) error {
	c.mu.Lock()
	c.lastAttempt = c.now()
	// Until this attempt succeeds, it counts as failed.
	c.lastFailed = true
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, jwksFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return errors.New("fetch jwks: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch jwks: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, jwksMaxBytes+1))
	if err != nil {
		return fmt.Errorf("read jwks: %w", err)
	}
	if len(body) > jwksMaxBytes {
		return errors.New("jwks response too large")
	}
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(body, &set); err != nil {
		return errors.New("jwks malformed")
	}
	c.mu.Lock()
	c.set = set
	c.loaded = true
	c.fetchedAt = c.now()
	c.lastFailed = false
	c.mu.Unlock()
	return nil
}

// key returns the public key for kid. An unknown kid triggers at most one
// refetch per jwksMinRefetch; a stale cache is refreshed after jwksTTL.
// (nil, nil) means the set was read and does not hold kid; an error means it
// could not be read.
func (c *jwksCache) key(ctx context.Context, kid string) (*jose.JSONWebKey, error) {
	c.mu.Lock()
	loaded, stale := c.loaded, c.now().Sub(c.fetchedAt) > jwksTTL
	c.mu.Unlock()
	if !loaded || stale {
		if err := c.refreshThrottled(ctx); err != nil && !loaded {
			return nil, err
		}
	}
	if k := c.lookup(kid); k != nil {
		return k, nil
	}
	if err := c.refreshThrottled(ctx); err != nil {
		return nil, err
	}
	return c.lookup(kid), nil
}

var errJWKSBackoff = errors.New("jwks refresh throttled")

// refreshThrottled collapses concurrent refreshes into one and allows at most
// one attempt per jwksMinRefetch, successful or not. A caller that waited on
// another refresh re-checks the cache and does not fetch again.
func (c *jwksCache) refreshThrottled(ctx context.Context) error {
	if err := c.lock(ctx); err != nil {
		return err
	}
	c.mu.Lock()
	now := c.now()
	fresh := c.loaded && now.Sub(c.fetchedAt) <= jwksTTL
	recent := !c.lastAttempt.IsZero() && now.Sub(c.lastAttempt) < jwksMinRefetch
	failed := c.lastFailed
	c.mu.Unlock()
	if recent {
		c.unlock()
		if fresh && !failed {
			return nil
		}
		return errJWKSBackoff
	}
	// A request's read is shared with everyone queued behind it, so a client
	// that goes away does not cut it short: it runs on its own, and this
	// caller waits for it no longer than its context.
	done := make(chan error, 1)
	shared := context.WithoutCancel(ctx)
	go func() {
		defer c.unlock()
		done <- c.fetch(shared)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *jwksCache) lookup(kid string) *jose.JSONWebKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	ks := c.set.Key(kid)
	if len(ks) == 0 {
		return nil
	}
	k := ks[0]
	if !k.IsPublic() {
		return nil
	}
	return &k
}
