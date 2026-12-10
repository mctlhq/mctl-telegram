package s1a

import (
	"context"
	"encoding/json"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
	"path/filepath"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/fixture"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
)

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func catalogDir(name string) string { return filepath.Join("..", "fixtures", name) }

// variantRoute builds a test variant of a fixture (digests recomputed) as a route.
func variantRoute(t testing.TB, catalog, path string, mutate func(def, snap map[string]any), opt fixture.Options) runner.Route {
	t.Helper()
	v := fixture.Build(t, catalogDir(catalog), mutate, opt)
	return runner.Route{Path: path, Dir: v.Dir, ExpectedRevision: v.Revision}
}

// variantA is a one-route variant of catalog A on pathA.
func variantA(t testing.TB, mutate func(def, snap map[string]any)) runner.Route {
	t.Helper()
	return variantRoute(t, "catalog-a", pathA, mutate, fixture.Options{})
}

func projectsOf(snap map[string]any) []any { return snap["projects"].([]any) }

type (
	definitionRevision = definition.Revision
	resolverIface      = resolver.Resolver
)

// breaking wraps a resolver and lets a test damage its result.
type breaking struct {
	inner resolver.Resolver
	fn    func(map[string]any)
}

func (b breaking) Resolve(ctx context.Context, rev *definition.Revision, tool *definition.Tool, args map[string]any) (map[string]any, error) {
	out, err := b.inner.Resolve(ctx, rev, tool, args)
	if err == nil {
		b.fn(out)
	}
	return out, err
}
