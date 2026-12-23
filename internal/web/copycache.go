package web

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	// copyMaxAge bounds how far a Markdown copy or llms.txt may lag behind
	// its pages. Most pages are fixed at process start, but /assistants
	// reads its catalog from the registry on every request, so a copy
	// cannot be built once and kept.
	copyMaxAge = time.Minute
	// copyBuildTimeout bounds one build: it no longer ends with the request
	// that started it.
	copyBuildTimeout = 10 * time.Second
)

// copyCache keeps the last successful build of one text for copyMaxAge, so
// anonymous requests cannot make the server render and parse pages each time.
// Concurrent requests share one build. A failed build is not kept: the next
// request tries again.
type copyCache struct {
	mu    sync.Mutex
	text  string
	built time.Time
	now   func() time.Time // time.Now when nil
}

func (c *copyCache) get(r *http.Request, build func(*http.Request) (string, error)) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	if !c.built.IsZero() && now().Sub(c.built) < copyMaxAge {
		return c.text, nil
	}
	// The result is shared, so a client that hangs up must not fail it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), copyBuildTimeout)
	defer cancel()
	text, err := build(r.WithContext(ctx))
	if err != nil {
		return "", err
	}
	c.text, c.built = text, now()
	return text, nil
}
