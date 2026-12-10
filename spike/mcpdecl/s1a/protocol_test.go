package s1a

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
)

const initParams = `{"protocolVersion":"` + protocol + `","capabilities":{},"clientInfo":{"name":"s1a","version":"0"}}`

func jsonValue(t testing.TB, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// definitionTools returns the tools of a normative definition as decoded JSON.
func definitionTools(t testing.TB, catalog string) map[string]map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "fixtures", catalog, "definition.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	def, err := canon.DecodeYAML(b)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, e := range def.(map[string]any)["spec"].(map[string]any)["tools"].([]any) {
		m := e.(map[string]any)
		out[m["id"].(string)] = m
	}
	return out
}

func listTools(t testing.TB, s *server, path string) map[string]map[string]any {
	t.Helper()
	r := s.post(t, path, rpc(2, "tools/list", ""), nil)
	e := decode(t, r)
	if e.Error != nil {
		t.Fatalf("tools/list error %d", e.Error.Code)
	}
	var body struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(e.Result, &body); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, tl := range body.Tools {
		out[tl["name"].(string)] = tl
	}
	return out
}

func sortedNames[V any](m map[string]V) []string {
	var n []string
	for k := range m {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

// TestS1aT1BasicProtocol is S1a-T1.
func TestS1aT1BasicProtocol(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk, func(t *testing.T) {
			s := start(t, normativeRoutes(), optsFor(sdk))

			// initialize negotiates the pinned version; no session header.
			r := s.post(t, pathA, rpc(1, "initialize", initParams), nil)
			var init struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			if err := json.Unmarshal(decode(t, r).Result, &init); err != nil || init.ProtocolVersion != protocol {
				t.Fatalf("initialize answered %q, want %s", init.ProtocolVersion, protocol)
			}
			if r.Header.Get("Mcp-Session-Id") != "" {
				t.Fatal("initialize minted an Mcp-Session-Id")
			}

			// tools/list: exactly the declared tools, schemas JSON-equal.
			want := definitionTools(t, "catalog-a")
			got := listTools(t, s, pathA)
			if !reflect.DeepEqual(sortedNames(got), sortedNames(want)) {
				t.Fatalf("tools/list names %v, want %v", sortedNames(got), sortedNames(want))
			}
			for id, w := range want {
				for _, k := range []string{"inputSchema", "outputSchema"} {
					if !reflect.DeepEqual(got[id][k], jsonValue(t, mustJSON(t, w[k]))) {
						t.Errorf("%s %s differs from the definition", id, k)
					}
				}
			}

			// tools/call get_project alpha.
			e, resp := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
			if resp.Header.Get("Mcp-Session-Id") != "" {
				t.Fatal("tools/call minted an Mcp-Session-Id")
			}
			res := result(t, e)
			wantAlpha := map[string]any{
				"name": "alpha", "title": "Alpha (catalog A)",
				"summary": "Synthetic project alpha as catalog A describes it.",
				"links":   []any{"https://catalog-a.example.test/projects/alpha"},
			}
			if !reflect.DeepEqual(jsonValue(t, res.StructuredContent), wantAlpha) {
				t.Fatalf("structuredContent %s", res.StructuredContent)
			}
			if res.IsError || len(res.Content) != 1 || res.Content[0].Type != "text" {
				t.Fatalf("unexpected content shape")
			}
			if !reflect.DeepEqual(jsonValue(t, []byte(res.Content[0].Text)), wantAlpha) {
				t.Fatal("text content does not mirror structuredContent")
			}
			if res.Meta != nil {
				t.Fatal("_meta present")
			}

			// tools/call list_projects: projection and beta's empty links.
			e, _ = call(t, s, pathA, "catalog_list_projects", `{}`)
			var list struct {
				Items      []map[string]any `json:"items"`
				NextCursor *string          `json:"nextCursor"`
			}
			if err := json.Unmarshal(result(t, e).StructuredContent, &list); err != nil {
				t.Fatal(err)
			}
			wantItems := []map[string]any{
				{"name": "alpha", "title": "Alpha (catalog A)", "links": []any{"https://catalog-a.example.test/projects/alpha"}},
				{"name": "beta", "title": "Beta (catalog A)", "links": []any{}},
			}
			if !reflect.DeepEqual(list.Items, wantItems) || list.NextCursor != nil {
				t.Fatalf("list items %v", list.Items)
			}

			// The unsupported-version answer is recorded, not asserted
			// beyond being a well-formed JSON-RPC envelope.
			r = s.post(t, pathA, rpc(3, "initialize", strings.Replace(initParams, protocol, "1999-01-01", 1)), nil)
			t.Logf("RECORD %s unsupported-version initialize: status=%d body=%s", sdk, r.Status, r.Body)
			_ = decode(t, r)
		})
	}
}

func mustJSON(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestS1aT2EndpointSeparation is S1a-T2.
func TestS1aT2EndpointSeparation(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk, func(t *testing.T) {
			s := start(t, normativeRoutes(), optsFor(sdk))
			a := listTools(t, s, pathA)
			if !reflect.DeepEqual(sortedNames(a), []string{"catalog_get_project", "catalog_list_projects"}) {
				t.Fatalf("route A tools %v", sortedNames(a))
			}
			b := listTools(t, s, pathB)
			if !reflect.DeepEqual(sortedNames(b), []string{"catalog_get_project", "catalog_list_releases"}) {
				t.Fatalf("route B tools %v", sortedNames(b))
			}

			// A tool of B called on A: the SDK's own "tool not found".
			e, _ := call(t, s, pathA, "catalog_list_releases", `{}`)
			if e.Error == nil || e.Error.Code != -32602 {
				t.Fatalf("want JSON-RPC error -32602, got %+v", e.Error)
			}
			t.Logf("RECORD %s tool-not-found: code=%d message=%q", sdk, e.Error.Code, e.Error.Message)
			if strings.Contains(e.Error.Message, "catalog_get_project") {
				t.Fatal("error names a declared tool")
			}

			// Unbound route: 404, no tool names.
			r := s.post(t, "/catalog-c/mcp", rpc(1, "tools/list", ""), nil)
			if r.Status != 404 || strings.Contains(string(r.Body), "catalog_") {
				t.Fatalf("unbound route: %d %s", r.Status, r.Body)
			}
			// Host never selects: the same path with another Host is still A or refused.
			r = s.post(t, pathA, rpc(2, "tools/list", ""), map[string]string{"Host": "catalog-b.example.test"})
			if r.Status != 403 || strings.Contains(string(r.Body), "catalog_") {
				t.Fatalf("default rebinding protection: %d %s", r.Status, r.Body)
			}
		})

		t.Run(sdk+"/host-protection-relaxed", func(t *testing.T) {
			opts := optsFor(sdk)
			opts.Adapter.RelaxHostProtection = true
			opts.Adapter.Hosts = []string{"catalog-a.example.test", "catalog-b.example.test"}
			s := start(t, normativeRoutes(), opts)
			r := s.post(t, pathA, rpc(2, "tools/list", ""), map[string]string{"Host": "catalog-b.example.test"})
			if r.Status != 200 {
				t.Fatalf("relaxed: %d %s", r.Status, r.Body)
			}
			e := decode(t, r)
			var body struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			}
			if err := json.Unmarshal(e.Result, &body); err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, tl := range body.Tools {
				names = append(names, tl.Name)
			}
			sort.Strings(names)
			if !reflect.DeepEqual(names, []string{"catalog_get_project", "catalog_list_projects"}) {
				t.Fatalf("Host naming B on route A listed %v", names)
			}
		})
	}
}
