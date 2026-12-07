// Package fixture builds test variants of the normative fixtures with their
// digests recomputed, so tests never replace the normative values.
package fixture

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
)

// Variant is a written fixture directory and its revision digest.
type Variant struct {
	Dir      string
	Revision string
}

// Options controls which digests are left stale on purpose.
type Options struct {
	KeepContentDigest  bool
	KeepCompilerDigest bool
}

// Build copies base (a fixtures/catalog-x directory), applies mutate to the
// decoded definition and snapshot, recomputes the digests and writes the
// result. Definitions are written as JSON, a YAML subset.
func Build(t testing.TB, base string, mutate func(def, snap map[string]any), opt Options) Variant {
	t.Helper()
	defB, err := os.ReadFile(filepath.Join(base, "definition.yaml"))
	must(t, err)
	snapB, err := os.ReadFile(filepath.Join(base, "snapshot.json"))
	must(t, err)
	d, err := canon.DecodeYAML(defB)
	must(t, err)
	s, err := canon.DecodeJSON(snapB)
	must(t, err)
	def, snap := d.(map[string]any), s.(map[string]any)
	if mutate != nil {
		mutate(def, snap)
	}
	content := def["spec"].(map[string]any)["content"].(map[string]any)
	if !opt.KeepContentDigest {
		content["digest"] = digest(t, snap)
	}
	if !opt.KeepCompilerDigest {
		stripped := map[string]any{}
		for k, v := range def {
			if k != "provenance" {
				stripped[k] = v
			}
		}
		def["provenance"].(map[string]any)["compilerInputDigest"] = digest(t, stripped)
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "definition.yaml"), def)
	write(t, filepath.Join(dir, "snapshot.json"), snap)
	return Variant{Dir: dir, Revision: digest(t, def)}
}

// Raw writes literal definition and snapshot bytes (for decoder refusals).
func Raw(t testing.TB, definition, snapshot []byte) string {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "definition.yaml"), definition, 0o600))
	must(t, os.WriteFile(filepath.Join(dir, "snapshot.json"), snapshot, 0o600))
	return dir
}

func digest(t testing.TB, v any) string {
	t.Helper()
	d, err := canon.DigestOf(v)
	must(t, err)
	return d
}

func write(t testing.TB, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	must(t, err)
	must(t, os.WriteFile(path, b, 0o600))
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
