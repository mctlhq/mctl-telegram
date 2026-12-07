package s1a

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/definition"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/fixture"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/resolver"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/runner"
)

const (
	sentinelPanic   = "SENTINEL_PANIC_5c1e"
	sentinelSummary = "SENTINEL_SUMMARY_8d2f"
	sentinelNote    = "SENTINEL_NOTE_a37b"
	sentinelBad     = "SENTINEL_BAD_91cc"
)

type panicking struct{}

func (panicking) Resolve(context.Context, *definition.Revision, *definition.Tool, map[string]any) (map[string]any, error) {
	panic(sentinelPanic)
}

func noSentinel(t *testing.T, what, text string) {
	t.Helper()
	if strings.Contains(text, "SENTINEL_") {
		t.Fatalf("a sentinel reached %s", what)
	}
}

// TestS1aT8Sinks is S1a-T8.
func TestS1aT8Sinks(t *testing.T) {
	for _, sdk := range sdks {
		t.Run(sdk+"/panic", func(t *testing.T) {
			opts := optsFor(sdk)
			opts.ResolverFactory = func(*definition.Revision) resolver.Resolver { return panicking{} }
			s := start(t, normativeRoutes(), opts)
			e, resp := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
			isError(t, e, "internal")
			var body map[string]string
			if err := json.Unmarshal([]byte(result(t, e).Content[0].Text), &body); err != nil {
				t.Fatal(err)
			}
			if body["tool"] != "catalog_get_project" || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(body["correlationId"]) {
				t.Fatalf("internal body %v", body)
			}
			noSentinel(t, "the response", string(resp.Body))
			dump := s.sinks.dump(t)
			noSentinel(t, "a sink", dump)
			if !strings.Contains(dump, body["correlationId"]) {
				t.Fatal("correlation id missing from the sinks")
			}
		})

		t.Run(sdk+"/malformed", func(t *testing.T) {
			s := start(t, normativeRoutes(), optsFor(sdk))
			s.post(t, pathA, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+sentinelBad+`", `, nil)
			s.post(t, pathA, rpc(2, "SENTINEL_METHOD_77", ""), nil)
			s.post(t, pathA, rpc(3, "tools/call", `{"name":"SENTINEL_TOOL_55","arguments":{}}`), nil)
			s.post(t, pathA, rpc(4, "tools/list", ""), map[string]string{"Content-Type": "SENTINEL_CT/x", "Accept": "SENTINEL_ACCEPT", "Mcp-Protocol-Version": "SENTINEL_VER"})
			s.post(t, pathA, rpc(5, "tools/list", ""), map[string]string{"X-Sentinel": sentinelBad})
			s.post(t, "/SENTINEL_PATH_12/mcp", sentinelBad, nil)
			s.post(t, pathA, rpc(6, "tools/call", `{"name":"catalog_get_project","arguments":{"name":"`+sentinelBad+`"}}`), nil)
			dump := s.sinks.dump(t)
			noSentinel(t, "a log, span or metric", dump)
			if strings.Contains(dump, "SENTINEL_TOOL_55") {
				t.Fatal("an unaccepted tool name reached a sink")
			}
		})

		t.Run(sdk+"/declared and undeclared fields", func(t *testing.T) {
			r := variantRoute(t, "catalog-a", pathA, func(_, snap m) {
				alpha := projectsOf(snap)[0].(m)
				alpha["summary"] = sentinelSummary
				alpha["internalNote"] = sentinelNote
			}, fixture.Options{})
			s := start(t, []runner.Route{r}, optsFor(sdk))

			// internalNote: nowhere, on both tools.
			for _, c := range []struct{ tool, args string }{
				{"catalog_get_project", `{"name":"alpha"}`}, {"catalog_list_projects", `{}`},
			} {
				_, resp := call(t, s, pathA, c.tool, c.args)
				if strings.Contains(string(resp.Body), sentinelNote) {
					t.Fatalf("%s: undeclared field in the response", c.tool)
				}
			}

			// summary: only in structuredContent and the mirrored text.
			e, resp := call(t, s, pathA, "catalog_get_project", `{"name":"alpha"}`)
			res := result(t, e)
			if !strings.Contains(string(res.StructuredContent), sentinelSummary) || !strings.Contains(res.Content[0].Text, sentinelSummary) {
				t.Fatal("declared field missing from the success response")
			}
			var generic map[string]any
			if err := json.Unmarshal(e.Result, &generic); err != nil {
				t.Fatal(err)
			}
			delete(generic, "structuredContent")
			delete(generic, "content")
			rest, _ := json.Marshal(generic)
			if strings.Contains(string(rest), sentinelSummary) || strings.Contains(string(resp.Header.Get("Content-Type")), sentinelSummary) {
				t.Fatal("declared field outside structuredContent and mirrored text")
			}
			if strings.Contains(string(resp.Body), sentinelNote) {
				t.Fatal("undeclared field in the response")
			}
			// The list tool does not project summary at all.
			_, lresp := call(t, s, pathA, "catalog_list_projects", `{}`)
			if strings.Contains(string(lresp.Body), sentinelSummary) {
				t.Fatal("summary leaked through the list projection")
			}

			noSentinel(t, "a log, span or metric", s.sinks.dump(t))
		})
	}
}
