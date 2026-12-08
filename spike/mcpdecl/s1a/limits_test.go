package s1a

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/fixture"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
)

func manyProjects(snap m, n int) {
	var items []any
	for i := 0; i < n; i++ {
		items = append(items, m{"name": fmt.Sprintf("p%03d", i), "title": fmt.Sprintf("Project %03d", i), "links": []any{}})
	}
	items[0].(m)["summary"] = "Synthetic."
	snap["projects"] = items
}

func withResponseLimit(limit float64, summary string) func(def, snap m) {
	return func(d, s m) {
		spec(d)["limits"].(m)["maxResponseBytes"] = limit
		projectsOf(s)[0].(m)["summary"] = summary
	}
}

func resultBytes(t *testing.T, s *server) int {
	t.Helper()
	e, _ := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
	if r := result(t, e); r.IsError {
		t.Fatalf("baseline call failed: %s", r.Content[0].Text)
	}
	return len(e.Result)
}

// TestS1aT6ResponseSizeAndPagination is S1a-T6.
func TestS1aT6ResponseSizeAndPagination(t *testing.T) {
	summary := strings.Repeat("s", 1200) // result member above the 1024 floor
	for _, sdk := range sdks {
		t.Run(sdk+"/boundary", func(t *testing.T) {
			// Wire capture with a roomy limit gives the size of the result member.
			roomy := variantRoute(t, "catalog-a", pathA, withResponseLimit(262144, summary), fixture.Options{})
			n := resultBytes(t, start(t, []runner.Route{roomy}, optsFor(sdk)))
			if n <= 1024 {
				t.Fatalf("boundary fixture too small: %d", n)
			}

			exact := variantRoute(t, "catalog-a", pathA, withResponseLimit(float64(n), summary), fixture.Options{})
			if got := resultBytes(t, start(t, []runner.Route{exact}, optsFor(sdk))); got != n {
				t.Fatalf("result size changed: %d vs %d", got, n)
			}

			over := variantRoute(t, "catalog-a", pathA, withResponseLimit(float64(n-1), summary), fixture.Options{})
			s := start(t, []runner.Route{over}, optsFor(sdk))
			e, resp := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
			isError(t, e, "response_too_large")
			if strings.Contains(string(resp.Body), "sssss") {
				t.Fatal("partial data was sent")
			}
		})

		t.Run(sdk+"/pagination", func(t *testing.T) {
			a := variantRoute(t, "catalog-a", pathA, func(_, s m) { manyProjects(s, 120) }, fixture.Options{})
			b := variantRoute(t, "catalog-b", pathB, func(_, s m) {
				var rel []any
				for i := 0; i < 30; i++ {
					rel = append(rel, m{"version": fmt.Sprintf("1.0.%d", i), "date": "2026-01-15"})
				}
				s["releases"] = rel
			}, fixture.Options{})
			s := start(t, []runner.Route{a, b}, optsFor(sdk))

			page := func(path, tool, cursor string) (items int, next string) {
				args := `{}`
				if cursor != "" {
					args = `{"cursor":"` + cursor + `"}`
				}
				e, _ := call(t, s, path, tool, args)
				r := result(t, e)
				if r.IsError {
					isError(t, e, "invalid_input")
					return -1, ""
				}
				var out struct {
					Items      []any  `json:"items"`
					NextCursor string `json:"nextCursor"`
				}
				if err := jsonUnmarshal(r.StructuredContent, &out); err != nil {
					t.Fatal(err)
				}
				return len(out.Items), out.NextCursor
			}

			total, cursor, pages := 0, "", 0
			var firstCursor string
			for {
				n, next := page(pathA, "catalog_list_projects", cursor)
				if n < 0 || n > 50 {
					t.Fatalf("page of %d items", n)
				}
				total += n
				pages++
				if firstCursor == "" {
					firstCursor = next
				}
				if len(next) > 128 {
					t.Fatalf("cursor of %d characters", len(next))
				}
				if next == "" {
					break
				}
				cursor = next
			}
			if total != 120 || pages != 3 {
				t.Fatalf("served %d items in %d pages", total, pages)
			}

			// Tampered cursor.
			flip := map[byte]byte{'A': 'B'}
			first := byte('A')
			if c, ok := flip[firstCursor[0]]; ok {
				first = c
			}
			tampered := string(first) + firstCursor[1:]
			if n, _ := page(pathA, "catalog_list_projects", tampered); n != -1 {
				t.Fatal("tampered cursor was accepted")
			}
			// A cursor of the other endpoint.
			_, foreign := page(pathB, "catalog_list_releases", "")
			if foreign == "" {
				t.Fatal("B issued no cursor")
			}
			if n, _ := page(pathA, "catalog_list_projects", foreign); n != -1 {
				t.Fatal("cursor of another endpoint was accepted")
			}
			// Garbage cursor.
			if n, _ := page(pathA, "catalog_list_projects", "not-a-cursor"); n != -1 {
				t.Fatal("garbage cursor was accepted")
			}
		})
	}
}

// TestS1aT9OutputValidation is S1a-T9.
func TestS1aT9OutputValidation(t *testing.T) {
	cases := map[string]func(map[string]any){
		"undeclared property": func(out map[string]any) { out["undeclared"] = "SENTINEL_UNDECLARED" },
		"over-long title":     func(out map[string]any) { out["title"] = strings.Repeat("t", 201) },
	}
	for _, sdk := range sdks {
		for name, breakIt := range cases {
			t.Run(sdk+"/"+name, func(t *testing.T) {
				opts := withResolver(sdk, func(_ *definitionRevision, inner resolverIface) resolverIface {
					return breaking{inner: inner, fn: breakIt}
				})
				s := start(t, normativeRoutes(), opts)
				e, resp := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
				isError(t, e, "schema_violation")
				if strings.Contains(string(resp.Body), "SENTINEL_UNDECLARED") || strings.Contains(string(resp.Body), "ttttt") ||
					strings.Contains(string(resp.Body), "Alpha (catalog A)") {
					t.Fatal("result data leaked with schema_violation")
				}
			})
		}
	}
}
