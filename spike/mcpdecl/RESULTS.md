# S1a results

Task 5 of mctlhq/.github#450 reads this file. S1a makes no SDK choice.

Recorded locally with Go 1.26.7 on Linux amd64, `go test -race -count=1 ./...`
in `spike/mcpdecl`. CI re-runs the suite and the process-level network
observation; update this file from the CI run if it differs.

## Pinned protocol version

`2025-11-25`, for both SDKs. It is the newest revision that still has the
`initialize` handshake that S1a-T1 tests; both SDKs negotiate it by returning
the client's version unchanged.

- mcp-go v1.7.0: `mcp/version.go:15-33` lists `2026-07-28`, `2025-11-25`,
  `2025-06-18`, `2025-03-26`, `2024-11-05`; `:43`
  `LATEST_LEGACY_PROTOCOL_VERSION = ProtocolVersion20251125`; `:100-111`
  `NegotiateLegacyVersion` returns a valid non-modern client version
  unchanged; `server/server.go:1439-1440` applies it in `initialize`.
- go-sdk v1.9.0: `mcp/shared.go:51-64` `supportedProtocolVersions` includes
  `2025-11-25`; `:77-95` `negotiatedVersion`; `mcp/server.go:2405` applies it
  in `initialize`; `ServerOptions.SupportedProtocolVersions` is set to
  `["2025-11-25"]`.

Both run stateless with JSON responses; neither required nor returned an
`Mcp-Session-Id` header in any test.

## Per-SDK outcomes

| Test | mcp-go v1.7.0 | go-sdk v1.9.0 |
|---|---|---|
| S1a-T1 basic protocol | pass | pass |
| S1a-T2 endpoint separation (both Host configurations) | pass | pass |
| S1a-T3 same-key cache isolation | pass | pass |
| S1a-T4 loader refusals, key order and whitespace | pass | pass |
| S1a-T5 input validation, 404 before body, 413 before parsing | pass | pass |
| S1a-T6 response size boundary and pagination | pass | pass |
| S1a-T7 concurrency and timeout | pass | pass |
| S1a-T8 sinks and sentinels | pass | pass |
| S1a-T9 output validation | pass | pass |
| S1a-T10 in-process (counting transport, resolver, DNS dial) | pass | pass |
| S1a-T10 build level (model-client denylist, go.mod allowlist) | pass | pass |
| S1a-T10 process level (`scripts/netobs.sh`) | pass in CI (NOT_RUN locally) | pass in CI (NOT_RUN locally) |

S1a-T10 process level was `NOT_RUN` in the authoring environment (no `strace`,
no `sudo`, `unshare --net` not permitted). The trace parser and its checks are
unit tested on synthetic traces (`netobs/`), but the observation itself has
not been executed. In CI the step runs with `MCPDECL_REQUIRE_NETOBS=1`, so an
unavailable observation fails the job. Task 5 must not count T10 as passed
until the CI step has run green.

CI run of `969c4ec` (mctl-telegram Actions run 47867265395, job `test-core`
on `ubuntu-latest`, 2026-12-07): `S1a-T10 process level: control observed (9
events), suite clean (47 loopback events)`. The positive control's
non-loopback connect and port-53 send were seen; the whole suite, both SDKs,
made only loopback connections and no DNS send. The process-level part is
therefore passed for this commit.

## Exact SDK envelopes

Tool not found (`tools/call` of `catalog_list_releases` on route A), both HTTP
200 with JSON-RPC error code `-32602`:

- mcp-go: `tool 'catalog_list_releases' not found: tool not found`
- go-sdk: `unknown tool "catalog_list_releases"`

`initialize` with an unsupported client version (`1999-01-01`): both SDKs
answer HTTP 200 with `protocolVersion: "2025-11-25"` and no error, leaving the
client to disconnect. Neither refuses it. mcp-go offers no server-side version
allowlist for `initialize`; go-sdk accepts `SupportedProtocolVersions` but its
negotiation also answers the newest handshake-era version.

DNS rebinding protection: on a loopback connection with `Host:
catalog-b.example.test`, both SDKs answer 403 by default; with protection
relaxed (mcp-go `WithAllowedHosts`, go-sdk `DisableLocalhostProtection`) the
request reaches route A and lists exactly A's tools. The route is chosen from
the path before either SDK sees the request.

## SDK behaviour that deviated from, or needed care against, the contract

- Both SDKs answer HTTP 200 for the JSON-RPC "tool not found" case; the
  contract's typed errors are tool-level results (`isError: true`) and are
  therefore only produced for tools the SDK accepted.
- go-sdk adds `ttlMs` and `cacheScope` to the `tools/list` result and
  advertises `logging` and `tools.listChanged` capabilities; mcp-go does not.
  Schemas in `tools/list` are JSON-equal to the definition's on both.
- mcp-go v1.7.0 offers opt-in input validation (`WithInputSchemaValidation`);
  it is not enabled, so both SDKs run the same S1a validator.
- mcp-go `WithRecovery` puts the panic text in the error and is not used; the
  core and the runner recover and discard the panic value.
- The HTTP-level outcomes (404, 413) and any 4xx/5xx the SDK itself produces
  (for example a 400 for a malformed body, a 403 for a rebinding refusal) are
  recorded in telemetry as `not_found`, `invalid_input` or `internal`; the
  closed outcome set has no dedicated value for them.
- A remote `$ref` is refused with `fetchable_url` rather than
  `schema_outside_subset`, because the URL check runs first and the string has a
  URI scheme. A local `$ref` is refused with `schema_outside_subset`. Either
  way the definition is refused.
- `go.opentelemetry.io/otel/metric` is a direct requirement (the meter API that
  the allowlisted `sdk/metric` implies) and was added to the T10 allowlist
  beside the entries of the proposal.

## Response bound

`maxResponseBytes` counts the UTF-8 bytes of the JSON-RPC `result` member as
the SDK writes it. S1a-T6 captures the wire `result` of a call, then serves the
same call with the limit set to exactly that size (passes) and one byte less
(`response_too_large`, nothing partial). It passes on both SDKs, which shows
the adapters' `json.Marshal` of the SDK result type equals the wire bytes.

## Separately routed site handler (option A of #450)

`sitehandler/` is a hand-written catalog-A handler on its own route, mcp-go
v1.7.0, two tools coded directly: no definition, no loader, no digests.

| Measure | site handler | runner, mcp-go | runner, go-sdk |
|---|---|---|---|
| Lines of Go (non-test) | 67 | runner 202 + core 158 + resolver 185 + definition 756 + schema 466 + canon 598 + telemetry 282 + adapter 64 + 80 = 2791 | same, adapter 64 + 67 = 2778 |
| Direct module dependencies | 1 (mcp-go) | 5 (mcp-go, yaml.v3, otel, otel/sdk, otel/sdk/metric; plus otel/metric and otel/trace) | same with go-sdk |
| Latency per call | about 0.17 to 0.21 ms | about 0.37 ms | about 0.41 to 0.48 ms |
| Allocations per call | about 34 KB, 212 allocs | about 45 KB, 330 allocs | about 27 KB, 267 allocs |

Latency and allocations: `go test ./s1a -run XXX -bench Call -benchtime
20000x -count=3`, one handler call in process with no network, a warm cache for
the runner. The runner includes request body capping, telemetry (span, log
line, metrics into discarding sinks), input and output validation and the
response bound.

S1a-T1 against the site handler: initialize negotiates `2025-11-25` (pass); no
session header (pass); `tools/list` names equal the definition (pass); input
and output schemas equal the definition (fail: the handler declares no output
schema and builds the input schema with the SDK helpers); `get_project alpha`
structuredContent (pass); a missing `summary` stays missing for `beta` (fail:
the handler returns an empty string); a wrong-typed input answers
`invalid_input` (pass, by hand-written code).

S1a-T8 against the site handler: a panic in the handler is not recovered. The
connection is dropped (no typed `internal` body, no correlation id) and the
panic value, here the sentinel, is written to the `net/http` server error log
and stack. A malformed request body with a sentinel reached neither the
response nor the captured logs in this run.

Controls checklist (what the site handler carries, or a site would have to
re-implement per route):

| Control | site handler |
|---|---|
| Closed decoding, three digests, revision anchored outside the artifact | absent |
| Tool allowlist from a reviewed definition | by hand (two `AddTool` calls) |
| Input validation | partial (`RequireString`; no pattern, length or unknown-property check) |
| Output validation and `schema_violation` | absent |
| Limits: request cap, response bound, per-page, concurrency, timeout | absent |
| Typed errors with correlation id | absent (two ad-hoc error strings) |
| Panic handling without the value in any sink | absent |
| Sink allowlist (logs, spans, metrics) | absent |
| Cache keying by tenant, endpoint, revision, tool, arguments | not applicable (no cache) |
| Pagination with a bound opaque cursor | absent |
| Fields allowlist projection | by hand, per tool |

S1a draws no conclusion from these numbers; they are input to task 5.
