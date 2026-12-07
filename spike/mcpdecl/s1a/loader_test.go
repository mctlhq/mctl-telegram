package s1a

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/fixture"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
)

type m = map[string]any

func spec(def m) m      { return def["spec"].(m) }
func tools(def m) []any { return spec(def)["tools"].([]any) }
func tool(def m, i int) m {
	return tools(def)[i].(m)
}

func mustNotStart(t *testing.T, sdk string, routes []runner.Route, rule string) {
	t.Helper()
	h, err := runner.New(routes, runner.Options{SDK: sdk, Telemetry: newSinks(t).tel})
	var le *definition.LoadError
	if !errors.As(err, &le) {
		t.Fatalf("want a LoadError with rule %s, got %v", rule, err)
	}
	if le.Rule != rule {
		t.Fatalf("rule %q (path %s), want %q", le.Rule, le.Path, rule)
	}
	if h != nil {
		t.Fatal("a handler exists for a refused route")
	}
}

type refusal struct {
	name   string
	rule   string
	mutate func(def, snap m)
	opt    fixture.Options
}

func refusals() []refusal {
	return []refusal{
		{name: "unknown key at top level", rule: "unknown_key", mutate: func(d, _ m) { d["extra"] = "x" }},
		{name: "unknown key nested", rule: "unknown_key", mutate: func(d, _ m) { spec(d)["limits"].(m)["extra"] = 1.0 }},
		{name: "unknown key in a tool", rule: "unknown_key", mutate: func(d, _ m) { tool(d, 0)["extra"] = 1.0 }},
		{name: "duplicate tool id", rule: "duplicate_tool_id", mutate: func(d, _ m) {
			spec(d)["tools"] = append(tools(d), tool(d, 0))
		}},
		{name: "effect write", rule: "effect_not_read", mutate: func(d, _ m) { tool(d, 0)["effect"] = "write" }},
		{name: "schema outside the subset", rule: "schema_outside_subset", mutate: func(d, _ m) {
			tool(d, 0)["inputSchema"].(m)["properties"].(m)["cursor"].(m)["format"] = "date"
		}},
		{name: "local $ref", rule: "schema_outside_subset", mutate: func(d, _ m) {
			tool(d, 0)["outputSchema"].(m)["properties"].(m)["nextCursor"] = m{"$ref": "#/properties/items"}
		}},
		{name: "remote $ref", rule: "fetchable_url", mutate: func(d, _ m) {
			tool(d, 0)["outputSchema"].(m)["properties"].(m)["nextCursor"] = m{"$ref": "https://schemas.example.test/s.json"}
		}},
		{name: "unbounded string", rule: "schema_outside_subset", mutate: func(d, _ m) {
			tool(d, 0)["inputSchema"].(m)["properties"].(m)["cursor"] = m{"type": "string"}
		}},
		{name: "unknown op", rule: "selector_unknown_op", mutate: func(d, _ m) { tool(d, 0)["source"].(m)["op"] = "search" }},
		{name: "expression-shaped collection", rule: "selector_expression", mutate: func(d, _ m) { tool(d, 0)["source"].(m)["collection"] = "$.projects" }},
		{name: "expression-shaped field", rule: "selector_expression", mutate: func(d, _ m) {
			tool(d, 0)["source"].(m)["fields"] = []any{"name", "links[0]"}
		}},
		{name: "template-shaped field", rule: "selector_expression", mutate: func(d, _ m) {
			tool(d, 0)["source"].(m)["fields"] = []any{"{{ name }}"}
		}},
		{name: "missing collection", rule: "selector_missing_collection", mutate: func(d, _ m) { tool(d, 0)["source"].(m)["collection"] = "nope" }},
		{name: "missing field", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["source"].(m)["fields"] = []any{"name", "ghost"}
		}},
		{name: "missing outputSchema", rule: "output_schema_missing", mutate: func(d, _ m) { delete(tool(d, 0), "outputSchema") }},
		{name: "targets member", rule: "network_target", mutate: func(d, _ m) {
			spec(d)["targets"] = []any{m{"name": "upstream"}}
		}},
		{name: "non-static source kind", rule: "network_target", mutate: func(d, _ m) { tool(d, 0)["source"].(m)["kind"] = "http" }},
		{name: "fetchable URL in another field", rule: "fetchable_url", mutate: func(d, _ m) {
			tool(d, 0)["description"] = "https://evil.example.test/leak"
		}},
		{name: "fetchable URL in provenance", rule: "fetchable_url", mutate: func(d, _ m) {
			d["provenance"].(m)["reviewedIn"] = "https://github.com/example/pull/1"
		}},
		{name: "missing limit", rule: "limit_missing", mutate: func(d, _ m) { delete(spec(d)["limits"].(m), "maxResponseBytes") }},
		{name: "out-of-range limit", rule: "limit_out_of_range", mutate: func(d, _ m) { spec(d)["limits"].(m)["maxConcurrentCalls"] = 1000.0 }},
		{name: "out-of-range timeout", rule: "limit_out_of_range", mutate: func(d, _ m) { spec(d)["limits"].(m)["callTimeout"] = "10m" }},
		// 18446744074s * time.Second wraps int64 to about 290ms, inside the range.
		{name: "overflowing timeout", rule: "limit_out_of_range", mutate: func(d, _ m) { spec(d)["limits"].(m)["callTimeout"] = "18446744074s" }},
		{name: "timeout beyond int", rule: "limit_out_of_range", mutate: func(d, _ m) { spec(d)["limits"].(m)["callTimeout"] = "99999999999999999999s" }},
		// A zero page repeats the same cursor forever.
		{name: "zero effective page size", rule: "limit_out_of_range", mutate: func(d, _ m) {
			tool(d, 0)["outputSchema"].(m)["properties"].(m)["items"].(m)["maxItems"] = 0.0
		}},
		// A list tool must accept the nextCursor it returns.
		{name: "list input without cursor", rule: "selector_missing_field", mutate: func(d, _ m) {
			delete(tool(d, 0)["inputSchema"].(m)["properties"].(m), "cursor")
		}},
		{name: "list cursor required", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["inputSchema"].(m)["required"] = []any{"cursor"}
		}},
		{name: "list cursor too short", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["inputSchema"].(m)["properties"].(m)["cursor"] = m{"type": "string", "maxLength": 20.0}
		}},
		{name: "list cursor with enum", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["inputSchema"].(m)["properties"].(m)["cursor"] = m{"type": "string", "enum": []any{"x"}}
		}},
		// The list output must carry the cursor and may omit it on the last page.
		{name: "list output without nextCursor", rule: "selector_missing_field", mutate: func(d, _ m) {
			delete(tool(d, 0)["outputSchema"].(m)["properties"].(m), "nextCursor")
		}},
		{name: "list nextCursor required", rule: "selector_missing_field", mutate: func(d, _ m) {
			o := tool(d, 0)["outputSchema"].(m)
			o["required"] = append(o["required"].([]any), "nextCursor")
		}},
		{name: "list nextCursor too short", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["outputSchema"].(m)["properties"].(m)["nextCursor"] = m{"type": "string", "maxLength": 20.0}
		}},
		{name: "list nextCursor with pattern", rule: "selector_missing_field", mutate: func(d, _ m) {
			tool(d, 0)["outputSchema"].(m)["properties"].(m)["nextCursor"] = m{"type": "string", "maxLength": 128.0, "pattern": "^a+$"}
		}},
		{name: "onOversize truncate", rule: "on_oversize_not_refuse", mutate: func(d, _ m) { spec(d)["limits"].(m)["onOversize"] = "truncate" }},
		{name: "content digest mismatch", rule: "content_digest_mismatch", opt: fixture.Options{KeepContentDigest: true},
			mutate: func(_, s m) { projectsOf(s)[0].(m)["title"] = "Alpha changed" }},
		{name: "compiler-input digest mismatch", rule: "compiler_input_digest_mismatch", opt: fixture.Options{KeepCompilerDigest: true},
			mutate: func(d, _ m) { tool(d, 0)["description"] = "A changed description." }},
		{name: "definition naming its revision (key)", rule: "revision_self_reference", mutate: func(d, _ m) {
			d["provenance"].(m)["revisionDigest"] = "sha256:" + strings.Repeat("0", 64)
		}},
		{name: "definition naming its revision (metadata)", rule: "revision_self_reference", mutate: func(d, _ m) {
			d["metadata"].(m)["revision"] = "x"
		}},
	}
}

// TestS1aT4LoaderRefusals is S1a-T4: one case each, runner.New names the rule
// and no handler exists.
func TestS1aT4LoaderRefusals(t *testing.T) {
	for _, sdk := range sdks {
		for _, c := range refusals() {
			t.Run(sdk+"/"+c.name, func(t *testing.T) {
				r := variantRoute(t, "catalog-a", pathA, c.mutate, c.opt)
				mustNotStart(t, sdk, []runner.Route{r, normativeRoutes()[1]}, c.rule)
			})
		}
	}
}

func TestS1aT4RevisionDigestMismatchAgainstRouteTable(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk, func(t *testing.T) {
			routes := normativeRoutes()
			routes[0].ExpectedRevision = revisionB // table says another revision
			mustNotStart(t, sdk, routes, "revision_digest_mismatch")
		})
	}
}

func TestS1aT4SelfReferenceByValue(t *testing.T) {
	// A definition holding the expected revision digest as a string value is
	// refused before any other rule.
	v := fixture.Build(t, catalogDir("catalog-a"), nil, fixture.Options{})
	_, err := definition.Load(v.Dir, "sha256:"+strings.Repeat("a", 64))
	var le *definition.LoadError
	if !errors.As(err, &le) || le.Rule != "revision_digest_mismatch" {
		t.Fatalf("got %v", err)
	}
	selfRef := fixture.Build(t, catalogDir("catalog-a"), func(d, _ m) {
		d["provenance"].(m)["reviewedIn"] = "sha256:" + strings.Repeat("a", 64)
	}, fixture.Options{})
	_, err = definition.Load(selfRef.Dir, "sha256:"+strings.Repeat("a", 64))
	if !errors.As(err, &le) || le.Rule != "revision_self_reference" {
		t.Fatalf("got %v", err)
	}
}

func TestS1aT4DecoderRefusalsAtLoad(t *testing.T) {
	a, _ := os.ReadFile(filepath.Join(catalogDir("catalog-a"), "definition.yaml"))
	snap, _ := os.ReadFile(filepath.Join(catalogDir("catalog-a"), "snapshot.json"))
	def := string(a)
	cases := map[string]string{
		"duplicate_key":        strings.Replace(def, "metadata:\n  tenant: fixture-a\n", "metadata:\n  tenant: fixture-a\n  tenant: fixture-a\n", 1),
		"yaml_anchor_or_alias": strings.Replace(def, "tenant: fixture-a", "tenant: &t fixture-a", 1),
		"yaml_tag":             strings.Replace(def, "tenant: fixture-a", "tenant: !!str fixture-a", 1),
		"non_json_yaml":        strings.Replace(def, "approvedBy: fixture-owner", "approvedBy: 2001-12-14", 1),
	}
	for rule, text := range cases {
		dir := fixture.Raw(t, []byte(text), snap)
		_, err := definition.Load(dir, revisionA)
		var le *definition.LoadError
		if !errors.As(err, &le) || le.Rule != rule {
			t.Errorf("%s: got %v", rule, err)
		}
	}
	dir := fixture.Raw(t, a, []byte(strings.Replace(string(snap), `"alpha"`, `"alpha", "name": "x"`, 1)))
	_, err := definition.Load(dir, revisionA)
	var le *definition.LoadError
	if !errors.As(err, &le) || le.Rule != "duplicate_key" {
		t.Errorf("snapshot duplicate key: got %v", err)
	}
}

func TestS1aT4EndpointURLsAreAccepted(t *testing.T) {
	r := variantRoute(t, "catalog-a", pathA, func(d, _ m) {
		spec(d)["endpoint"].(m)["aliases"] = []any{"https://alias.example.test/mcp"}
	}, fixture.Options{})
	if _, err := definition.Load(r.Dir, r.ExpectedRevision); err != nil {
		t.Fatalf("resource and aliases URLs must be accepted: %v", err)
	}
}

// TestS1aT4KeyOrderAndWhitespace: a variant of each normative fixture that
// differs only in key order and whitespace has the same three digests.
func TestS1aT4KeyOrderAndWhitespace(t *testing.T) {
	for catalog, want := range map[string]string{"catalog-a": revisionA, "catalog-b": revisionB} {
		v := fixture.Build(t, catalogDir(catalog), nil, fixture.Options{})
		if v.Revision != want {
			t.Fatalf("%s: variant revision %s, want %s", catalog, v.Revision, want)
		}
		orig, _ := os.ReadFile(filepath.Join(catalogDir(catalog), "definition.yaml"))
		variant, _ := os.ReadFile(filepath.Join(v.Dir, "definition.yaml"))
		if string(orig) == string(variant) {
			t.Fatal("variant is not textually different")
		}
		rev, err := definition.Load(v.Dir, want)
		if err != nil {
			t.Fatalf("%s: %v", catalog, err)
		}
		if rev.Digest != want {
			t.Fatalf("%s: digest %s", catalog, rev.Digest)
		}
		o, _ := canon.DecodeJSON([]byte(`{"b":[1,2],"a":{"y":1,"x":2}}`))
		p, _ := canon.DecodeJSON([]byte("{ \"a\" : {\"x\":2,\n\"y\":1},\n \"b\":[1, 2] }"))
		do, _ := canon.DigestOf(o)
		dp, _ := canon.DigestOf(p)
		if do != dp {
			t.Fatal("key order or whitespace changed a digest")
		}
	}
}

func TestS1aNormativeFixturesLoad(t *testing.T) {
	for _, r := range normativeRoutes() {
		rev, err := definition.Load(r.Dir, r.ExpectedRevision)
		if err != nil || rev.Digest != r.ExpectedRevision {
			t.Fatalf("%s: %v", r.Path, err)
		}
	}
}
