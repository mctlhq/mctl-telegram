# PA portable personal dashboard MCP App: Phase A research report

Issue: [mctlhq/mctl-telegram#1589](https://github.com/mctlhq/mctl-telegram/issues/1589).
Proposal: `platform-gitops/agents-state/mctl-telegram/proposals/issue-1589-spike-pa-portable-personal-dashboard-mcp/`.

## Scope and status

This is the Phase A report only (tasks 1, 2, 12 and A13-A16 of the proposal,
as narrowed by the 2026-12-06 owner amendment). It adds no code, migration,
route, tool, profile, flag, test bot or rollout. Phase B (tasks 3-11, tests
T1-T21) is HOLD pending a separate independent review and explicit owner GO.

Evidence convention: every claim cites a path in this repository at the
commit this report was written against. Nothing was executed against a live
host, bot or account. All Phase B evidence is `NOT_RUN`. Where the Go module
cache holding `github.com/mark3labs/mcp-go v1.4.0` was not available in the
authoring environment, the SDK cells below are `UNKNOWN` rather than guessed.

## 1. Inventory (task 1)

| Area | Current state | Source |
| --- | --- | --- |
| PA dashboard state | None. No PA dashboard table, tool, route or resource exists. | `git grep -i pa_dashboard` returns nothing; no such path under `internal/pa` |
| MCP Apps resources | Registered only when `AppsEnabled`; capabilities are `WithResourceCapabilities(false, false)` (subscribe=false, listChanged=false) plus the Apps extension. Resources: legacy app and dashboard, and the versioned workspace resource. | `internal/mcp/server.go` (the `if s.AppsEnabled` block), `internal/mcpui/workspace.go` (`WorkspaceResourceURI` workspace-4, V3 workspace-3, V2 workspace-2, previous workspace-1) |
| Telegram tile dashboard (account dashboard) | Template schema (`Template`, `Layout`, `Input`, `DataSource`, `Tile`, `Filter`, `Action`) with built-ins and JSON validation. Distinct from any PA dashboard. | `internal/dashboard/template.go`, `schema.json`, `validate.go` |
| Template persistence | Table `dashboard_templates` keyed `(user_id, template_id)`; list/get/save/delete per `user_id`. | `internal/db/dashboard_templates.go` |
| Mini App linking | Routes `AppPath`, `BeginPath`, `CompletePath`, `CallbackPath`, `HandoffPath`, mounted only when PA is enabled; page CSP with `frame-ancestors` either `'none'` (browser pages) or Telegram Web (Mini App page), `no-store`, `no-referrer`; bodies capped at 8 KiB. | `internal/pa/linking/http.go` (`Mount`, `pageHeaders`, `maxBody`) |
| initData verification | `VerifyInitData(raw, botToken, now)`: raw string only, HMAC "WebAppData" scheme, duplicated key is malformed, `auth_date` max age 5 min, 30 s skew. | `internal/pa/linking/initdata.go` |
| Mini App launch | `output.Sender.SendWebApp` sends the single web_app button the PA bot is allowed. | `internal/pa/output/sender.go`, `doc.go` |
| Tool profiles | Named allowlists with per-tool argument rules (`Profile`, `Lookup`, `Names`); client-to-profile bindings. | `internal/toolprofile/toolprofile.go` |
| Events | Envelope build and relay (Valkey) for incoming Telegram events; not a per-principal dashboard feed. | `internal/events/envelope.go`, `relay.go`, `valkey.go` |
| PA jobs | Job, limits, budget and settle model; usage reports. | `internal/pa/jobs/jobs.go` |
| Deployed flags | Not verified: `services/labs/mctl-telegram/values.yaml` is a gitops file and was not readable from this repository clone. Marked `UNKNOWN`; the Phase B gate packet must cite a dated gitops revision. | n/a |

## 2. Template store and identity mapping (A13)

Reuse versus scoped adapter:

- The existing store is keyed by `user_id`, the Telegram account principal.
  The PA principal is a different identity (linked through
  `internal/pa/linking`). Reusing `dashboard_templates` directly would put PA
  dashboards in the Telegram account namespace and let the account dashboard
  tools see or overwrite them. Recommendation: a scoped adapter with its own
  table and key, never the same rows. A stable `instance_id` (owner-visible
  dashboard), an immutable `revision`, a `definition` (the tile JSON), and a
  `bundle` version (the UI resource URI) are four separate things; today
  `dashboard_templates` has no revision column and only `updated_at`.
- Static risks in the current save path (not reproduced): the save is an
  unconditional upsert (`ON CONFLICT ... DO UPDATE`), so two writers last-write
  win (lost update); the quota check is `COUNT(*)` before `INSERT` inside a
  default-isolation transaction, so concurrent creates at quota can both pass
  on Postgres.
- Proposed allowlist: read-only. The dashboard reads its own saved definition
  and connection metadata (server, state, scope names), and no connector
  write, no `list_dialogs`/`send_message`, no native chat history. No shared
  or cross-source dashboard, wallet or new gateway in this slice.
- Privacy, retention, revocation: dashboards store definitions and filters
  only, no tokens or message bodies. Deleting a PA link or disabling the
  principal must make reads, refreshes and reconnects fail closed and purge
  the instance rows within a stated retention window (proposed: 30 days,
  owner to confirm).

## 3. Concurrency and quota design (A14, design only, nothing run)

- Revision CAS: `UPDATE ... SET revision = revision + 1, body = $b WHERE
  instance_id = $i AND owner = $o AND revision = $expected`; zero rows means
  an explicit stale-conflict error. Bounded history of the last N revisions or
  immutable revision rows.
- Quota: enforce in the same statement or under a per-owner lock
  (`SELECT ... FOR UPDATE` on an owner row on Postgres; `BEGIN IMMEDIATE` on
  SQLite) so concurrent creates cannot exceed the limit.
- Filters: persisted filters validated against the definition schema and a
  closed operator set; refresh is deterministic, with no model call and no
  connector write.
- Test matrix to be written (NOT_RUN): two writers at one expected revision
  (one wins); concurrent creates at quota on SQLite and Postgres; cross
  principal and cross tenant denial; reload; stale grant; partial data.

## 4. Host, auth and event design (A15) and SDK matrix (task 2)

| Capability | Status | Basis |
| --- | --- | --- |
| Apps extension and `ui://` resources in this server | supported | `internal/mcp/server.go`, `internal/mcpui` |
| Resource subscribe in this server | not enabled | `WithResourceCapabilities(false, false)` |
| mcp-go v1.4.0 task-augmented `tools/call`, `tasks/get`, `tasks/result`, `notifications/tasks/status`, pluggable task store | UNKNOWN | SDK source not available in the authoring environment; must be read at the pinned version with file and line citations before any Phase B work |
| mcp-go resource subscribe over Streamable HTTP | UNKNOWN | same |
| SEP-1865 host bridge methods (current text) | UNKNOWN | not fetched; no network probes in Phase A |
| Telegram Mini App host and web host | design only | see below |

Decision recorded for task 2: the Tasks protocol path is NOT adopted by this
report because its support is UNKNOWN. The fallback is a persisted task row
read through an ordinary tool (`tasks` equivalent by polling) with a
per-instance cursor.

Host identity and session: exchange raw initData through the existing
`VerifyInitData` (same 5 minute window), record one session per initData
`hash` to refuse replay, mint a short-lived (10 minute) token with a dedicated
profile and no refresh token, and support revocation by principal disable.
OAuth callback substitution is refused by binding state to the minting
session. The iframe is sandboxed `allow-scripts` only, no `allow-same-origin`,
with a source- and method-filtered postMessage bridge, the token held in
closure memory, and CSP rules following `pageHeaders`
(`frame-ancestors https://web.telegram.org` for the Telegram entry, `'none'`
plus `X-Frame-Options: DENY` otherwise). The bundle URI is versioned (as in
`workspace.go`) so a cached old bundle cannot present a different definition
or widen the tool set.

Events: at-least-once delivery with unique event ids, a per-instance and
per-consumer cursor (an ack by one consumer cannot hide events from another),
bounded retention (proposed 100 rows or 24 h per principal), an explicit
resync signal when a cursor falls behind retention, client-side id dedup,
and fencing so a task finishing after its deadline or after interruption
(server restart reads as `failed: interrupted`) cannot overwrite a terminal
state. MCP protocol notifications versus polling must be distinguished in
evidence.

Proposed negative tests (NOT_RUN): wrong principal, tenant or instance;
expired or revoked session; stale cache; malformed or foreign-origin bridge
message; initData replay race; invalid cursor; widened tool call from an old
bundle.

## 5. Report items (task 12)

Architecture (text diagram):

```
Host (Telegram Mini App | web | MCP host)
  -> /apps/host page (sandboxed srcdoc iframe, postMessage bridge)
  -> session exchange (initData -> short token, one per hash)
  -> MCP tools (four read-only dashboard tools, principal from identity only)
  -> scoped store (instance, revision, tasks, events)
```

Threat model summary: forged initData (HMAC, window, replay record); token
theft from the iframe (closure memory, 10 min, no refresh); cross-principal
read (principal from identity only, byte-identical unknown and foreign
responses); clickjacking (frame-ancestors); stale bundle (versioned URI);
event leakage (per-principal scope and consumer cursors).

Compatibility matrix: Telegram iOS/Android/Desktop/Web, ordinary browser,
Claude and other MCP hosts are all `NOT_RUN`. Claude is owned by #650.

Dependencies: #650, #1486, #1497, .github#393/#416, #376/#396, #405/#407,
multi-replica event fan-out, mcp-go task and subscribe support (UNKNOWN).

Proposed order: (1) read SDK source and settle the Tasks question; (2) revised
estimate and Phase B gate packet; (3) owner GO; (4) flag-off schema and store
with CAS and quota tests; (5) tools and profile; (6) UI bundle; (7) host page;
(8) synthetic-fixture evidence, then separately approved real-host proof.
Cost estimate: not computed here; the SDK result (UNKNOWN) dominates it and
the estimate is deferred to the gate packet.

Recommendation: approve only the Phase A follow-up (SDK verification and gate
packet). Do not start Phase B until an independent review and explicit owner
GO. No production configuration, release or gitops change is implied.
