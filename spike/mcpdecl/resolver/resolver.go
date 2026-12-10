// Package resolver is the typed static resolver: list and getByKey with a
// fields allowlist, an HMAC-bound opaque cursor, and a cache keyed by tenant,
// endpoint, revision, tool and canonical arguments.
package resolver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strconv"
	"sync"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
)

// Typed resolver errors. Anything else is treated as an internal failure.
var (
	ErrNotFound     = errors.New("not_found")
	ErrInvalidInput = errors.New("invalid_input")
)

// Resolver resolves one validated tool call to a result object.
type Resolver interface {
	Resolve(ctx context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error)
}

// Static resolves from the revision's snapshot collections.
type Static struct {
	key []byte
}

// NewStatic returns a resolver with a per-process random cursor key.
func NewStatic() *Static {
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		panic("resolver: no entropy")
	}
	return &Static{key: k}
}

func (s *Static) mac(rev *definition.Revision, tool *definition.Tool, offset uint64) []byte {
	h := hmac.New(sha256.New, s.key)
	for _, p := range []string{rev.Tenant, rev.Endpoint, rev.Digest, tool.ID, strconv.FormatUint(offset, 10)} {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum(nil)[:definition.CursorMACLen]
}

func (s *Static) encodeCursor(rev *definition.Revision, tool *definition.Tool, offset uint64) string {
	buf := binary.AppendUvarint(nil, offset)
	buf = append(buf, s.mac(rev, tool, offset)...)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (s *Static) decodeCursor(rev *definition.Revision, tool *definition.Tool, c string) (uint64, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(c)
	if err != nil {
		return 0, ErrInvalidInput
	}
	off, n := binary.Uvarint(raw)
	if n <= 0 || len(raw)-n != definition.CursorMACLen {
		return 0, ErrInvalidInput
	}
	if !hmac.Equal(raw[n:], s.mac(rev, tool, off)) {
		return 0, ErrInvalidInput
	}
	return off, nil
}

// Resolve implements Resolver.
func (s *Static) Resolve(_ context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error) {
	items := rev.Collections[tool.Collection]
	switch tool.Op {
	case "getByKey":
		want, _ := args[tool.Arg].(string)
		for _, it := range items {
			if k, _ := it[tool.Key].(string); k == want {
				return project(it, tool.Fields), nil
			}
		}
		return nil, ErrNotFound
	case "list":
		var offset uint64
		if c, ok := args["cursor"].(string); ok {
			o, err := s.decodeCursor(rev, tool, c)
			if err != nil {
				return nil, err
			}
			if o >= uint64(len(items)) {
				return nil, ErrInvalidInput
			}
			offset = o
		}
		end := offset + uint64(tool.PageSize)
		if end > uint64(len(items)) {
			end = uint64(len(items))
		}
		page := make([]any, 0, end-offset)
		for _, it := range items[offset:end] {
			page = append(page, project(it, tool.Fields))
		}
		out := map[string]any{"items": page}
		if end < uint64(len(items)) {
			out["nextCursor"] = s.encodeCursor(rev, tool, end)
		}
		return out, nil
	}
	return nil, ErrInvalidInput
}

// project copies only the allowlisted fields; a missing field stays missing.
func project(item map[string]any, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		if v, ok := item[f]; ok {
			out[f] = deepCopy(v)
		}
	}
	return out
}

func deepCopy(v any) any {
	switch x := v.(type) {
	case []any:
		c := make([]any, len(x))
		for i, e := range x {
			c[i] = deepCopy(e)
		}
		return c
	case map[string]any:
		c := make(map[string]any, len(x))
		for k, e := range x {
			c[k] = deepCopy(e)
		}
		return c
	}
	return v
}

// Cache memoizes successful results of an inner resolver. Every entry is
// keyed by tenant, endpoint, revision digest, tool id and canonical arguments.
type Cache struct {
	Inner Resolver
	mu    sync.Mutex
	m     map[string]map[string]any
}

// NewCache wraps inner.
func NewCache(inner Resolver) *Cache { return &Cache{Inner: inner, m: map[string]map[string]any{}} }

func cacheKey(rev *definition.Revision, tool *definition.Tool, args map[string]any) (string, error) {
	a, err := canon.JCS(args)
	if err != nil {
		return "", err
	}
	return rev.Tenant + "\x00" + rev.Endpoint + "\x00" + rev.Digest + "\x00" + tool.ID + "\x00" + string(a), nil
}

// Resolve implements Resolver.
func (c *Cache) Resolve(ctx context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error) {
	key, err := cacheKey(rev, tool, args)
	if err != nil {
		return nil, ErrInvalidInput
	}
	c.mu.Lock()
	v, ok := c.m[key]
	c.mu.Unlock()
	if ok {
		return deepCopy(v).(map[string]any), nil
	}
	out, err := c.Inner.Resolve(ctx, rev, tool, args)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.m[key] = deepCopy(out).(map[string]any)
	c.mu.Unlock()
	return out, nil
}
