# mcpdecl: declarative MCP runtime, slice S1a (spike)

Status: experimental spike. Nothing here is deployed, imported by the
production binary, or built by any Dockerfile. It is a nested Go module
(`github.com/mctlhq/mctl-telegram/spike/mcpdecl`) so that the root module and
its pinned `github.com/mark3labs/mcp-go` v1.4.0 stay untouched.

It is a local-fixtures-only prototype of the `MCPServerDefinition` v1alpha1
contract of mctlhq/.github#450 (task 4, slice S1a): a closed loader and
validator linked to its inputs by three digests, a typed static resolver, and
one pipeline served on two MCP SDKs (mcp-go v1.7.0 and go-sdk v1.9.0) against
one pinned protocol version (`2025-11-25`). It makes no network connection and
links no model client. It chooses no SDK: task 5 of #450 reads `RESULTS.md`.

## Layout

```
canon/        closed YAML/JSON decode to the JSON model, RFC 8785 JCS, digests
schema/       the S1a JSON Schema subset: compile and validate
definition/   v1alpha1 types, Load, validator, typed LoadError{Rule, Path}
resolver/     typed static resolver: list, getByKey, fields, cursor, cache
core/         transport-neutral call pipeline (input .. output validation)
telemetry/    allowlist slog handler, OTel span processor and metric view
runner/       route table -> http.Handler; tracing, recovery, binding, body cap
adapter/      shared response bound; mcpgo/ and gosdk/ SDK bindings
sitehandler/  option A comparison: hand-written catalog-A handler
fixture/      test-variant builder (digests recomputed)
netobs/       strace trace parser for the process-level part of S1a-T10
s1a/          S1a-T1..T10, table-driven over both SDKs, plus BenchmarkCall
scripts/      netobs.sh (S1a-T10 process level)
cmd/mcpdecl-local/  local runner, listens on 127.0.0.1 only
fixtures/     the four normative fixture files of mctlhq/mctl-telegram#1680
```

## Running

```
cd spike/mcpdecl
go vet ./...
go test -race -count=1 ./...
go test ./s1a -run XXX -bench Call -benchmem
MCPDECL_REQUIRE_NETOBS=1 scripts/netobs.sh   # needs strace, ip and sudo unshare
```

Without `strace` or a network namespace `scripts/netobs.sh` prints `NOT_RUN`
and exits 0, or exits 1 when `MCPDECL_REQUIRE_NETOBS=1` (set in CI).

The revision digests of the two fixtures live only in `s1a/harness_test.go`
(the reviewed route table) and never inside a definition. The module is
deliberately not listed in `.github/dependabot.yml`: its SDK versions are
pinned for the comparison.
