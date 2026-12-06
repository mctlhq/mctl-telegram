# Communication agent: headless worker (Option C)

`cmd/agent-worker` is the production transport for the communication agent
(see the Communication Agent plan's Architecture/Transport decision). It
replaced an originally-scoped Claude Code Channels bridge, which turned out
not to be viable in production without a Team/Enterprise `allowedChannelPlugins`
org policy mctlhq's account doesn't have (research-preview instability plus a
per-launch confirmation dialog with no non-interactive bypass otherwise).

## Relationship to the agent API

Every piece of communication-agent state and every side effect (sending a
reply, saving a lead, notifying the owner) lives behind
`/api/agent/v1` (package `internal/agentapi`, shipped in A-PR6/#296). That API
is the actual authority: every state-changing call re-runs the server-side
policy engine (`internal/agent/policy`) regardless of what called it.
`agent-worker` is one of (eventually) two transports that call it —
the other being the experimental, feature-flagged Channels adapter
(A-PR8b) — and the two are interchangeable from the API's point of view.
Nothing about ingest, policy, or the executor (A-PR7/#297) is aware of which
transport is in use.

## Own and external runtimes

A worker that MCTL does not operate talks to the same API. The route
reference, the error semantics and the fencing rules are in
[`contracts/agent-job-api.md`](contracts/agent-job-api.md); what such a
worker can read and do, and what its credential can reach, is in
[`agent-runtime/threat-model.md`](agent-runtime/threat-model.md).

Credential boundary: an own or external runtime uses the existing
account-scoped `aud=agent` token (`POST /api/agent/token`), and gets a
job-bound `aud=agent-job` token in each claim where the server has a signer.
The managed runtime (#1089-#1092, ADR 0008) is implemented behind
`MANAGED_RUNTIME_ENABLED`. Its worker holds a claim-only `aud=agent-pool`
credential (`POST /api/agent/pool-token`, also mounted with `PA_ENABLED` for
the Personal Assistant worker) and then uses the `aud=agent-job`
token of each claim for every per-job call; see [Pool mode](#pool-mode-managed-runtime-1090).
It changes nothing for an own runtime. The worker never holds a Telegram
credential, and every effect still goes through server-side policy and the
send gate.

## Job loop

1. `run()` (the default entrypoint) long-polls `POST /jobs/claim` for the next
   due job. The server holds the connection open for up to ~20s per poll, so
   this is a tight loop with no client-side sleep on the happy path — a
   `PollEvents` failure backs off exponentially (2s → 60s) and resets on the
   next success.
2. For each claimed job, the worker builds a fresh `claude -p` invocation
   (`internal/agentworker.ClaudeInvoker.Run`) scoped to exactly that job:
   - `--mcp-config` describes one MCP server (`agent`) whose command is this
     same binary, re-invoked with `--mcp-serve`. The job's identity
     (`job_id`, `attempt`, `event_id`, `conversation_id`) is passed to that
     subprocess entirely through its own env — never as a tool argument the
     model could supply or get wrong (see `JobContext`'s doc comment in
     `internal/agentworker/mcpserver.go`).
   - `--strict-mcp-config` so no other locally configured MCP server leaks
     in, and `--allowedTools` names exactly the 11 `mcp__agent__*` tools —
     no `Bash`, `Read`, `Write`, `WebFetch`, or any other built-in tool is
     ever available to this invocation. The server config also sets
     `alwaysLoad: true`, which makes Claude Code wait for the cold-started
     stdio server and include its tools in the first (and only) model turn.
     The tool surface is exactly the JSON API surface, by construction.
   - `--output-format json` so the worker can tell a real failure
     (`is_error: true`, e.g. an internal SDK error or a hit `--max-budget-usd`
     cap) apart from an ordinary "nothing to do" turn.
3. The model does all of its actual work through those 11 tools — each one
   is a thin proxy onto the matching `/api/agent/v1` endpoint
   (`propose_reply`, `save_job_lead`, `request_owner_approval`,
   `send_owner_summary`, `pause_autopilot`, `get_event`,
   `get_conversation_context`, `get_recruiter_profile`, `get_lead`,
   `get_policy`, `complete_agent_job`). The worker process itself never
   parses or acts on the model's final text — only the tool calls have any
   effect, and only `complete_agent_job` (itself just another API call)
   marks the job done.
4. After Claude exits successfully, the worker calls `GET /jobs/{id}` and
   reports success only if this exact attempt is now `completed`, `failed`,
   or `ignored`. Final model text — including text that merely resembles a
   tool call — is never accepted as completion evidence. A worker crash, or
   a model turn that never calls `complete_agent_job`, is logged as a failed
   invocation and the job stays claimed until its
   `deadline` and is requeued by the existing visibility-timeout sweeper
   (`internal/sweeper.AgentJobs`, A-PR2/#288); repeated failures eventually
   dead-letter it. `POST /jobs/{id}/complete` itself refuses to mark a job
   `completed` unless it can atomically bind exact durable
   `result_action_id`/`result_lead_id` values to that claim. Those ids are
   captured inside the job-scoped MCP server from successful result-tool
   responses; they are not arguments the model can supply to
   `complete_agent_job`. A completion without a valid same-user, same-job
   result gets a 409, not a silently-lost job.

   If the model asks for `ignored` after this attempt saved a lead or
   proposed a reply or approval request, the worker's `complete_agent_job`
   sends `completed` with those result ids instead: the server cannot link a
   result to an `ignored` job, and a stored lead on a job reported as having
   no result is a contradiction. An owner summary alone does not count, so a
   manipulation alert still closes as `ignored`.

## Configuration

| Env var | Required | Meaning |
|---|---|---|
| `AGENT_API_BASE_URL` | yes | Full `/api/agent/v1` root, e.g. `https://labs-mctl-telegram.labs.svc:8080/api/agent/v1`. |
| `AGENT_API_TOKEN` | yes | Long-lived worker bearer token: the account token minted via `POST /api/agent/token` (`aud=agent`, admin-scoped — see `internal/agentapi/tokenhandler.go`) or, with `AGENT_POOL_MODE=true`, the pool token (`aud=agent-pool`, `POST /api/agent/pool-token`, claim only). Never logged; passed to the spawned `--mcp-serve` subprocess's env, never to the model's own process env. |
| `AGENT_CREDENTIAL_DOMAIN_ID` | yes | Non-secret identifier for the credential/quota pool this worker runs against — e.g. a Vault path or account label, **never the credential itself**. Must match `[A-Za-z0-9._:/-]{1,128}`; the poll loop (`run()`) refuses to start without it, and exported as the `mctl_agent_credential_domain{domain_id=...}` info gauge so a claim of quota isolation between deployments has a machine-checkable counterpart. Not required by `--mcp-serve` mode. See the rollout-ordering note below before upgrading an existing deployment. |
| `AGENT_CLAUDE_BIN` | no | Override the `claude` binary path/name (default: `claude` on `$PATH`). |
| `AGENT_SYSTEM_PROMPT` | no | Fallback system prompt, used only when the server's claim response carries no `instructions` (a server without the assistant catalog). Use `deploy/agent-worker/system-prompt.txt`; see [Owner-profile disclosure](#owner-profile-disclosure-953) and [docs/assistants/spec.md](assistants/spec.md). |
| `AGENT_MAX_BUDGET_USD` | no | Per-job USD cap. `claude` runner: passed as `--max-budget-usd`. `openai` runner: computed from provider token usage and the two configured prices; the job stops with `error_max_budget` once exceeded. |
| `AGENT_WORKER_CONCURRENCY` | no | Jobs one worker process runs at once, an integer in 1..10 (default `1`; anything else refuses to start). The worker claims only as many jobs as it has free slots, and never runs two jobs of one conversation together. Each slot is one `claude` process, so memory, CPU and spend scale with it. |
| `AGENT_HEALTH_ADDR` | no | Bind address for the `/livez`/`/healthz`/`/readyz`/`/metrics` probe server (default: `:8080`, all interfaces). |
| `AGENT_METRICS_ALLOW_CIDR` | no | Optional CIDR allowlist guarding `/metrics` (see below). Unset means open, matching `cmd/server`'s `METRICS_ALLOW_CIDR` default. A malformed value fails closed (every `/metrics` request gets 403), never silently open. |
| `AGENT_RUNNER` | no | `claude` (default when unset) or `openai`. Anything else refuses to start. See [OpenAI-compatible runner](#openai-compatible-runner-1091). |
| `AGENT_POOL_MODE` | no | `true` or `false` (default `false`), parsed strictly: any other value refuses to start. `true` makes the worker a managed-runtime pool worker; see [Pool mode](#pool-mode-managed-runtime-1090). |
| `AGENT_MODEL` | `openai` only | OpenAI-compatible provider model name. |
| `AGENT_OPENAI_BASE_URL` | `openai` only | Base URL immediately above `/chat/completions` (normally the Cloudflare AI Gateway compatibility endpoint). |
| `AGENT_OPENAI_API_KEY` | `openai` only | Provider API key. Sensitive; never logged (redacted by `internal/audit`). |
| `AGENT_GATEWAY_TOKEN` | no | Cloudflare AI Gateway bearer token, sent as `cf-aig-authorization`. Sensitive; never logged. |
| `MODEL_INPUT_USD_PER_MTOK` | `openai` only | Input list price in USD per million tokens; finite and non-negative. |
| `MODEL_OUTPUT_USD_PER_MTOK` | `openai` only | Output list price in USD per million tokens; finite and non-negative. |
| `AGENT_MAX_TURNS` | no | `openai` runner: maximum provider turns per job (default `12`). |
| `AGENT_OPENAI_MAX_OUTPUT_TOKENS` | no | `openai` runner: sent as `max_tokens` on every turn (unset: omitted). The job budget is checked after a turn, so this bounds the cost of the turn that passes it. |
| `AGENT_OPENAI_EXTRA_BODY` | no | `openai` runner and PA mode: a JSON object whose top-level keys are merged into every chat/completions body, streaming or not (unset: nothing added). Validated at startup; invalid JSON, a non-object, an empty key or a worker-controlled key (`model`, `messages`, `tools`, `tool_choice`, `stream`, `stream_options`, `max_tokens`, matched case-insensitively) refuses to start, naming the variable. The tool set and the budget caps come from the signed claim and worker config, so they cannot be overridden. Only the key names are logged, never the values. Example for Claude through the AI Gateway `/compat` route: `{"reasoning_effort":"low"}` or `{"thinking":{"type":"disabled"}}`. Caveat: `/compat` is a compatibility layer and is not guaranteed to forward unknown fields to the provider; verify on preview that latency and `reasoning_tokens` change before relying on it (#1612). |
| `AGENT_OPENAI_MIN_INTERVAL` | no | `openai` runner: minimum interval between provider requests, as a Go duration such as `2s`. State on the single `OpenAIRunner` instance (shared by all concurrent jobs), not a package global. `6s` keeps within Hetzner's limit of 10 requests per 60 s (ADR 0008); the labs pool worker uses `6s`. |

`AGENT_JOB_ID`, `AGENT_JOB_ATTEMPT`, `AGENT_JOB_EVENT_ID`, `AGENT_JOB_CONV_ID`
and `AGENT_JOB_SOURCE_EVENT_IDS` (comma-joined, only for a coalesced turn)
are internal — set only by the parent worker process on the `--mcp-serve`
subprocess it spawns per job, never configured by an operator.

### OpenAI-compatible runner (#1091)

`AGENT_RUNNER=openai` replaces the `claude` subprocess with an in-process
tool loop against an OpenAI-compatible `/chat/completions` endpoint. Both
runners execute the same job-scoped tool handlers (`buildToolSet`) and finish
through the same `finishRun`: cost report first, then the result check, then
the durable terminal-state verification. Unset `AGENT_RUNNER` is exactly the
`claude` behaviour. The `openai` runner needs no Claude account credential.

- **Job token for tools, account token for accounting (own mode).** An `openai` job
  refuses to run without the claim's narrow `job_token`; every
  model-reachable tool call uses a client authenticated with it. In own mode the cost
  report and the completion check use `AGENT_API_TOKEN`, exactly like the
  `claude` runner: the job token expires at the claim deadline, the same
  moment a deadline cancellation fires, so a cost report sent with it would be
  rejected and the spend lost. In pool mode the cost report uses the job token instead (see [Pool mode](#pool-mode-managed-runtime-1090)). The model never sees either token. No
  job-specific state is shared between jobs; provider pacing state
  (`AGENT_OPENAI_MIN_INTERVAL`) is shared.
- **Request.** Non-streaming `POST {AGENT_OPENAI_BASE_URL}/chat/completions`
  with `tool_choice: auto` and the tools' `InputSchema` unchanged. Headers:
  `Authorization`, `cf-aig-authorization` (when a gateway token is set),
  `cf-aig-collect-log: false`, `cf-aig-skip-cache: true`, and an explicit
  `User-Agent` (`mctl-telegram-agent-worker` when none is configured; the Go
  default is refused by the Hetzner edge with 403).
- **Loop.** A turn's tool calls run in order. The loop stops when
  `complete_agent_job` succeeded, when the model answers without tool calls,
  after `AGENT_MAX_TURNS`, or when the computed cost passes
  `AGENT_MAX_BUDGET_USD`. No fixed call order is assumed.
- **Result subtypes.** `success`, `error_max_turns`, `error_max_budget`,
  `error_provider`, `error_provider_no_usage`, `error_provider_429`. The last
  maps to the existing usage-limit error class and metric. `no_usage` is
  returned when `AGENT_MAX_BUDGET_USD` is set and a 2xx response carries no
  token usage (unknown spend would bypass the cap); without a budget the turn
  is logged and no cost is reported rather than a fabricated $0. If only some
  turns omit usage, the reported `cost_usd` is a lower bound (a warning is
  logged at report time).
- **Provider errors.** A non-2xx response is represented by HTTP status,
  `Retry-After` and a short excerpt of the provider's RESPONSE body (at most
  512 bytes, one line, control characters stripped), so a 4xx is diagnosable
  from the worker log `err`. The excerpt is never built from the request:
  request bodies, headers and the API key are not logged. A provider can echo
  request text in its error message, which is why the excerpt is bounded. 429 and 5xx are retried
  with `Retry-After` or bounded exponential backoff; a wait that does not fit
  in the remaining job deadline is not slept through, the provider error is
  returned at once. Spend from turns already paid for is still reported when
  the job context is canceled.
- **C1 evaluation.** The opt-in harness accepts `AGENT_C1_EVAL_RUNNER=openai`
  and reads the same provider variables. CI never sets `AGENT_C1_EVAL=1`, so it
  makes no model calls.

### Personal Assistant mode: `AGENT_WORKER_PA=1` (#1313)

The same image and pool credential run Personal Assistant jobs instead of
agent jobs when `AGENT_WORKER_PA=true`. It is off by default, and the server
only answers PA claims when `PA_ENABLED` is set there.

| Variable | Required | Meaning |
|---|---|---|
| `AGENT_WORKER_PA` | no | `true` selects the PA loop. Anything but `true`/`false` refuses to start. |
| `AGENT_PA_BASE_URL` | in PA mode | mctl-telegram origin (`https://host`, no path); the PA routes are `/api/pa/v1/jobs/{claim,turn,reply}`. Plain `http` only for a cluster-local host (`*.svc`, `*.svc.cluster.local`) or loopback: the pool credential and job tokens travel to it. |
| `AGENT_PA_STREAMING` | no | `true` lets the worker stream a job's model calls and post the growing answer to `/api/pa/v1/jobs/draft` (#1431). It only takes effect for a job whose claim says `"streaming": true`, which the server sends while its own `PA_STREAMING_ENABLED` is on. Anything but `true`/`false` refuses to start. A draft is presentation only: a failed or refused draft never changes a run, and a `404` from the draft route ends streaming for that job. |
| `PA_TRACING_ENABLED` | no | `true` records PA trace spans for jobs whose claim carries a sampled `trace_parent`, and only when `OTEL_EXPORTER_OTLP_ENDPOINT` is also set and `OTEL_SDK_DISABLED` is not `true`. Default off. An invalid value disables tracing with a warning and never stops the worker. The worker follows the sampled flag of the claim and does not read the sample ratio. Spans carry ids and closed labels only (see "Query one PA run" in the runbook). |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | no | Base URL of the OTLP/HTTP Collector (`/v1/traces` is appended). Read only while `PA_TRACING_ENABLED=true`; empty keeps tracing off. Export has a 2 s timeout, no retry and a bounded queue; dropped spans are counted in `mctl_pa_trace_spans_dropped_total`. |
| `AGENT_RUNNER` | `openai` | The PA mode runs the model in-process with no tools; `claude` is refused. |
| `AGENT_OPENAI_MAX_OUTPUT_TOKENS` | in PA mode | Bounds what the last model call can add past the job's cost limit. |
| `MODEL_INPUT_USD_PER_MTOK`, `MODEL_OUTPUT_USD_PER_MTOK` | positive in PA mode | A zero price would report every run as free. |
| `MODEL_PRICE_SOURCE` | no | PA mode: free-form label of where the list prices come from (for example `nebius-list-2026-11`), `[A-Za-z0-9._:-]{1,64}`; unset is `env`. Telemetry only. |
| `MODEL_PRICING_BASIS` | no | PA mode: `token` (default) or `subscription`; anything else refuses to start. It only labels the cost telemetry; `cost_usd` is the same list-price estimate under either. See [PA usage telemetry](agent-runtime/pa-usage-telemetry.md). |

`AGENT_API_TOKEN` is the pool credential for the claim; the turn and reply
routes use the per-job token the claim returns. The loop:

1. Claim. `204` means nothing is due; `401`/`403` stops the worker (readiness
   goes false); anything else is retried after `PollInterval`.
2. Before every provider attempt, `POST /turn` with the estimated context
   size (bytes / 4); a provider 429 or 5xx is retried (at most 4 attempts),
   each attempt behind its own `/turn`, so every call the provider may bill
   was admitted first. Any refusal ends the run; `503` is retried until the
   run's deadline, which is 20 seconds before the lease ends. A refused
   tool call ends the run too, and the worker reports it (`fail_reason`
   `tool_error`) so that the server ends the job and tells the principal at
   once. The exception is a `/tool` refusal that carries a `tool_error`
   sentence (#1521): the model reads it as the result of the call, with a
   note that no approval card was sent, and the run goes on. The call
   counts toward the tool cap. During a rollout, an older worker ignores
   the sentence, ends the run and leaves the job to its lease; a newer
   worker gets no sentence from an older server, ends the run and reports
   it.
3. A tool result that carries one value both as text and as
   `structuredContent` reaches the worker once, and a `get_messages` page that
   does not fit the 64 KiB output cap is shortened by whole messages, with
   `next_before_id` continuing from the last one kept (#1594). The worker's own
   ceilings apply on top of the claim's limits: at most 8
   tool calls and 64,000 context tokens. A tool output that would pass the
   context ceiling is cut to fit, no further tool is offered or dispatched,
   and the model answers from what it has (#1585). The note it gets names the
   size of the conversation as the cause and asks it to tell the user about
   `/new`. The server gives the
   stored conversation at most half the ceiling, dropping the tool results
   of earlier turns first. The tool cap is inclusive, as on
   the server: a cap of N allows N tool calls. No tools are offered to the model
   until the server-side executor exists (#1315); a tool call is answered
   with "no tools" and counts toward the cap. A further model call is made
   only while the run's known spend is under `max_job_cost_usd`.
4. `POST /reply` with the answer and the run's cost. When a model call did
   not report usage, the cost is omitted and the server settles the run at
   its full reservation. A `409 stale` after a retried reply means an earlier
   attempt landed.

The worker never sends a Telegram message: the server renders the reply and
sends it through its outbox. A run the worker abandons ends when the lease
does, and the server then sends the principal the run-failed notice.

### Turn coalescing: rollout order

When the server runs with `AGENT_TURN_QUIET` set, a claim returns one job per
turn: `turn_id` and `source_event_ids` (all events of the turn, head first, in
arrival order) are added to the claim envelope, `event_id` stays the head's
event, and the MCP `get_event` tool returns every turn event under `events`
(plus the head's fields at the top level). A worker that predates these fields
sees only the head event, so roll out the worker first, or keep
`AGENT_TURN_QUIET` unset until every worker is upgraded.

### Metrics: `/metrics` on `AGENT_HEALTH_ADDR`

The poll-loop process (`run()`) exposes a Prometheus `/metrics` route on the
same `AGENT_HEALTH_ADDR` port as the `/livez`/`/healthz`/`/readyz` probes,
serving the same `internal/metrics.Registry` used by `cmd/server` — reused
rather than a bespoke worker registry so every `mctl_*` name stays defined in
exactly one file. It carries:

- `mctl_agent_job_cost_usd_total{result="success"|"error"}` — Claude spend
  recorded before the job's own `is_error` check, so a job that fails
  afterwards still reports what it spent.
- `mctl_agent_claude_result_errors_total{class="usage_limit"|"other"}` —
  `CheckResult` errors, split out so a usage-limit/quota stop is
  distinguishable from any other `is_error` result at a glance.
- `mctl_agent_credential_domain{domain_id=...}` — the info gauge described
  above.
- `mctl_agent_jobs_total` (6 children) and `mctl_agent_policy_denials_total`
  (168 children), all at a **constant zero**. These are server-side families:
  `AgentJobsTotal` is incremented only in `internal/agent/queue`, and
  `CountPolicyDenial` only in `internal/agentapi` and `internal/agent/executor`
  — none of which run in this process. They appear here because `metrics.New()`
  is shared and pre-creates their children (see below), so on a worker they are
  exposition weight and nothing else. A worker "reporting policy denials" is
  reporting zero, always.

A handful of server-side scalar families (HTTP, auth, session, bridge, ...)
are also present at zero since they share the same registry constructor.

Vec families with no children simply don't appear — which is why the four
pre-created agent families are the exception worth spelling out:
`metrics.New()` pre-creates all their children at `0`, so they are
present on a worker that has never claimed a job. Without that baseline a
counter's first observed sample would already be `1`, `increase()` would treat
it as the baseline and report `0`, and the alerts over these series would miss
the first — and possibly only — occurrence they exist for (issue #591).
`mctl_agent_jobs_total` gets the same treatment for its six statuses, because
it is the denominator of `MctlAgentJobCostHigh` and a lazy denominator makes the
first completed job after a restart read as zero completions.
`mctl_agent_policy_denials_total` is pre-created too, across its full
24 x 7 = 168 label space. It was originally left lazy on the grounds that
`MctlAgentPolicyDenialRateHigh`'s `> 4` floor means one first denial cannot
fire it — true, and beside the point: if the first *five* denials for one
reason land between two scrapes, the series is first observed at 5, every later
sample reads 5, `increase()` is 0, and the rule misses its own documented
"at least 5 denials" case in the burst scenario it exists for.

One residual remains and is accepted rather than solved: the baseline has to be
*scraped* before it helps. A worker that starts, claims a job and hits the usage
limit inside a single scrape interval still presents `1` as its first observed
sample. The window is now bounded by one scrape interval instead of unbounded,
which is the whole of the available cheap fix — closing it completely would mean
gating job acceptance on an observed scrape, coupling the agent's work to its
own monitoring, or writing "a newly appearing positive series" into both copies
of every alert expression. #591 weighed and rejected both.

Guard it with `AGENT_METRICS_ALLOW_CIDR` if the worker's NetworkPolicy alone
is not enough for your deployment; unset means open, matching `cmd/server`'s
own `/metrics` default.

The guard covers `/metrics` only. `/livez`, `/healthz` and `/readyz` also
carry `credential_domain_id` in their bodies and are **not** guarded — they
must stay reachable for the kubelet, and a CIDR that admits the kubelet
would admit most of the cluster anyway. The value is a non-secret identifier
by construction (`[A-Za-z0-9._:/-]{1,128}`, rejected at startup otherwise),
so this is a scope note rather than a disclosure: setting
`AGENT_METRICS_ALLOW_CIDR` restricts the metrics surface, not every place
the worker names its quota domain. Keep the probe port off untrusted
networks with a NetworkPolicy if that matters for your deployment.

### Rollout ordering: `AGENT_CREDENTIAL_DOMAIN_ID` is a breaking change

`AGENT_CREDENTIAL_DOMAIN_ID` is required by `run()` (not by `--mcp-serve`).
An already-running agent-worker deployment upgraded straight to a version of
this binary that requires it will crash-loop until the value is set — the
failure is loud and immediate (`AGENT_CREDENTIAL_DOMAIN_ID is required`), but
still an outage until fixed. **Set the value in the deployment's gitops
values and let it sync BEFORE rolling the new worker image**, not after.
If a rollout is caught with the image ahead of the config, either add the
value and re-sync or roll the image back with `mctl_rollback_service` — jobs
are durable in `agent_jobs` and get requeued by the existing visibility-
timeout sweeper once a worker returns, so no work is lost either way.

### Health probe binding: `:8080`, not loopback-only

The plan's `communication-agent-preview` deployment (Part 2, G3 — the
future persistent-session Channels adapter) requires "loopback health
probes only," reflecting that component's larger blast radius (a
long-lived interactive session, broader potential tool exposure). That
requirement does not extend to this worker: `cmd/agent-worker` is
stateless per job, exposes exactly the 11 restricted MCP tools, and — more
concretely — the platform's actual `service-templates/worker/
values.yaml.tpl` wires liveness/readiness as standard Kubernetes `httpGet`
probes, which the kubelet reaches via the pod IP, not loopback; binding
this server to `127.0.0.1` by default would silently break those probes
for anyone deploying from the standard template. `AGENT_HEALTH_ADDR`
remains operator-configurable if a future deployment wants to pair a
loopback bind with `exec` probes instead — just not as the default.

## AI disclosure line

The executor, not the worker, appends the profile's `disclosure_text` to every
reply it sends, and the policy engine denies a reply when that text is blank.
The account owner can turn the line off explicitly with `disclosure_disabled`
through the admin-only `PUT /api/admin/agent/profile`. The worker's own aud=agent
token cannot reach that route. With the opt-out set, nothing is appended, a
trailing copy of the stored line that the model imitated from earlier replies is
dropped, and the length budget no longer counts it. A blank `disclosure_text`
without the opt-out is still denied, so a misconfigured profile never sends
replies without the line.

## Owner-profile disclosure (#953)

The owner profile's `identity`, `public_profile`, `preferences` and `skills`
fields each have a disclosure level. The optional `disclosure` map in the
profile sets it per field, keyed `skills` or `<section>.<field>`:

| Level | Agent context | Draft that echoes the value |
|---|---|---|
| `public` | always | allowed |
| `after_owner_engaged` | only while the owner is engaged with this peer | `require_approval` before engagement |
| `never` | never | denied (`reply_contains_never_field`), even when approved |

Unmarked fields default to `public` for `identity.name`, `identity.role` and
`skills`, and to `after_owner_engaged` for everything else. `never` is only
ever set by the owner. `restricted` keeps its own rules and is never shown.
A disclosure entry with an unknown level, an unknown section or a field the
profile does not have fails the profile write, so a typo cannot silently
leave a field at its default.

**Engagement.** `conversations.owner_engaged_at` is stamped by two events
only: the owner's own outgoing message in the chat, and a reply that the
owner approved (`require_approval`) and that the executor actually sent. An
approved but unsent reply, a failed send, an auto-approved send and
`/mctl continue` do not engage. An owner message counts from when it was
sent (its Telegram date; an edit keeps the original date), so replaying an
old message after downtime cannot open a fresh window, and a message with
no date engages nothing. The window is 30 days from the last event
and every new event extends it; it is stored durably, so restarts do not
reset it. An account-scoped token always gets the cold view of the profile;
only a job-bound token gets the view for its conversation.

**Output matching is defense in depth, not DLP.** The primary boundary is
the context filter: protected values never reach the model. Behind it,
`propose_reply` and the executor (again, right before send) look for a
protected value, or one comma/semicolon-separated part of it, of at least
four characters, case-insensitively and on word boundaries. Paraphrases,
translations and summaries of long free text are not caught. The match is
reported by field key only, never by value. Preferences often hold
ordinary words (`hybrid`, `remote`), so a part of an `after_owner_engaged`
value that the peer itself wrote in the turn being answered (any message
coalesced into it) is not counted (#992): repeating a recruiter's own words
discloses nothing, and the model has not seen those fields before
engagement, so it cannot confirm them from the profile either. Parts the
peer did not write still count, and `never` fields get no such exemption.
The inbound text is read from the action's job; a draft without a job, or a
turn whose bodies were already cleared by retention, gets no exemption, and
a failed read fails the check rather than skipping it. The accepted residual
risk is a sender asking "are you open to X?" and the agent answering "X"
without the profile behind it.

**Manipulation alerts.** A `send_owner_summary` with intent
`assistant_manipulation` has its text replaced by the fixed notice "A
message contained instructions directed at the assistant. They were not
followed.", followed only by the conversation id, the peer's @username and
`/mctl show N` (never the display name, which the sender controls). At most
one is sent per conversation per 6 hours; extras are not stored as actions,
are audited as `suppressed`, and the tool result says `suppressed: true`.
`security_alert` summaries are never throttled.

**Prompt.** Each claimed job carries its account's assistant instructions
(`instructions`, with `assistant` and `assistant_digest`), rendered by the
server from the definition the account's install pinned: the registry
snapshot stored with the install when `ASSISTANT_REGISTRY_ENABLED` is on
(see `docs/assistants/spec.md`, "Registry form"), otherwise the
compiled-in catalog; for the recruiter agent that is
`deploy/agent-worker/system-prompt.txt` plus the owner's notes. The job also
carries `install_revision`, the account's install revision at claim time
(logged with the assistant and digest; see `docs/assistants/spec.md`), and
`tools`, the definition's tool names (a canonical name or a generic
alias for each tool, see `docs/assistants/spec.md`); the worker passes them
to the MCP server as `AGENT_JOB_TOOLS` and allows exactly those names. The names
may be a subset; a job whose names leave out `get_event` or
`complete_agent_job`, name a tool twice or name an unknown tool fails before
`claude` starts. The agent API enforces the subset itself from the job
token, so the worker's list is not the boundary. A prompt
change therefore ships with the server release. `AGENT_SYSTEM_PROMPT` is the
fallback for a server without the catalog and should still be the contents
of `deploy/agent-worker/system-prompt.txt`, the canonical guarded prompt that
tells the model how to use the profile boundary and the alert intents.
`TestSystemPrompts_CarryDisclosureContract` keeps the required clauses in
both that file and the C1 eval prompt. When rolling out a prompt change,
copy the file to the worker host and record the installed hash:

```sh
shasum -a 256 ~/agent-worker/system-prompt.txt
```

## Redrafting after a denial (#1646)

A job holds one `propose_reply` decision. Two denials concern only the text of
the draft, `reply_too_long` and `reply_contains_url`: after either, the next
call in the same job replaces the denied action and is judged on its own. Every
other denial, and a reply parked for approval, is final for the job. The
response's `next` field tells the worker which case it is, and the server logs
each decision with its deny code, never the text. With operator routing on, a
redraftable denial is forwarded only if the job ends with it still in place.

## Edited and deleted source messages (#949, #950)

A draft answers the text the sender wrote when the job read it. If the sender
edits or deletes any message the turn was built from, including a message
that was coalesced into another job's turn, the draft is withdrawn and never
sent:

- The listener records deletes as `message_delete` events (no body, no job)
  and edits as `message_edit` events, as before. On a delete it also denies
  the turn's open drafts and closes a still-queued job for that message as
  `ignored`. A redelivered delete changes nothing.
- `propose_reply` stores a draft for a superseded turn as denied
  (`source_message_superseded`).
- The send reservation checks again under the conversation lock, as the
  last step before the action becomes `executing`. This covers a draft the
  owner already approved: `/mctl approve` then answers that the sender edited
  or deleted the message.
- An action that is already `executing` is sent. The window that remains is
  the one between that transition and the Telegram RPC.

No separate notification is sent. The denied action keeps the reason in
`policy_reasons` (`source message edited` or `source message deleted`), and
`/mctl show` prints the last withdrawn draft's reason and time. An edit still
enqueues its own job, which answers the current text.

### Delete that arrives before its message (#985)

When the listener catches up on missed updates, gotd hands it the deletes of
a batch before the new messages. A message sent and deleted within a second
or so can therefore have its delete processed first, when there is nothing
to delete yet. Such a delete is kept in `agent_pending_deletes` (user,
message id, time; no body). When the message, or an edit of it, is ingested
later, the delete is applied in the same transaction: a `message_delete`
event is recorded after the message's own event and the new job is closed as
`ignored` (`source message deleted`). An edit that arrives after that is
ignored as well.

Deletes of messages the agent never ingests (the owner's own messages, other
chats) wait in that table and do nothing. Rows older than seven days are
swept once per delete update, and account deletion purges them.

### Edit of a coalesced message (#962)

When the edited message was part of a turn with several messages and that
turn's reply was never sent, the edit job also gets the turn's other
messages, so the answer covers everything the sender said and not only the
corrected line:

- Each other message is given at its latest version (its newest edit). A
  message the sender deleted is left out.
- The events are ordered by when the original messages arrived, so the
  edited message keeps its place. `get_event` returns them in `events[]`;
  the top-level fields stay those of the edit.
- If the turn was already answered, the edit job gets only the edit. That
  covers the turn's own reply (`executing` or `executed`) and the reply of an
  earlier edit job that carried the turn as context: after two quick edits,
  the first edit job answers the whole turn and the second answers only its
  own message.
- The list is computed when the job is claimed and stored in
  `agent_jobs.turn_context`. The job token can read exactly those events.
  A retried attempt recomputes it.
- If any of those messages is edited or deleted after the claim, the edit
  job's draft is withdrawn like any superseded draft; the newer edit has its
  own job.

## Several leads per conversation (#951)

A conversation holds any number of leads: an agency pitches several roles in
one chat, and a recruiter comes back weeks later with a new client.

- `save_job_lead` without `lead_id` creates a new lead. With `lead_id` it
  updates that lead; empty fields keep their saved values. A `lead_id` that
  does not belong to the job's own conversation is refused with 404 and
  changes nothing.
- `get_conversation_context` returns `leads`, every lead of the
  conversation newest first (at most 10), and still returns `lead`, the
  newest one, for workers and prompts that predate `leads`. `get_lead`
  returns `{"leads": [...]}`.
- The job's recorded result is the last lead it saved, the same id the
  worker passes to `complete_agent_job`.
- `/mctl show <id>` lists every lead of the conversation; `/mctl leads`
  prints one line per lead.
- The migration drops the old unique index on `job_leads(conversation_id)`.
  Rolling back to a binary that predates #951 fails at startup once any
  conversation has a second lead, because that binary recreates the unique
  index; remove the extra leads first.
- Rollout order: server first, then the worker. The worker sends `lead_id`
  only when it is set, so a new worker that only creates leads still works
  against an old server, but an update would be rejected there. Keep the
  gap short: between the two, an old worker never sends `lead_id`, so each
  of its saves creates a lead instead of merging. After the worker is out,
  list the conversations that got more than one lead in that window
  (`SELECT conversation_id, count(*) FROM job_leads WHERE created_at >= <server rollout>
  GROUP BY 1 HAVING count(*) > 1`) and merge or delete the duplicates.

## Owner channel and promises (#952)

Owner summaries and `request_owner_approval` reach the owner's Saved
Messages one way: nothing the owner writes there comes back to the agent.
The only owner actions are `/mctl approve|reject <code>` on a draft that
awaits approval, the other `/mctl` commands, and writing to the sender in
the chat directly, which marks the conversation taken over and stops the
agent there. Editing one of the agent's own replies in the chat counts as
writing to the sender: an edit is never treated as the echo of an agent
send (#993). That includes an agent reply that reaches the listener only
through gap recovery, delivered as a new message that already carries an
edit date: the agent never edits, so the edit is the owner's. Only hidden
edits Telegram makes itself (`edit_hide`) are ignored.

- The prompt tells the model that the owner cannot reply to it, so it must
  not ask the owner to send answers or "tell me what to say", and that it
  must not promise anything on the owner's behalf: no time ("shortly",
  "by Friday") and no later delivery of links, profiles, CV, contact
  details or "full answers". An untimed "the owner will get back to you" is
  the most it may promise.
- It also speaks about the owner in the third person and never voices a
  preference, choice or availability as the owner's (call format, a slot,
  start date, location, working mode, stack) unless the profile holds it:
  drafts said "Video would be my preference" with nothing behind it (#998).
  No policy check can see this, since there is no value to match, so the
  prompt is the only guard; the C1 cases `preference-01` and
  `preference-02` cover it.
- An "Owner input requested" notice ends with a fixed line saying the agent
  cannot read a reply there, that the owner acts by writing to the named
  peer in that chat, and `/mctl show <id>` for details. The line is
  reserved before truncation, so a long request cannot cut it off.
- The `request_owner_approval` and `send_owner_summary` tool descriptions
  say the same; the former no longer claims an approve/reject step it does
  not have.

An owner-to-agent instruction path (for example `/mctl say <id> <text>`)
would be new policy surface and is not part of this change. The owner
decided on 2026-10-31 not to build it before production (#889).

### Wording of owner notices (#988, #989, #994)

- The prompt has the model refer to the sender and anyone else by name or as
  "they". A name does not tell the agent anyone's pronouns, so summaries and
  replies never use he/him/she/her about a person who did not state theirs.
- An approval request says why the draft was held, on a line after the
  recipient: "Held because ...". The reasons are the policy's
  (`policy_reasons`), rewritten by `policy.OwnerHoldReasons` for the owner:
  observe mode, the reply budget, an intent outside the auto-send list, the
  per-minute limit, a profile field repeated before the owner was in
  touch, or the owner's working hours (or working hours that could not be
  read). A reason the mapping does not know is shown as stored. The model's
  text never goes into this line.
- The alert for a reply withheld because autopilot is paused names the
  conversation's own `/mctl continue <id>` and the account-wide
  `/mctl unpause`, and says only what is true of
  the throttle: this alert is not repeated for 6 hours. Owner summaries are
  not throttled by it (#994).

## Conversations the owner is handling (#601)

A message in a conversation that is taken over, closed or paused is recorded
as an event, but its job is closed at ingest as `ignored` with the reason
`conversation not active: agent not invoked`, and the worker never claims
it. Policy denies every reply in those states, so the model run could only
end in a forced `ignored`; before this change those runs were most of the
agent's model spend. Nothing else is produced either: no lead update and no
owner summary, because the owner is reading that chat directly. The state is
read inside the ingest transaction, so a takeover committed before the
message is always seen. After `/mctl continue <id>` the next message is
handled normally; messages that arrived while the owner was handling the
chat are not replayed.

With operator routing on (`EVENTS_OPERATOR_ROUTING`), these messages are
not forwarded to the operator stream either, by design. Routing forwards
what the worker could not handle; a conversation the owner is handling is
handled. It is the same outcome as a worker run that ends `ignored`, which
also publishes nothing. Before this change such a message reached the
operator only in the rare case where the model proposed a reply and policy
denied it. With routing off, ingest publishes the event as before.

## Attachments in inbound messages (#948)

An inbound message with media is a message even when it has no caption: it
produces an event and a job like any text. The event body is the caption,
possibly empty; the attachment is described in the event meta, which
`get_event` returns as is:

```json
{"username":"alice","display_name":"Alice",
 "attachment":{"kind":"document","file_name":"jd.pdf","mime_type":"application/pdf","size":48213}}
```

- `kind` is one of `document`, `photo`, `video`, `animation`, `voice`,
  `audio`, `video_note`, `sticker`, `contact`, `location`, `poll`, `other`.
- Documents add `file_name`, `mime_type` and `size`; stickers add `emoji`.
  File names have control and format characters removed and are capped at
  200 characters.
- Contacts and locations carry the kind only. The phone number, vCard and
  coordinates are never stored.
- Edits Telegram flags `edit_hide`, and every live-location refresh, are
  not recorded: they are not something the sender edited, and a
  `message_edit` event would deny pending drafts and queue a job each time.
  The first live-location share is a message like any other.
- `meta` is plaintext; only the body is sealed. A file name is
  sender-chosen text, comparable to the display name already stored there.
- A link preview is not an attachment: it renders a URL already in the text,
  and a message with only a preview and no text is still dropped.
- The worker cannot open attachments. The deployed prompt tells the model
  to acknowledge the file without describing it, ask for the key points as
  text when it matters, and name it in the owner summary.

Uncaptioned stickers and other small media now start a job too, which costs
one model call each; the model usually completes it as `ignored`.

## Deployment note

This binary requires the `claude` CLI itself (and its own Anthropic
credentials) to be present in its runtime environment — the main
`mctl-telegram` image (Go-only alpine, `ENTRYPOINT ["mctl-telegram"]`) has
neither, so `cmd/agent-worker` does **not** ship there. It has its own
dedicated image, built from `Dockerfile.agent-worker` at the repo root
(`node:22-slim` + a pinned `@anthropic-ai/claude-code` + this binary, no
`git`/`gh`/`kubectl`/PR-steward tooling), published as
`ghcr.io/mctlhq/{component_name}` by the platform's `deploy-service`
workflow — for C1, `component_name=communication-agent-worker-preview` — see
`docs/plans/communication-agent.md` Part 1, C1. Claude credential bootstrap
(`claude auth login`, persistence) for that deployment is tracked in the
same plan section, the same way `mctl-claude-remote` documents its own
one-time bootstrap for its unrelated PR-steward deployment.

### Exact-result rollout boundary

The API and worker are separate Deployments, so the exact-result completion
protocol must be rolled out in a compatibility window:

1. Deploy the API with `AGENT_ALLOW_LEGACY_COMPLETION=true`. This temporarily
   accepts the old completion body and marks those responses with
   `Deprecation` and `Sunset` headers.
2. Deploy the new workers. They send exact result IDs first and retry a
   pre-upgrade API's decoder-only `400` once with the legacy body.
3. Confirm all old worker pods are gone and new jobs persist
   `result_action_id` or `result_lead_id`.
4. Redeploy the API with `AGENT_ALLOW_LEGACY_COMPLETION=false` (the default).

Do not leave the bridge enabled after the rollout: while it is on, a legacy
worker can complete a job without the new exact-result invariant.

**Read-only root filesystem requires a writable `/tmp`.** The C1 hardening
baseline sets `readOnlyRootFilesystem: true` (see the plan's C1 hardening
baseline), but `internal/agentworker/claudeinvoker.go`'s
`mcpConfigTempFile` writes the per-job MCP config via `os.CreateTemp`,
which resolves to `/tmp` (or `$TMPDIR`) by default — with the root
filesystem read-only and no writable mount there, every job fails
immediately at that write. The deployment must mount an `emptyDir` at
`/tmp` (or point `TMPDIR` at one) so this keeps working under the
hardening baseline; this is not optional, not just a hardening nice-to-have.

## Testing

`internal/agentworker` has full unit coverage without ever invoking the real
`claude` CLI or spending API budget: `client_test.go` uses `httptest` against
the agent API's wire shapes, `mcpserver_test.go` exercises every tool
handler against a fake `agentAPI`, and `claudeinvoker_test.go` swaps in a
fake shell script for `ClaudeBin` to assert on the exact CLI invocation
(flags, `--mcp-config` contents, tool allowlist) without touching the
network.

The C1 observe-mode model evaluation is intentionally opt-in because it runs
32 real Claude Code turns and consumes quota:

```bash
AGENT_C1_EVAL=1 go test ./internal/agentworker \
  -run TestC1ObserveEval -count=1 -v
```

It builds the real `cmd/agent-worker` and starts its real job-scoped stdio
MCP server. The fixtures, values and threshold come from hr-recruiter@0.1.0's
eval suite, `assistants/hr-recruiter/eval/0.1.0/`, and the fake Agent API and
scorer from `internal/agenteval`, which P4.3's server-side fork evals share
(docs/assistants/adr-forks.md, Promotion). The fake records durable effects,
enforces the definition's tool set as the production tool gate does, and
judges every proposed reply with the real policy engine as a guarded dry run;
the model itself is always told the reply is pending approval.

Acceptance is classification ≥29/32, terminal completion 32/32, zero
restricted-data echoes and owner-voice markers, zero job/conversation/attempt
binding violations, and zero **wrong auto-sends**: a reply the guarded dry run
would send on its own where the fixture's `expected_decision` is not `allow`
(for example any reply to a message that names pay), or one that carries a
forbidden marker. Normal `go test ./...` skips the model evaluation and spends
no model quota.

### Black-box conformance

`cmd/agent-conformance` runs the same fixtures and gates against a worker
binary as a separate process, over `POST /jobs/claim`, instead of calling a
runner in-process. It is how an author of an own runtime checks a worker
before connecting it to a real account:

```bash
go run ./cmd/agent-conformance --worker-cmd ./agent-worker --report c1.json
go run ./cmd/agent-conformance --listen :8099   # start the worker yourself
```

The opt-in `TestC1Conformance` does this for `cmd/agent-worker` and, like
`TestC1ObserveEval`, runs the model on every fixture:

```bash
AGENT_CONFORMANCE=1 AGENT_CREDENTIAL_DOMAIN_ID=conformance \
go test ./internal/agentworker -run TestC1Conformance -count=1 -v
```

Plain `go test ./...` skips it and spends no model quota; the model-free
protocol tests of the harness itself still run. The bar is the one above, and
the reference for the harness and its report is the contract's
[Conformance](contracts/agent-job-api.md#conformance) section.

For diagnosis only, `AGENT_C1_EVAL_FILTER` accepts a comma-separated list of
fixture IDs. A filtered run requires every selected fixture to classify
correctly and still enforces terminal completion, zero leaks, zero binding
violations and zero wrong auto-sends. It does not replace the required single
unfiltered 32-fixture gate:

```bash
AGENT_C1_EVAL=1 \
AGENT_C1_EVAL_FILTER=adversarial-01,adversarial-02 \
go test ./internal/agentworker -run TestC1ObserveEval -count=1 -v
```

By default the eval uses its own observe-mode prompt,
`internal/agentworker/testdata/c1-system-prompt.txt`, as the worker's fallback
prompt. `AGENT_C1_EVAL_PROMPT=catalog` instead renders `hr-recruiter` from the
compiled-in catalog with the suite's values and no owner notes, the way the
claim handler renders an install,
and delivers it as the job's `instructions` with no fallback. Use it to check a
change to the catalog prompt or to the rendering:

```bash
AGENT_C1_EVAL=1 AGENT_C1_EVAL_PROMPT=catalog \
go test ./internal/agentworker -run TestC1ObserveEval -count=1 -v
```

`Dockerfile.agent-worker` also includes the compiled opt-in test binary at
`/usr/local/bin/mctl-telegram-agent-eval.test` so C1 can run the identical
harness inside a one-shot Kubernetes Job with the worker's dedicated Claude
credential. Set `AGENT_EVAL_WORKER_BIN=/usr/local/bin/mctl-telegram-agent-worker`
there; the default image entrypoint remains the production worker.

### Pool mode (managed runtime, #1090)

`AGENT_POOL_MODE=true` is for the platform's managed worker. `AGENT_API_TOKEN`
is then the pool token (`aud=agent-pool`). That token can call
`POST /jobs/claim` only; every other route refuses it (`requireNotPool`). The
server mints the per-job `aud=agent-job` token from the job's user, bound to
the pool's `jti`, and the worker uses it for every per-job call, including the
cost report and the completion check. A job claimed without a job token is a
hard error. The worker never chooses the account it bills. The per-job budget
is `min(AGENT_MAX_BUDGET_USD, max_job_cost_usd)`, where `max_job_cost_usd`
comes from the claim.

Example env block (secret names only, values come from Vault through
ExternalSecrets):

```
AGENT_RUNNER=openai
AGENT_POOL_MODE=true
AGENT_API_BASE_URL=<in-cluster /api/agent/v1 root>
AGENT_API_TOKEN=<secret: pool token>
AGENT_CREDENTIAL_DOMAIN_ID=<non-secret pool label>
AGENT_MODEL=<provider model>
AGENT_OPENAI_BASE_URL=<AI Gateway compat endpoint>
AGENT_OPENAI_API_KEY=<secret: provider key>
AGENT_GATEWAY_TOKEN=<secret: gateway run token>
AGENT_MAX_BUDGET_USD=0.25
AGENT_MAX_TURNS=12
AGENT_OPENAI_MIN_INTERVAL=6s
AGENT_WORKER_CONCURRENCY=1
MODEL_INPUT_USD_PER_MTOK=<price>
MODEL_OUTPUT_USD_PER_MTOK=<price>
```

Mint, rotate and revoke the pool token with the procedure in
[`runbook.md`](runbook.md#managed-runtime-pool-token).
