package web

import (
	"context"
	"net/http"
	"time"
)

const (
	// copyMaxAge bounds how far a Markdown copy or llms.txt may lag behind
	// its pages. Most pages are fixed at process start, but /assistants
	// reads its catalog from the registry on every request, so a copy
	// cannot be built once and kept.
	copyMaxAge = time.Minute
	// copyRetryAfter is how long a failed build is answered from memory, so
	// a page that keeps failing is not rendered once per waiting request.
	copyRetryAfter = 5 * time.Second
	// copyBuildTimeout bounds one build: it no longer ends with the request
	// that started it.
	copyBuildTimeout = 10 * time.Second
)

// copyCache keeps the last build of one text for copyMaxAge, or its error for
// copyRetryAfter, so anonymous requests cannot make the server render and
// parse pages each time. Concurrent requests share one build, and one whose
// client has gone stops waiting for it.
type copyCache struct {
	slot  chan struct{} // holds one token while a request reads or builds
	text  string
	err   error
	built time.Time
	now   func() time.Time
}

func newCopyCache() *copyCache {
	return &copyCache{slot: make(chan struct{}, 1), now: time.Now}
}

func (c *copyCache) get(r *http.Request, build func(*http.Request) (string, error)) (string, error) {
	select {
	case c.slot <- struct{}{}:
		defer func() { <-c.slot }()
	case <-r.Context().Done():
		return "", r.Context().Err()
	}
	keep := copyMaxAge
	if c.err != nil {
		keep = copyRetryAfter
	}
	if !c.built.IsZero() && c.now().Sub(c.built) < keep {
		return c.text, c.err
	}
	// select picks at random when both cases are ready.
	if err := r.Context().Err(); err != nil {
		return "", err
	}
	// The result is shared, so a client that hangs up must not fail it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), copyBuildTimeout)
	defer cancel()
	c.text, c.err = build(r.WithContext(ctx))
	c.built = c.now()
	return c.text, c.err
}
