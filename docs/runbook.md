# mctl-telegram Operational Runbook

This runbook covers the Beta-tier alert playbooks for mctl-telegram. Each
section maps to one or more alert rules. The deployed rules live in
`mctl-gitops` under
`platform-gitops/infra-components/observability/vm-rules/`; the ones that are
still only a reference are in `deploy/alerts/mctl-telegram.rules.yaml`, whose
header says which is which.

Canary incidents are out of scope here; see
[docs/runbooks/canary.md](runbooks/canary.md).

To admit a new agent platform, see
[docs/runbooks/admitting-an-agent-platform.md](runbooks/admitting-an-agent-platform.md).

This runbook is alert-driven — it is organized by Prometheus alert rule, for
on-call response. For the client-facing error families a client or LLM agent
actually hits (the exact string a tool or the OAuth flow returned, and what
to do about it), see [docs/troubleshooting.md](troubleshooting.md) instead.

---

## Table of contents

- [Troubleshooting: error families clients actually hit](troubleshooting.md)
- [MctlTelegramNearCapacity — session pool near capacity](#mctltelegramnearcapacity)
- [MctlTelegramFloodWaitSpike — Telegram flood-wait rate spike](#mctltelegramfloodwaitspike)
- [MctlTelegramOAuthPendingStuck — OAuth pending authorizations stuck](#mctltelegramoauthpendingstuck)
- [Rejected dynamic client registrations (issue-668)](#oauthclientregistrations)
- [Connect first-call funnel (issue #960)](#connectfirstcall)
- [OAuth refresh re-authorization after scope changes](#oauth-refresh-reauthorization)
- [Lookup-admin tier and TG_LOGIN_LOOKUP_ADMINS](#lookup-admin-tier-and-tg_login_lookup_admins)
- [Client tool profiles and MCP_CLIENT_PROFILES](#client-tool-profiles)
- [JwtFailures — authentication failure spike](#jwtfailures)
- [TelegramClientErrors — Telegram client error rate spike](#telegramclienterrors)
- [RateLimitSpike — HTTP rate-limit event spike](#ratelimitspike)
- [SloBurnRate — SLO error-budget burn-rate alerts](#sloburnrate)
- [MctlTelegramCallerErrorShareHigh — most tool calls are caller errors](#mctltelegramcallererrorsharehigh)
- [MctlTelegramLoginSendCodeStalls — logins stalling at SendCode](#mctltelegramloginsendcodestalls)
- [MctlTelegramLoginSlow — SendCode p95 above 30s](#mctltelegramloginslow)
- [MctlBridgeDaemonsFlapping — Local Bridge daemons reconnecting](#mctlbridgedaemonsflapping)
- [MctlWorkerTokenRevocationRefreshFailing — worker-token revocation list cannot be refreshed](#mctlworkertokenrevocationrefreshfailing)
- [Auditing accounts with send disabled](#auditing-accounts-with-send-disabled)
- [Canary](#canary)
- [Deployment compatibility boundaries](#deployment-compatibility)
- [Communication Agent operations](#communication-agent-operations)
- [MctlAgentClaudeUsageLimit — communication-agent model credential limit reached](#mctlagentclaudeusagelimit)
- [MctlAgentPolicyDenialRateHigh — communication-agent policy-denial share high](#mctlagentpolicydenialratehigh)
- [MctlAgentJobCostHigh — communication-agent spend per finished job high](#mctlagentjobcosthigh)
- [MctlAgentManagedGlobalCapHit — managed global daily budget exhausted](#mctlagentmanagedglobalcaphit)
- [MctlAgentManagedSpendHigh — managed OpenAI spend high](#mctlagentmanagedspendhigh)
- [MctlAgentManagedPoolWorkerDown — managed pool worker down](#mctlagentmanagedpoolworkerdown)
- [MctlAgentManagedAccountMonthCapHit — managed account monthly budget exhausted](#mctlagentmanagedaccountmonthcaphit)
- [MctlAgentManagedBudgetDeferredSustained — managed claims deferred for 30 minutes](#mctlagentmanagedbudgetdeferredsustained)
- [MctlAgentManagedUsageHeld — managed usage rows held](#mctlagentmanagedusageheld)
- [MctlAgentProviderRateLimitHigh — provider rate limits failing agent jobs](#mctlagentproviderratelimithigh)
- [Managed runtime: pool token, activation and rollback](#managed-runtime-pool-token)
- [Managed runtime: model and gateway credential rotation](#managed-runtime-credential-rotation)
- [Login-bot update receiver](#login-bot-update-receiver)
- [Media response memory bounds (issue #705)](#media-response-memory-bounds)
- [Connect and OAuth callback rejection reasons](#connectrejectionreasons)

---

<a id="oauth-refresh-reauthorization"></a>
## OAuth refresh re-authorization after scope changes

After a release that adds a scope to a tier bundle, refresh tokens issued
before that release may receive `invalid_grant` from `/oauth/token`. This is
intentional: refresh families cannot silently expand their original grant,
so clients must repeat the OAuth authorization-code flow to obtain the new
scope set. Treat a coordinated wave of these responses as an expected
re-authorization migration, announce it with the release, and monitor the
authorization callback until clients have renewed. It is not an OAuth
service outage unless new authorization-code flows also fail.

---

<a id="client-tool-profiles"></a>
## Client tool profiles and MCP_CLIENT_PROFILES

`MCP_CLIENT_PROFILES` binds an OAuth client to a restricted tool profile
(`docs/design/core-profiles.md`). It is a JSON array:

```json
[
  {"client_id": "https://client.example/oauth/metadata.json", "profile": "core-readonly"},
  {"redirect_uri": "https://app.example/oauth/callback", "profile": "core-reply"}
]
```

- Each record names exactly one of `client_id` and `redirect_uri`, matched
  byte for byte. Bind by `client_id` when the client has a stable one (a
  CIMD `client_id` URL, a preregistered id); bind by `redirect_uri` when it
  does not (an implicit client, a dynamically registered one): every
  registration of the product shares its callback. A `client_id` record
  wins over a `redirect_uri` record that also matches.
- A `redirect_uri` binding can only narrow what a client gets, so a client
  that registers another product's callback restricts itself and nothing
  else. It is also only as tight as the callback is pinned. For a
  preregistered client, or a registration on `OAUTH_DCR_REDIRECT_URIS`, the
  `redirect_uri` is fixed byte for byte, and so is the binding. For an
  implicit client, or a dynamic registration that is not on that list, the
  server checks only the callback's host, so the same product could
  authorize with another path or query on its host and get an unprofiled
  token. There a binding restricts a cooperating client; it is not a
  boundary the client cannot step around. A `client_id` binding of an
  implicit client has the same property. A `redirect_uri` the authorize
  endpoint could never accept (not `https`, `http` off loopback, userinfo,
  a backslash) stops the server at startup. The self-connect client's
  callback (`<issuer>/telegram/connect/done`) cannot be bound: the server
  refuses to start.
- **Refresh-token families issued before 0.87.0 have no stored
  `redirect_uri`.** While at least one `redirect_uri` record is set, such a
  family is refused at refresh (`invalid_grant`, "authorize again") unless a
  `client_id` record decides it, because the server cannot tell whether
  the restriction applies. The client signs in again once and is fine from
  then on. Families live at most 30 days, so a `redirect_uri` record added
  30 days or more after 0.87.0 is deployed refuses nobody. With no
  `redirect_uri` record those families refresh exactly as before. The log
  line is `oauth refresh refused: family predates redirect_uri storage`.
- Known profiles: `core-readonly`, and `core-reply` (core-readonly plus
  `draft_reply` / `send_reply`). The two reply tools exist only under
  `core-reply`; no unprofiled connection sees them. Their drafts live in
  process memory: after a restart `send_reply` answers "not found, call
  draft_reply again", which is expected, not an incident.
- Unset or empty restricts no client.
- A malformed table, an unknown key, an unknown profile, a duplicate
  `client_id` or `redirect_uri`, a record naming both or neither, or a
  `redirect_uri` that is not an absolute URL without a fragment **stops the
  server at startup** (`MCP_CLIENT_PROFILES: record N: ...`). That is deliberate: the
  operator who set the table relies on the restriction, and a server that
  skipped the bad record would leave the client on its full surface. Fix
  the value in gitops and redeploy.
- The profile is stamped into each access token (`prf`) at code exchange
  and at every refresh, so a binding change reaches existing connections at
  their next refresh (access token lifetime at most).
- **Scope ceilings (#1326).** A `client_id` record may carry
  `"scope_ceiling": ["telegram:dialogs:read", "telegram:messages:read"]`,
  with or without a `profile`. It is an allowlist: every access token
  minted for that exact `client_id`, at the code exchange and at every
  refresh, carries only the scopes it names, and no groups. Unlike the
  client's `scope` request, it also strips the membership-granted
  `admin:users`, `admin:users:read` and `admin:broadcast`, so an admin
  signing in through a read-only client gets a read-only token. It is
  re-applied at each refresh, so adding or tightening it reaches existing
  connections at their next refresh. A `redirect_uri` record may carry a
  ceiling too, with or without a `profile`: it bounds every client that
  authorizes with that exact callback, which is how a client without a
  stable `client_id` gets one, provided every registration of the product
  shares the callback (claude.ai, dynamic registration). A product that
  registers one CIMD client per install shares neither: ChatGPT's
  connectors use `https://chatgpt.com/oauth/<id>/client.json` and call back
  to `https://chatgpt.com/connector/oauth/<id>`, Codex to
  `http://127.0.0.1/callback/<id>`. Bound those with a `client_id_prefix`
  record, `{"client_id_prefix": "https://chatgpt.com/oauth/",
  "scope_ceiling": [...]}`: `https://`, a lowercase host name and a path
  ending in `/` (`https://host/` covers the whole host). It bounds every
  URL `client_id` on that host whose path starts with that path, carries a
  ceiling only (no `profile`), and with `OAUTH_CIMD_ACCEPT=true` must be
  reachable through `OAUTH_CIMD_ALLOWED_HOSTS`, or the server does not
  start (`client_id_prefix ... can never match`). Before writing a
  `redirect_uri` or `client_id_prefix` record, read the client's metadata
  document (`curl <client_id>`) and copy the value from it: a record for a
  callback the client does not use is accepted and bounds nobody. When
  several ceilings match, the exact `client_id` wins, then the longest
  `client_id_prefix`, then the `redirect_uri`. A refresh family
  that stored no `redirect_uri` is refused while any `redirect_uri`
  ceiling exists (`authorize again`), never minted unbounded, unless its
  `client_id` selects a ceiling of its own (exact or by prefix). A `null` or
  empty list, a blank,
  padded, space-joined or repeated entry, a repeated JSON key (a second
  `scope_ceiling` or `client_id` in one record) and a key spelled other
  than exactly `client_id`, `client_id_prefix`, `redirect_uri`, `profile`,
  `scope_ceiling` stop the server at startup
  (`MCP_CLIENT_PROFILES: record N: ...`), and so does an entry naming a
  scope the server never grants (`oauth init failed: ... scope ceiling for
  client_id ...`, `... for client_id_prefix ...` or `... for redirect_uri ...`). A client without a ceiling keeps its grant exactly. The
  code-exchange log line carries `scope_ceiling_applied`; a bounded refresh
  logs `oauth: token refresh_token grant` with the same field. A principal
  holding nothing within the ceiling (for example a lookup admin, whose
  only scope is `admin:users:read`) gets no token: the code exchange
  answers `invalid_scope` and a refresh `invalid_grant`, both with
  "this account holds no scope within this client's scope ceiling"; the
  refresh family is left intact.

  The Personal Assistant client record MUST carry both a profile and the
  ceiling, e.g.
  `{"client_id": "<pa client id>", "profile": "core-readonly",
  "scope_ceiling": ["telegram:dialogs:read", "telegram:messages:read"]}`.
  The ceiling bounds the scopes; the profile is defence in depth that
  confines the token to the MCP endpoint (see below), so it cannot reach
  `/api/mcp/worker-token`, `/api/account` or the bridge even if a later
  change widened a scope. Its registered callback host must be neither on
  `OAUTH_ALLOWED_IMPLICIT_HOSTS` nor a loopback host (`localhost`,
  `127.0.0.1`, `[::1]`): either would let a client other than the PA
  register a redirect on the same host and obtain codes outside the
  ceiling's intent.
- A profiled token is admitted only on the MCP endpoint. Every other
  authenticated route (`/api/account`, `/api/mcp/worker-token`,
  `/api/bridge/token`, `/telegram/connect/manage`, ...) answers 403 and
  counts `mctl_auth_failures_total{reason="profile_denied"}`.
- Refusals on the MCP endpoint are audited with reason `profile_denied`,
  distinct from `scope_denied`.

---

## Lookup-admin tier and TG_LOGIN_LOOKUP_ADMINS

An identity listed in `TG_LOGIN_LOOKUP_ADMINS` resolves to the single scope
`admin:users:read` and nothing else — no `telegram:*` scope, and not the flat
`admin:users` that every admin write tool gates. `admin:users:read` opens
exactly two tools, `list_telegram_identities` and `get_user_audit_log`; every
other admin tool (`set_telegram_access`, `set_account_send`,
`set_account_mode`, `provision_local_account`, `revoke_telegram_session`,
`revoke_worker_token`, `mint_worker_token`) keeps requiring `admin:users` and
stays closed to this tier.

Because the tier grants no `telegram:*` scope, an MTProto session would be
unusable for it. A lookup-only identity therefore skips `enable_access`
entirely and goes straight to the authorization code: onboarding is one
Telegram Login Widget sign-in, with no phone number, no SMS code and no 2FA
prompt.

Tier precedence is full admin, then lookup, then client: an id listed in both
`TG_LOGIN_LOOKUP_ADMINS` and a client allowlist (`TG_LOGIN_CLIENTS` or the DB
`access_tier` column) resolves to `admin:users:read` alone. That resolution is
quiet, not an error, so treat a dual listing as a configuration mistake to
clean up, not as a way to combine the two bundles.

Allowlist an account before its first sign-in. A refresh can only preserve or
shrink a family's original grant (see "OAuth refresh re-authorization after
scope changes" above) — it can never widen one — so an id added to
`TG_LOGIN_LOOKUP_ADMINS` after a refresh-token family already exists cannot
acquire `admin:users:read` on that family. Getting the scope requires a fresh
authorization-code flow.

A lookup-only identity is also exempt from the `AUTO_APPROVE_CLIENTS`
first-sign-in write that would otherwise persist `access_tier='client'` for an
un-tiered user. Without that exemption, removing the id from
`TG_LOGIN_LOOKUP_ADMINS` later would promote it to the full client tier off
the persisted database row instead of de-provisioning it, which is the
opposite of what an operator removing an id from the allowlist intends.

Removing an id from `TG_LOGIN_LOOKUP_ADMINS` fails the next token refresh with
`invalid_grant`, `"refresh authorization no longer available"`, and so does
revoking the database access tier with `set_telegram_access(tier="none")`. The
two get there by different routes:

- If `AUTO_APPROVE_CLIENTS` is on (as in the labs deployment), the identity
  now resolves to the client bundle — open registration promotes an un-tiered
  user — which has nothing in common with its original `admin:users:read`
  grant. The bounded grant is therefore empty, and an empty grant for a family
  that once held one is refused. (Before #607 this case was refused earlier,
  as a "promotion" detected by the entitlement being wider than the grant;
  that detection is gone because a grant is now routinely narrower than the
  entitlement by the client's own request, see SECURITY.md. The outcome here
  is the same.)
- If the identity resolves to no scopes at all (open registration off, or the
  access tier is explicitly `none`), the refresh is refused as a degradation.
  Until #584 this second case answered HTTP 200 with a *scopeless* access
  token, and the failure only surfaced on the next tool call. If you are
  operating a deployment older than that fix, treat a 200 here as
  uninformative.

The refresh response code is now a reliable de-provisioning check for both
routes above, including for a family de-provisioned *before* #584 shipped. The
old handler rotated those successors with an empty scope, so the family's live
grant no longer records that it ever had one — but rotation revokes predecessor
rows rather than deleting them, so the family's history still does, and that is
what refuses them. An explicit `none` tier refuses as well, covering an operator
revoking an identity that genuinely never held scopes.

The only refresh that still succeeds with no scopes is a family that never held
a grant on any row AND has no explicit tier. That is the deliberate flow, not a
revocation: `handleTelegramCallback` issues an authorization code to an identity
that will receive no scopes rather than walk it through `enable_access` for a
session it could not use.

A `server_error` here is not a de-provisioning signal — it means the check
itself could not run. Retry; do not read it as either outcome.

To confirm at the tool layer as well, a positive check is
`list_telegram_identities` returning data for the identity; a negative check is
a write tool such as `set_telegram_access` or `mint_worker_token` being refused
with a missing-scope error.

`TG_LOGIN_LOOKUP_ADMINS` is parsed in `internal/config/config.go` into
`TGLoginLookupAdmins`, then converted into `oauth.Config.LookupAdminTelegramIDs`.
It is set per deployment in that deployment's `values.yaml`, alongside
`TG_LOGIN_ADMINS`; changing it is a mctl-gitops pull request plus a redeploy.

---

<a id="deployment-compatibility"></a>
## Deployment compatibility boundaries

Both stable and preview mctl-telegram Deployments use Kubernetes
`strategy.type: Recreate`. Keep that invariant: an old server revision must
reach zero pods before a new revision starts. Stable and preview use separate
databases and secrets, so each environment crosses a schema boundary
independently.

This is a correctness requirement, not only an MTProto optimization. Some
security migrations intentionally do not dual-write legacy plaintext fields.
For example, the approval-code migration expires old plaintext capabilities
and writes only a keyed hash plus ciphertext. Old and new binaries therefore
must not overlap. Before promoting such a release:

1. verify the rendered Deployment strategy is `Recreate` and has no
   `rollingUpdate` field;
2. verify the old ReplicaSet has zero ready pods before accepting traffic on
   the new one;
3. do not use `kubectl rollout` overrides that restore `RollingUpdate`;
4. roll back by stopping the new revision before starting the old one, and
   assume pre-migration pending approvals may require fresh drafts.

The rolling guidance in generic secret-rotation procedures does not override
this workload-specific boundary.

---

<a id="communication-agent-operations"></a>
## Communication Agent operations

The communication agent has four independent containment controls:

- `AGENT_KILL_SWITCH=true` denies new agent actions at the server policy and
  executor layers, including owner-facing notifications (send_owner_summary,
  request_owner_approval).
- `agent_profiles.listener_enabled=false` stops Telegram ingestion for that
  account after the supervisor reconciles.
- `agent_profiles.autopilot_paused=true` denies autonomous recruiter-facing
  replies for that account, but does NOT stop owner notifications: the owner
  keeps receiving send_owner_summary/request_owner_approval messages, plus an
  alert to Saved Messages when a reply is withheld for this reason —
  normally at most one per account per 6 hours, because `owner_notifications` is
  drained oldest-first system-wide and an unthrottled stream would delay
  other accounts' approval codes (issue #581).
- worker Deployment replicas `0` stops model job processing.

No one control substitutes for the others. The closed state between test
windows is all four controls together: kill switch true, listener disabled,
autopilot paused, and worker replicas zero.

**What to expect from a paused account.** With `autopilot_paused=true` and
nothing else engaged: recruiter-facing replies are denied and recorded in
`agent_actions` with `policy_reasons="autopilot paused for this account"`;
the owner continues to receive Saved Messages: a throttled pause alert
(normally at most one per 6 hours — the check is not serialised, so two
concurrent withheld replies can each raise one) and any send_owner_summary
/ request_owner_approval notifications the agent raises independently of
pause. A conversation the owner has already taken over, closed or paused —
or a peer they blocked — is denied on its own reason and raises no pause
alert, so silencing one conversation stays silent. The alert names both
ways out: `/mctl continue <id>` releases one conversation, and
`/mctl unpause` clears `autopilot_paused` for the whole account (it changes
nothing else: observe mode still holds every reply, and taken-over
conversations stay with the owner). `/mctl assistant` shows the installed
assistant and the settings policy enforces for it, with sender counts
instead of ids and nothing from the install document. If Saved Messages goes completely silent, the cause is the kill
switch, `mode=off`, or a disabled listener — not a pause by itself. See
[`docs/reports/communication-agent-c1.md`](reports/communication-agent-c1.md)
for the validation history that first surfaced this distinction. (Unrelated
to the Communication Agent: see
[`docs/reports/mcp-apps-spike.md`](reports/mcp-apps-spike.md) for the
flag-gated MCP Apps prototype's own technical report.)

**Old updates after switching on or after an outage.** Telegram delivers
everything past the listener's stored watermark. An incoming message or a
Saved Messages command sent before the listener was last switched on
(`agent_profiles.listener_enabled_at`), or older than 24 hours, creates no
job and runs no command. `/mctl pause`, `/mctl takeover` and `/mctl reject`
still run when only the 24-hour limit applies, because they can only restrict
the agent. A profile already listening when the column was added has no
stamp until its listener is switched off and on; the 24-hour limit covers it.

**New or existing chat.** When the audience setting excludes `new_chats` or
`existing_chats`, a non-contact conversation first seen after the install is
checked against Telegram's history before the install time
(`conversations.prior_message_at`, `history_clear_before`). If the history
cannot be read, the message is not answered, a Warn line `agent listener:
chat history unknown` names the conversation id and the cause, and the
peer's next message tries again. Conversations that predate this check read
as unknown until their next incoming message: a draft or approval pending
across the upgrade can be denied with `audience: chat history unknown`.

**A chat that got no reply.** When a job ends with its draft denied, or fails
for good (`failed`, `dead_letter`), the owner gets a Saved Messages notice
naming the chat, the conversation id and, for a denial, the policy reason
(`owner_notifications.kind=unanswered`). It carries no message or draft text
and repeats for one chat at most once in 6 hours. It stays quiet when a reply
is sent, approved or waiting for approval, when the job ended without a
draft, when the conversation is not active or the account is paused or off,
and for denials the owner caused (blocked sender, an audience exclusion,
install change, kill switch) or that newer work replaces (edited or deleted
source). Any audience reason other than an exclusion (`audience: ... are
excluded`) does raise the notice: a class that could not be told
(`... unknown`) or an install with no install time.

### Safe bootstrap and test-window procedure

1. Start dark: server deployed by exact commit SHA with
   `AGENT_ENABLED=true`, `AGENT_KILL_SWITCH=true`, and `Recreate`; worker
   replicas zero.
2. Verify the server pod is healthy, the database migration completed, and
   the preview/stable environment points only to its own database,
   encryption key, Telegram session, and worker credential.
3. Provision the account profile through the admin API with mode `observe`,
   `listener_enabled=false`, `autopilot_paused=true`, and an exact sender
   allowlist. Do not use an empty allowlist for a bounded test.
4. Mint an account-scoped `aud=agent` token with the shortest practical TTL,
   store it in the account's dedicated worker Secret, and ensure the model
   process itself does not receive that token. Never reuse one tenant's
   token in another worker.
5. Scale that account's worker to one replica and verify readiness with the
   queue empty. A replica is one worker process, not a request-parallelism
   setting: `100` replicas can claim up to 100 independent jobs, but does
   not guarantee 100-way throughput and can exhaust model quota, database
   connections, and Telegram/API budgets.
6. Open the bounded window in this order: set the listener on, confirm the
   pinned account is healthy, unpause autopilot, then set the global kill
   switch false by a reviewed deployment. Keep mode `observe` until every
   production gate in the canonical plan is complete.
7. Close immediately after evidence collection in the reverse safety order:
   set kill switch true, pause autopilot, disable the listener, then scale
   the worker to zero. Verify live pod/env state; a committed values file is
   not sufficient evidence.

The Telegram listener remains a single-replica responsibility until account
ownership/leader election exists. Worker replicas are horizontally safe at
the durable queue layer, including per-conversation ordering and stale-attempt
fencing, but each current Deployment is still tenant-scoped by one
`AGENT_API_TOKEN`. Do not build a shared worker by exposing an admin or
multi-tenant token to Claude; a shared pool requires job-scoped capabilities
or a trusted scheduler that injects exactly one tenant credential per
invocation.

### Configuration reference

New `agent_jobs` status label values: `coalesced` (member of a coalesced turn, terminal) and `routed` (never-claimed job forwarded to the operator, terminal). They appear in `mctl_agent_jobs_total` and the queue gauges; dashboards that list statuses explicitly may need updating.

| Variable/control | Default | Operational meaning |
|---|---:|---|
| `AGENT_ENABLED` | `false` | Mounts the Agent API and starts agent runtime components. It is not the emergency send cutoff. |
| `AGENT_KILL_SWITCH` | `false` | Global server-side deny gate. Production values must explicitly set it; dark starts use `true`. |
| `AGENT_RETENTION_DAYS` | `30` | Clears encrypted message-derived content after this many days. `0` means indefinite retention and is prohibited for production without a documented exception. |
| `AGENT_LEAD_RETENTION_DAYS` | `90` | Deletes a job lead this many days after its last update. `0` keeps leads until account deletion. A lead whose blob does not open fails `/mctl leads` for that user, on purpose, rather than disappearing from the list; the `job lead not sealed` log line names its id if it still has fields in the clear. |
| `AGENT_JOB_VISIBILITY` | `5m` | Time before a processing claim is treated as stale and requeued/dead-lettered. Must exceed the worst expected model turn. |
| `AGENT_TURN_QUIET` | `0` (off) | Turn-coalescing quiet window. When set (e.g. `3s`), a burst of messages in one conversation becomes one job; every reply waits at least this long. `AGENT_TURN_MAX_WAIT` (`15s`), `AGENT_TURN_MAX_MSGS` (`10`) and `AGENT_TURN_MAX_BYTES` (`16384`) bound a turn. Roll workers out before enabling. |
| `AGENT_UNCLAIMED_ROUTE_AFTER` | `5m` | With `EVENTS_OPERATOR_ROUTING` on, a job no worker claimed within this time is moved to `routed` and forwarded to the operator stream with `routing_reason=worker_unclaimed`. Must exceed `AGENT_TURN_MAX_WAIT` when coalescing is on. Worst-case latency is this plus the 1m sweep interval. |
| `AGENT_WORKER_CONCURRENCY` | `1` | Worker-side setting (see `docs/agent-worker.md`): jobs run at once, 1..10. |
| `AGENT_APPROVAL_TTL` | `24h` | Maximum pending owner-approval lifetime. |
| `AGENT_PROFILE_PATH` | unset | One-time legacy YAML import only. Remove it after the encrypted DB import is verified. |
| `AGENT_PROFILE_OWNER_TG_ID` | `0` | Required only with the legacy import path; binds that file to one account. |
| `AGENT_TEST_CRASH_AFTER_RESERVE` | `false` | **TEST-ONLY.** Hard-exits the process (code 137) immediately after `send_random_id` is persisted and an action is CASed to `executing`, before the Telegram RPC — for the `random_id`/`RecoverStuck` crash-recovery drill. Every send handled by the pod is hit while set, not just a chosen one. Must never be `true` outside a deliberate, bounded drill window. |
| profile `listener_enabled` | `false` | Per-account Telegram ingest switch. |
| profile `autopilot_paused` | `true` on bootstrap | Per-account pause on autonomous recruiter-facing replies. Does not stop owner-facing notifications (send_owner_summary, request_owner_approval, or the throttled pause alert described above) — issue #581. |
| profile `mode` | `observe` | `observe` always requires owner approval; `guarded` is production-gated. |
| worker `AGENT_API_TOKEN` | required | Tenant-scoped bearer capability. Current JWTs are stateless and cannot be revoked individually before expiry. |
| `MANAGED_RUNTIME_ENABLED` | `false` | Managed runtime (ADR 0008). Mounts `POST /api/agent/pool-token` and accepts the claim-only `aud=agent-pool` credential on `POST /api/agent/v1/jobs/claim`. Off: that route refuses a pool token with 401 and the mint route is 404 unless `PA_ENABLED` is on; jobs of accounts on `runtime: managed` are not claimed by anyone (own workers never claim them), so they wait, or are routed to the operator after `AGENT_UNCLAIMED_ROUTE_AFTER` when operator routing is on, until the account is switched back to `runtime: own`. The server logs `managed runtime disabled: jobs of managed accounts are paused` with the account count at start. |
| `MANAGED_POOL_NAMES` | `agent-worker-managed,agent-worker-managed-preview` | Pool token names (comma separated) the managed claim route accepts. A set but empty value, an invalid name, or a name that is also in `PA_POOL_NAMES` refuses to start. |
| `PA_POOL_NAMES` | `agent-worker-pa,agent-worker-pa-preview` | Pool token names the Personal Assistant claim route accepts. Same rules as `MANAGED_POOL_NAMES`. |
| `MANAGED_RUNTIME_MAX_ACCOUNTS` | `1` | Most accounts that may be on `runtime: managed` at once (>= 0); further switches are refused with `managed_quota`. `MANAGED_RUNTIME_ENABLED=true` requires `AUTH_MODE=local-jwt` with the dedicated `OAUTH_JWT_SIGNING_KEY`; the server refuses to start otherwise (#1351). The pool and managed job tokens are signed and verified with that key only: `OAUTH_JWT_SECRET` (api.mctl.ai's shared secret in `shared-hmac`, the legacy fallback in `local-jwt`) is never accepted for them, because anyone holding it could mint a pool token and claim managed jobs. An `OAUTH_JWT_SIGNING_KEY` equal to `OAUTH_JWT_SECRET` is refused too. Deliberately, `AUTH_MODE=local-dev` (and `cmd/login`, which calls `config.Load`) also refuses to start with the managed runtime on, even with `OAUTH_JWT_SIGNING_KEY` set. |
| `MANAGED_MAX_INFLIGHT_PER_ACCOUNT` | `1` | Processing jobs a managed account may have at once (>= 1). Enforced inside the claim transaction (a per-account advisory lock on Postgres), so concurrent pool workers cannot exceed it. |
| `MANAGED_MAX_JOB_COST_USD` | `0.50` | Managed spend: the amount reserved against the budgets for every claimed managed job, and the `max_job_cost_usd` the claim envelope hands the worker (> 0, not above any cap below). ADR 0008 section 5. |
| `MANAGED_BUDGET_USD_PER_ACCOUNT_DAY` | `1.00` | Managed spend cap per account per UTC day (> 0). Overridable per account through the admin profile route (`managed_budget_usd_day`). |
| `MANAGED_BUDGET_USD_PER_ACCOUNT_MONTH` | `15.00` | Managed spend cap per account per UTC month (> 0). Per-account override: `managed_budget_usd_month`. |
| `MANAGED_CLAIM_NOT_AFTER` | unset | RFC 3339 instant at which managed claims stop. Nothing new is claimed or reserved from then on; jobs already claimed finish and settle. Ingestion is not affected. For time-boxed runs. |
| `MANAGED_BUDGET_USD_GLOBAL_DAY` | `20.00` (tg-preview deploys `5.00`) | Managed spend cap across all accounts per UTC day (> 0). At the cap every managed account with pending jobs is paused until the day ends and its owner is notified once. |
| worker `AGENT_POOL_MODE` | `false` | Worker-side (`true`/`false`, anything else refuses to start): `AGENT_API_TOKEN` is the pool credential, which can only claim. Every per-job call, including the status check and cost report, uses the job token; a job without one fails and the pool token is never a fallback. |

### Dead-letter handling

`MctlAgentDeadLetter` means a job exhausted its configured attempts.
Contain the agent first if the cause is not already understood. Inspect only
metadata initially; message content may be private:

```sql
SELECT id, user_id, event_id, status, attempts, max_attempts,
       last_error, created_at, updated_at
FROM agent_jobs
WHERE status = 'dead_letter'
ORDER BY updated_at DESC
LIMIT 50;
```

Classify the cause before replay: permanent policy/input errors are not
replayed; quota/network/worker crashes may be replayable after remediation.
Confirm the source `incoming_events.body_encrypted` still exists and no
durable action/lead already completed the intent. Never manually send a
reply to compensate for an `executing` action: Telegram may have accepted
the original persisted `random_id`.

There is deliberately no public replay endpoint. A controlled operator
requeue is a database change and requires a ticket/evidence record:

```sql
BEGIN;
SELECT id, user_id, status, attempts, last_error
FROM agent_jobs
WHERE id = :job_id AND user_id = :user_id
FOR UPDATE;

UPDATE agent_jobs
SET status = 'pending', attempts = 0, next_run_at = CURRENT_TIMESTAMP,
    claimed_by = NULL, claimed_at = NULL, last_error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = :job_id AND user_id = :user_id AND status = 'dead_letter';
COMMIT;
```

Require exactly one updated row. Keep mode `observe`, watch the attempt and
action rows, and close the test window if it dead-letters again.

### Agent alert response

- `MctlAgentDeadLetter` (warning): close unexplained test traffic, inspect
  job/attempt metadata, fix the cause, and use the controlled replay above
  only for a transient failure.
- `MctlAgentActionsExecutingStuck` (critical): set the global kill switch,
  pause the account, and disable its listener. Inspect the persisted action
  status, `send_random_id`, and Telegram-side outcome. Do not change the
  random ID or reconstruct a different body.
- [`MctlAgentClaudeUsageLimit`](#mctlagentclaudeusagelimit) (warning): scale
  the worker to zero rather than letting `Worker.Loop` grind against an
  exhausted quota, and confirm which credential pool is affected.
- [`MctlAgentPolicyDenialRateHigh`](#mctlagentpolicydenialratehigh) (warning):
  read `agent_actions.policy_reasons` for the named `reason` and decide
  whether it is the guarded system working as designed or a defect.
- [`MctlAgentJobCostHigh`](#mctlagentjobcosthigh) (warning): close the test
  window with the four containment controls above before touching
  credentials.

### Retention and deletion matrix

| Storage surface | Content | Retention | Deletion mechanism |
|---|---|---|---|
| `incoming_events` | Event/dedup metadata plus encrypted inbound body | Body: `AGENT_RETENTION_DAYS` (30d default); metadata tombstone: account lifetime | Body nulled by agent retention sweeper; row purged by hard account deletion |
| `conversation_messages` | Encrypted inbound/outbound context | `AGENT_RETENTION_DAYS` | Rows deleted by agent retention sweeper or hard account deletion |
| `agent_actions` | Policy/lifecycle metadata, encrypted draft and exact send body, encrypted approval capability | Terminal or inactive pre-send content: `AGENT_RETENTION_DAYS`; executing recovery content: until terminal; lifecycle tombstone: account lifetime | Old inactive pre-send actions are denied, then terminal content/capabilities are nulled; executing rows retain the exact body and random ID for safe recovery; row purged on hard deletion |
| `owner_notifications` | Encrypted owner summary/draft plus delivery metadata | Body: `AGENT_RETENTION_DAYS`; metadata: account lifetime | Body nulled by sweeper; row purged on hard deletion |
| `job_leads` | Encrypted recruiter/company/role/compensation details; status in the clear | `AGENT_LEAD_RETENTION_DAYS` (90d default) after the last update | Rows deleted by job lead sweeper or hard account deletion |
| `conversations` | Peer metadata, state, counters, timestamps | Account lifetime | Hard account deletion |
| `agent_jobs`, `agent_job_attempts` | Queue state, attempt timing, bounded error text, result IDs | Account lifetime; message body is not copied here | Hard account deletion |
| `agent_profiles` | Policy settings and per-tenant encrypted owner profile | Account lifetime | Hard account deletion; a content-free legacy-import tombstone may remain while the login identity remains |
| update/cursor/sent-marker tables | Telegram watermarks, Saved Messages cursor, dedup IDs | Account lifetime | Hard account deletion |
| `audit_logs` | Tool/action metadata, redacted errors, an operator-only failure classification (`reason`, `mctl-telegram#696`, never exposed via `get_my_audit_log`), and how the call arrived (`edge_request_id`, `edge_route`, `mcp_method`, `mcp_name`, `protocol_version`); no message body/token/session | `AUDIT_RETENTION_DAYS` (90d default) | Audit sweeper; approved early-purge SQL if required |
| worker Claude session | No persisted conversation (`--no-session-persistence`) | Process lifetime | Process/pod exit |
| container logs | Redacted structured operational logs | Platform Loki policy, normally 14–30d | Platform log retention |
| database backups / PVC snapshots | Encrypted database pages and worker credential state | Platform backup policy | Natural backup expiry; selective row deletion cannot rewrite immutable historical snapshots |

`AGENT_RETENTION_DAYS=0` and `AUDIT_RETENTION_DAYS=0` mean “keep forever”,
not “delete immediately.”

### Delete one account's Communication Agent data

1. Set the global kill switch, pause and disable the target profile, and
   scale its worker Deployment to zero. Wait for in-flight claims to stop.
2. Delete the target worker Secret. Because current `aud=agent` JWTs are
   stateless, deletion stops new pod use but does not revoke a copied token;
   wait for its expiry or rotate the signing key in a separately reviewed,
   all-client migration. This limitation blocks a general shared-worker
   design.
3. Call authenticated `DELETE /api/account` with a credential granted
   `account:manage` (a worker token is refused with `403`). It atomically removes Telegram
   sessions and all user-scoped agent profiles, events, messages,
   conversations, leads, actions, notifications, jobs, attempts, cursors,
   watermarks, and sent-message markers. The stable login identity and
   audit history intentionally survive.
4. Verify zero rows for the internal `user_id` across those tables. Do not
   query by a raw Telegram ID in evidence or logs.
5. If the request also requires early audit erasure, delete
   `audit_logs WHERE user_id = :user_id` under an approved privacy ticket
   after the endpoint's own deletion audit row is written. This removes that
   user's complete hash chain; never edit individual audit rows.
6. Record the database-backup and log-retention expiry dates. Immutable
   backups are not selectively rewritten; access remains restricted until
   their normal expiry.

### Credential rotation

- Agent API token: scale the tenant worker to zero, mint a replacement with
  the shortest practical TTL, update only that tenant's Secret, start one
  replica, verify claims, then remove the old Secret. A suspected copied
  token requires signing-key rotation or waiting for expiry.
- Claude credential/state: scale to zero, revoke it at the provider, replace
  the dedicated credential volume/secret, start one replica, and verify the
  old credential fails. Never reuse the PR-review credential pool.
- Telegram session: disable listener and pause, disconnect/revoke the old
  session, complete OAuth for the replacement, then re-enable only after the
  account identity is verified.
- Encryption key: online/in-place rotation is not currently supported. Treat
  suspected compromise as an incident: close the agent window, revoke
  sessions and tokens, keep the old key isolated for recovery, and implement
  a separately reviewed dual-key re-encryption migration before replacing
  it. Never replace the key directly; existing ciphertext would become
  unreadable.

<a id="managed-runtime-pool-token"></a>
### Managed runtime: pool token

The pool token (`aud=agent-pool`) is the widest credential in the agent API:
it can claim the jobs of every managed account. It can call
`POST /api/agent/v1/jobs/claim` only; the server mints a job token per claim
and the worker uses that for everything else. Treat it like a signing key:
it goes straight to Vault and is never pasted into a chat, a ticket or a log.

**Mint.** With an `admin:users` bearer (`$ADMIN_BEARER`). The route exists
with `MANAGED_RUNTIME_ENABLED` on (together with `AGENT_ENABLED`), or with
`PA_ENABLED` on for the Personal Assistant worker; otherwise it is 404. Both
need the dedicated `OAUTH_JWT_SIGNING_KEY`. The pool name scopes the
credential to one claim route: the managed route answers only the names in
`MANAGED_POOL_NAMES`, the PA route only those in `PA_POOL_NAMES`, and a token
with any other name gets 401 there (the Warn line of the refusal names the
pool). Keep one token per worker so that each can be revoked alone.

```sh
resp=$(curl -fsS -X POST "$TG_BASE/api/agent/pool-token" \
  -H "Authorization: Bearer $ADMIN_BEARER" -H 'Content-Type: application/json' \
  -d '{"pool_name":"agent-worker-managed-preview","ttl_hours":720}') \
  && tok=$(printf '%s' "$resp" | jq -er '.pool_token | select(length > 0)') \
  && printf '%s' "$resp" | jq '{jti, expires_at}' \
  && printf '%s' "$tok" | vault kv put secret/platform/labs/agent-worker-managed-preview/api token=-
unset resp tok
```

Record the `jti` and `expires_at` that are printed; the token itself is not
echoed. Each step runs only if the previous one succeeded, so a failed mint
(404 with the flag off, 401, a body without `pool_token`) never reaches
`vault kv put`: during a rotation the working token in Vault is left as it
was. `pool_name` must match `^[a-z0-9][a-z0-9-]{0,62}$`, and the TTL is
clamped to the agent-token TTL bounds. Mint accepts any valid name; a claim
route answers only the names on its list, so use one that is on it. The
ExternalSecret
`labs-agent-worker-managed-preview-api` maps the Vault property `token` to
`AGENT_API_TOKEN` of the pool worker.

**Rotate.** The pool has one replica.

1. Mint a new token as above and write it to the same Vault path.
2. Wait for the ExternalSecret refresh or force it, then roll the pod.
3. Verify the worker claims jobs on the new token (its log and the claim
   metrics).
4. Revoke the old `jti` (below).

Revoking the old `jti` also kills every job token minted under it within the
revocation cache TTL (about 15 s), which ends their in-flight jobs. The
sweeper requeues those jobs and their budget reservations become `held`.
Rotate when the queue is quiet.

**Revoke.** Use the `revoke_worker_token` MCP tool with the `jti`, as in
[Revoking a leaked worker token](#revokingaleakedworkertoken). It covers
`aud=agent-pool` because `derivedAudiences` in `internal/auth/localjwt`
includes it, and it reaches the job tokens derived from the pool token.

<a id="managed-runtime-activation"></a>
### Managed runtime activation

**Step 0, production go/no-go.** This section describes preview activation.
Before any production activation, all of the following must be true, and the
owner decides separately even then:

- mctlhq/mctl-telegram#334 is closed;
- mctlhq/mctl-telegram#889 is closed;
- Part B of the #889 managed soak has a recorded PASS;
- `docs/reports/communication-agent-c2.md` carries `Go/no-go: go`.

Activation starts only after the owner's separate activation approval. Each
step starts only after the previous one is verified. The canonical list is
the "Activation" section of
`platform-gitops/agents-state/mctl-gitops/proposals/issue-2345-feat-labs-agent-worker-managed-preview-m/requirements.md`
in mctl-gitops. A4 and A5 never share a PR, and A2-A6 are never combined into
one change.

1. A1, PR: set `MANAGED_RUNTIME_ENABLED: "true"` on `mctl-telegram-preview`.
   Verify `POST /api/agent/pool-token` no longer answers 404 and no account
   is `managed`.
2. A2, Cloudflare: one PR declares `cloudflare_ai_gateway.mctl_telegram` in
   `infrastructure/cloudflare/account/ai-gateway.tf` and the token
   `mctl-telegram-ai-gateway-run` (Vault `platform/mctl-telegram/ai-gateway`)
   in `infrastructure/cloudflare/tokens/manifest.tf`. The owner creates that
   token in the dashboard (AI Gateway Run only) in the same PR. The required
   `cloudflare-plan` stays red while the tokens drift mctl-gitops#2378 is
   open, so resolve #2378 first. Then run `cloudflare-apply.yml` for the
   account root. Verify by reading the gateway back: logs off, auth on,
   byok_only on, cache 0.
3. A3, Vault: mint the pool token (see "Managed runtime: pool token") and
   write `secret/platform/labs/agent-worker-managed-preview/api`, `.../openai`
   (Hetzner key) and `.../gateway` (the run token, canonical copy at
   `secret/platform/mctl-telegram/ai-gateway`), property `token` each.
4. A4, PR: the three ExternalSecrets and `envFrom` on
   `labs/agent-worker-managed-preview`, still at `replicaCount: 0`. Verify all
   three report `SecretSynced` and the Application is Healthy.
5. A5, PR: set `replicaCount: 1`. Verify the pod is Ready, the scrape target
   is up, `mctl_agent_credential_domain` is present, and a gateway smoke call
   answers 200 with the bearer and 401 without.
6. A6: the owner switches one preview account to `runtime: managed` with
   consent, then a soak of at least 30 jobs.

<a id="managed-runtime-credential-rotation"></a>
### Managed runtime: model and gateway credential rotation

The pool worker holds two more credentials besides the pool token. Neither
value is ever pasted into a chat, a ticket or a log, and the worker's Secrets
are never read with `-o json` or `-o yaml`.

| Credential | Vault path, property `token` | ExternalSecret | Env |
|---|---|---|---|
| Nebius model key | `secret/platform/labs/agent-worker-managed-preview/openai-nebius` | `labs-agent-worker-managed-preview-openai` | `AGENT_OPENAI_API_KEY` |
| AI Gateway run token | `secret/platform/labs/agent-worker-managed-preview/gateway`, canonical copy `secret/platform/mctl-telegram/ai-gateway` | `labs-agent-worker-managed-preview-gateway` | `AGENT_GATEWAY_TOKEN` |

Both reach the pod through `envFrom`, so the pod reads them only when it
starts: a Vault write changes nothing until the ExternalSecret has refreshed
and the pod has been rolled. Vault writes and provider console actions are done
by the owner.

**Planned rotation of the Nebius key.** Do it when the queue is quiet.

1. Note the time. In the Nebius console, create a new key in the same project.
   Do not reuse a key of another service.
2. Write it to Vault from the clipboard, so that it is not on a command line:
   `pbpaste | vault kv put secret/platform/labs/agent-worker-managed-preview/openai-nebius token=-`.
   Clear the clipboard.
3. Check the new version with `vault kv metadata get` on that path, never
   `vault kv get`.
4. Wait for the ExternalSecret refresh or force it, and confirm it reports
   `SecretSynced`.
5. Roll the worker pod and wait until it is Ready.
6. Run one controlled job on the managed test account and confirm that it
   reaches a terminal status with a `settled` `agent_usage` row.
7. Revoke the old key in the Nebius console. Note the time.
8. Prove that the old key fails: a 1-token call with it through the gateway,
   printing only the HTTP status, must be refused. Run one more controlled job
   and confirm that the new key still works.
9. Record in `docs/reports/communication-agent-c2.md`: the times of steps 1 and
   7, the Vault version numbers and the results of steps 6 and 8. No key value
   and no key fragment.

**Suspected leak of the Nebius key.** Revocation comes first and availability
second:

1. Revoke the key in the Nebius console at once.
2. Expect `error_provider` failures on managed jobs until the new key is live.
   If traffic is flowing, stop it first with the targeted stop: `listening:
   false`, then `paused: true`. Do not close the whole pool.
3. Follow steps 2 to 6 above with a new key, then re-enable the account.
4. Review the Nebius usage for the exposure period and record the result.

**AI Gateway run token.**

1. Create the replacement in the Cloudflare dashboard for the
   `mctl-telegram-ai-gateway-run` manifest entry in
   `infrastructure/cloudflare/tokens/manifest.tf` (AI Gateway Run only). A
   change to that manifest goes through a reviewed mctl-gitops PR.
2. Write it to both Vault paths above, again with `pbpaste` and `token=-`.
3. Follow steps 3 to 6 above for `labs-agent-worker-managed-preview-gateway`.
4. Check the gateway with a 1-token call that prints only the HTTP status: 200
   with the bearer and 401 without. The gateway header is
   `cf-aig-authorization`.
5. Delete the old token in the dashboard, then confirm that it answers 401.

The gateway token proves authorisation to the gateway. It is not a quota
boundary, and rotating it does not change the Nebius quota domain.

The rotation drill of #334 runs this procedure on preview and needs a separate
owner approval, because it writes to Vault and acts in the Nebius console.

<a id="managed-runtime-rollback"></a>
### Managed runtime rollback

Roll back in this order, so no job is claimed by a worker that is about to
disappear and no credential outlives the worker:

1. Switch every managed account back with `runtime: own`.
2. Scale the pool worker to zero (`replicaCount: 0` on
   `labs/agent-worker-managed-preview`).
3. Revoke the pool token with `revoke_worker_token` by `jti`.
4. Set `MANAGED_RUNTIME_ENABLED: "false"` on `mctl-telegram-preview`.

With the flag off, a pool token is 401 on the managed claim route, the mint
route is 404 unless `PA_ENABLED` is on, and jobs of accounts still on
`managed` wait. At the next start the server logs
`managed runtime disabled: jobs of managed accounts are paused`.

### Managed runtime preview soak (A6)

How the A6 soak and the GLM-5.1 / Nebius run were done on preview (results in
mctlhq/mctl-telegram#1088). Preview only; nothing here enables production.

Before the run:

- Set `audience.onlySenders` (one test sender) **before** `listening: true`.
  A real account has a backlog (service chats such as 777000); listening
  without the filter ingests it and spends managed jobs on it.
- A conversation in `taken_over` is ignored (`conversation not active: agent
  not invoked`). Release it by typing `/mctl continue <conversation_id>` in
  the owner's Saved Messages.
- Feed fixtures one at a time and wait for each job: a message that arrives
  while a job is pending is coalesced, not a new job.
- The per-peer send cap is `audit.PeerSendCap` (200 per hour per recipient,
  was 20 until #1119) and is a compile-time constant. It also throttles the
  test sender, so a 32-message run needs it.
- The target stays in `observe` with `send_enabled` off: every reply is held as
  `propose_reply` / `pending_approval` and nothing reaches the peer.

Budgets (preview server): per job `MANAGED_MAX_JOB_COST_USD`, per account per
UTC day `MANAGED_BUDGET_USD_PER_ACCOUNT_DAY` (preview 1.00), global per day
`MANAGED_BUDGET_USD_GLOBAL_DAY`, per account per month
`MANAGED_BUDGET_USD_PER_ACCOUNT_MONTH` (default 15.00). A reservation is taken
at claim and settled at completion.

Switching the pool worker model (Hetzner -> Nebius): in
`labs/agent-worker-managed-preview` change `AGENT_MODEL`,
`AGENT_OPENAI_BASE_URL` (`.../mctl-telegram/custom-<provider>/v1`), the
`...-openai` ExternalSecret `remoteKey` and `AGENT_CREDENTIAL_DOMAIN_ID` to a
dedicated key path (never share a key with another service). The owner writes
the Vault value; check it with a 1-token gateway call that prints only the HTTP
code: 200 with the bearer, 401 without. The Cloudflare custom provider must
already exist (`ai-gateway-custom-providers.json`).

Evidence (metadata only; draft bodies are encrypted and are not read):

- Outcome and latency: `agent_jobs` (`status`, `runtime`, `attempts`,
  `created_at`, `updated_at`).
- Cost and settlement: `agent_jobs.cost_usd` and `agent_usage` (every row
  `settled`, no held rows).
- Sends: `agent_actions.executed_tg_message_id` is null for every
  `propose_reply`.
- Isolation: switch a second account to `listening` on `runtime: own` and check
  its jobs stay `pending` with 0 attempts and no usage row, and that the pool
  worker makes no claim for it.
- `agent_sent_messages` is a marker of programmatic sends keyed by the
  sending account (it is swept by retention); it is not a log of agent
  actions.
- The AI Gateway keeps no logs by design, so there are no gateway logs.

After the run: set the target to `listening: false`, `paused: true`, turn its
send off, and leave the second account `own` with `listening: false`. Do not
approve or send the held replies in bulk.

---

<a id="mctlagentclaudeusagelimit"></a>
## MctlAgentClaudeUsageLimit — communication-agent model credential limit reached

The name is historical: the alert also covers the OpenAI runner, whose
`error_provider_429` subtype counts as `usage_limit`.

The deployed rule for this alert lives in the `mctl-gitops` copy of
`mctl-telegram-ops.yaml`; the copy in `deploy/alerts/mctl-telegram.rules.yaml`
is a non-deployed mirror kept only so this section's anchor is checked by
`runbook_links_test.go`.

### Symptom

- Alert `MctlAgentClaudeUsageLimit` fires with severity **warning** when
  `sum(increase(mctl_agent_claude_result_errors_total{class="usage_limit"}[15m])) > 0`.
- This is a presence test, not a rate threshold: any occurrence in the window
  fires it.
- The worker runs against a dedicated Claude credential domain
  (`AGENT_CREDENTIAL_DOMAIN_ID`, required by `cmd/agent-worker/main.go`'s
  `run()`), so a usage-limit error here means that isolated pool, not a
  shared or interactive one, is exhausted.
- `Worker.Loop` (`internal/agentworker/worker.go`) processes jobs
  sequentially, so once this fires every subsequent job for this worker
  replica hits the same wall until the quota window resets — this is not one
  job failing among many in-flight ones.

### Likely causes

- The dedicated credential's own usage limit, rate limit, quota, or credit
  balance was exhausted — `isUsageLimitSubtype`
  (`internal/agentworker/worker.go`) matches `usage_limit`, `rate_limit`,
  `quota`, `credit_balance`, or `insufficient_credits` in the CLI result's
  subtype.
- A burst of jobs (e.g. a test window opened with unexpectedly high traffic)
  consumed the pool faster than expected.
- The credential was rotated and the new one was not provisioned with
  sufficient quota before cutover.

### Diagnostic queries

Both classes of this counter are pre-created at zero when the registry is built
(issue #591), so these queries return `0` on an idle worker rather than "no
data".

Do not read a `0` here as proof that a worker is being scraped. `cmd/server`
shares the same registry constructor, so every API-server target exports these
children at zero too, and an unscoped query still answers `0` when every
agent-worker target has disappeared. To ask about the worker specifically,
scope by pod — the label this repository's own dashboards and the
`MctlAgentJobCostHigh` rule comment use to tell the two processes apart:

```promql
sum(mctl_agent_credential_domain{pod=~".*agent-worker.*"})
```

`mctl_agent_credential_domain` is set only in `cmd/agent-worker`'s startup path,
so a result here means a worker is being scraped. Read the empty case
carefully: it means no worker target matched *this selector*, which is usually
"no worker is scraped" but would also be true if the deployment were renamed.
Confirm against the scrape definition in mctl-gitops
(`bootstrap/templates/mctl-platform/mctl-telegram-agent-preview-monitor.yaml`)
before concluding there is a scrape outage. Scoping by `job` works today
(`job="labs-agent-worker-preview-base-service"`) but the job name is defined by
that VMServiceScrape, not by anything in this repository.

Confirm the alert is real and see how long it has been firing:

```promql
sum(increase(mctl_agent_claude_result_errors_total{class="usage_limit"}[15m]))
```

Rule out the non-quota class to make sure this is not a broader Claude
failure:

```promql
sum(increase(mctl_agent_claude_result_errors_total{class="other"}[15m]))
```

Identify which credential pool is affected — this worker replica's
configured domain:

```promql
mctl_agent_credential_domain
```

### Mitigation

1. Scale the affected account's worker Deployment to zero rather than letting
   `Worker.Loop` continue grinding against the exhausted pool — jobs stay
   durable (an unfinished claim is picked up by the visibility-timeout
   sweeper, `RequeueStaleAgentJobs`).
2. Confirm which credential domain is affected with the
   `mctl_agent_credential_domain` query above.
3. Wait for the quota window to reset, or provision a replacement credential
   with sufficient quota per the "Credential rotation" procedure above.
4. Scale the worker back up and verify with the diagnostic query above that
   the class stays at zero before resuming a test window.

### Escalation

- **Warning**: investigate within 1 business day unless it is blocking an
  active, intentional test window, in which case treat it as urgent for the
  duration of that window.
- Escalate to whoever owns the Claude credential/billing relationship if the
  pool is exhausted outside of an expected high-traffic period.

### Postmortem trigger

Open a postmortem if the quota exhaustion caused jobs to dead-letter
(`MctlAgentDeadLetter`) or blocked an owner-facing notification during an
active test window.

---

<a id="mctlagentpolicydenialratehigh"></a>
## MctlAgentPolicyDenialRateHigh — communication-agent policy-denial share high

The deployed rule for this alert lives in the `mctl-gitops` copy of
`mctl-telegram-ops.yaml`; the copy in `deploy/alerts/mctl-telegram.rules.yaml`
is a non-deployed mirror kept only so this section's anchor is checked by
`runbook_links_test.go`.

### Symptom

- Alert `MctlAgentPolicyDenialRateHigh` fires with severity **warning** when,
  for a single `reason` label, denials over 30 minutes exceed 20% of claimed
  agent jobs (`mctl_agent_jobs_total{status="processing"}`) in the same
  window, AND that reason's absolute denial count is at least 5 in the
  window. The alert carries the `reason` label. The floor is written `> 4`
  rather than `>= 5` because `increase()` extrapolates to a float, so a window
  holding exactly five denials can evaluate to slightly under 5; do not be
  surprised to see the rule fire on a value like 4.8.
- Aggregated by `reason` (the closed-set `policy.DenyCode`), not `surface`:
  `reason` is what determines the operator's first action.
- No metric counts allowed policy evaluations, so the claimed-job count is
  used as a proxy denominator for "opportunities to be denied", not an exact
  base rate.
- The ratio can legitimately exceed 1: `internal/agentapi/actions.go` and
  `internal/agent/executor/executor.go` count a denial from each policy
  evaluation, including redeliveries of the same job, so a worker hammering a
  paused account inflates the numerator above the claim count. That is the
  anomaly signal this alert is designed to catch, not a bug.
- The 20% threshold and the 5-denial floor are both provisional: no
  production baseline exists yet, because the agent runs guarded between test
  windows (see the four containment controls above). Re-derive both from the
  first week of real production data.

### Likely causes

- **Expected, system-working-as-designed denials**: `autopilot_paused` or
  `conversation_taken_over` for one or more accounts under an active guard —
  check whether this coincides with a deliberate pause or takeover.
  `source_message_superseded` is expected too: the sender edited or deleted a
  message after the agent started on it, and the draft was withdrawn (#949,
  #950). A sustained burst from one surface is worth a look, since it can mean
  edits or deletes are being misattributed. `intent_never` is expected as
  well: the model proposed a reply with an intent the account's assistant
  install puts in the never tier. A steady stream of them means the prompt
  and the install disagree about what the assistant may say. `audience_excluded`
  is expected too: a reply in a chat the install's audience scope leaves
  out, most often a peer removed from or added to contacts mid-conversation.
  `install_changed` follows an assistant install or switch: work claimed
  before it was refused. A burst right after an install is expected; a
  steady stream means installs are being applied repeatedly.
  `tool_not_allowed` (surface `tool_gate`) is a request to an agent API
  route serving a tool the job's assistant definition leaves out (#1041).
  The worker only registers the definition's tools, so even one means a
  worker or model reached a route outside them: a modified worker, a forged
  MCP config, or a worker older than the definition. Check the audit rows
  (`status = 'denied'`, `error = 'tool gate: tool_not_allowed'`) for the
  account and tool.
- **A new or runaway denial reason**: `global_kill`,
  `reply_contains_credentials`, `reply_contains_url`,
  `reply_contains_never_field`, or a spike of `unknown`
  (the `policy.DenyUnknown` fallback, which by construction means a code path
  went unmapped) each indicate something worth investigating rather than
  routine guarding.
- **Redelivery amplification**: a worker retrying the same job against a
  paused or blocked account repeatedly, inflating the ratio above what the
  claim count alone would suggest.

### Diagnostic queries

Denial share and count for the firing reason, over the alert's own window:

```promql
sum by (reason) (rate(mctl_agent_policy_denials_total[30m]))
  /
scalar(sum(rate(mctl_agent_jobs_total{status="processing"}[30m])) or vector(0))

sum by (reason) (increase(mctl_agent_policy_denials_total[30m]))
```

Break the denials down by call site to see where the decision was consumed:

```promql
sum by (reason, surface) (increase(mctl_agent_policy_denials_total[30m]))
```

Read the actual denial text (metadata only, not message content) for the
account(s) involved:

```sql
SELECT id, user_id, conversation_id, policy_reasons, created_at
FROM agent_actions
WHERE policy_reasons IS NOT NULL
ORDER BY created_at DESC
LIMIT 50;
```

### Mitigation

1. Identify the firing `reason` from the alert label and the query above.
2. If the reason is `autopilot_paused` or `conversation_taken_over`, this is
   the guarded system working as designed — confirm the pause/takeover was
   intentional and no action is needed beyond noting it.
3. If the reason is `global_kill`, `unknown`, `action_type_unrecognized`, or a
   content-safety denial (`reply_contains_credentials`,
   `reply_contains_url`, `reply_contains_never_field`), treat it as a defect signal: inspect the
   `agent_actions` rows above and, if the pattern is a redelivery loop against
   one account, pause that account's autopilot and investigate the retry
   source.
4. If `unknown` is firing, that specifically means a code path went unmapped
   in `policySurfaceForOwnerTool` or a similar dispatch — file it as a bug
   rather than treating it as routine denial volume.

### Escalation

- **Warning**: investigate within 1 business day, sooner if the reason is
  `unknown` or `global_kill`.
- Escalate to whoever owns the affected account's containment controls if the
  denial pattern suggests the account should be paused but is not.

### Postmortem trigger

Open a postmortem if a denial-rate spike traced back to an unmapped `unknown`
surface, or if it revealed that an account's autopilot pause was not actually
in effect when expected.

---

<a id="mctlagentjobcosthigh"></a>
## MctlAgentJobCostHigh — communication-agent spend per finished job high

The deployed rule for this alert lives in the `mctl-gitops` copy of
`mctl-telegram-ops.yaml`; the copy in `deploy/alerts/mctl-telegram.rules.yaml`
is a non-deployed mirror kept only so this section's anchor is checked by
`runbook_links_test.go`.

### Symptom

- Alert `MctlAgentJobCostHigh` fires with severity **warning** when total
  Claude spend divided by finished jobs over the last hour exceeds $0.10,
  AND total spend in the window exceeds $1.00 (the absolute-spend floor).
- The numerator (`mctl_agent_job_cost_usd_total`) includes both
  `result="success"` and `result="error"` spend, because
  `ClaudeInvoker.recordCost` (`internal/agentworker/claudeinvoker.go:197`)
  runs before the CLI result's `is_error` check (`:199`) — a job that fails
  after spending still reports its cost.
- The denominator is every **terminal** job status — `completed`, `ignored`,
  `failed`, `dead_letter` — so the ratio reads as dollars per job the agent
  *finished*. `ignored` counts: the agent deciding no reply is warranted is a
  normal outcome, and it costs money. Retries still raise the ratio, because a
  retry increments `processing`, which is not terminal and is not counted here.
- Until issue #596 the denominator was `completed` alone, on the argument that
  it read as dollars per *delivered* outcome. That argument was sound and its
  premise was false: `mctl_agent_jobs_total{status="completed"}` had never been
  incremented on this deployment, so the denominator was permanently absent,
  the ratio was `+Inf` on every evaluation, and the rule had degenerated into
  "hourly spend > $0.50".
- With nonzero spend and zero finished jobs in the window, the ratio still
  renders as `+Inf`, which compares true and fires the alert. This is
  deliberate: paying for nothing is worth a page.
- Both thresholds are **measured**, from 7.3 h of real data on 2026-09-09:
  $ per finished job ran p50 $0.0129 / p95 $0.0160 / p99 $0.0203, and hourly
  spend ran p50 $0.165 / p95 $0.400 / p99 $0.482. $0.10 per job is ~5x that
  p99; $1.00 per hour is ~2x. Re-derive after a full week, and after any
  change to guarded-mode traffic (`intent_allowlist`, `sender_allowlist`,
  listener scope) — those numbers describe one account's DM volume. If the
  operator sets `AGENT_MAX_BUDGET_USD` (a per-invocation CLI cap that
  aggregates nothing — never a substitute for this alert), keep the per-job
  threshold below that cap so the alert precedes the CLI's hard stop.

### Likely causes

- A retry storm: jobs failing and retrying repeatedly, each attempt spending
  without ever reaching a terminal status.
- A looping model burning tokens within a single job (the per-job
  `AGENT_MAX_BUDGET_USD` cap, if set, bounds this per invocation but not in
  aggregate).
- Genuinely higher-complexity conversations in the window driving up
  per-job cost without any malfunction.
- Very low volume of finished jobs in the window, making the ratio noisy —
  check the absolute-spend floor is also clearing before treating this as
  significant.

### Diagnostic queries

Spend per finished job and total spend, matching the alert's own
expression:

```promql
sum(increase(mctl_agent_job_cost_usd_total[1h]))
  /
(sum(increase(mctl_agent_jobs_total{status=~"^(completed|ignored|failed|dead_letter)$"}[1h])) or vector(0))

sum(increase(mctl_agent_job_cost_usd_total[1h]))
```

Split spend by result to see whether failed jobs are driving the cost:

```promql
sum by (result) (increase(mctl_agent_job_cost_usd_total[1h]))
```

Volume by status, to see whether jobs are failing/retrying instead of
finishing — and, since `ignored` normally dominates here, whether the mix
itself has shifted:

```promql
sum by (status) (increase(mctl_agent_jobs_total[1h]))
```

### Mitigation

1. Use the split-by-result query to confirm whether failed jobs are driving
   the cost. If so, this is likely a retry storm — check
   [`MctlAgentDeadLetter`](#communication-agent-operations) and the
   dead-letter handling procedure above.
2. Close the test window using the four containment controls (kill switch,
   listener, autopilot pause, worker replicas to zero) before touching
   credentials, per the Communication Agent operations section above.
3. If a single account or conversation is responsible for a disproportionate
   share, pause that account specifically rather than closing the whole
   window.
4. Re-derive the $0.10/job and $1.00/hour thresholds once a full week of data
   exists — the current values come from 7.3 h — and check the per-job one
   against `AGENT_MAX_BUDGET_USD` if set.

### Escalation

- **Warning**: investigate within 1 business day.
- Escalate to whoever owns the Claude credential/billing relationship if
  cumulative spend for the window is unexpectedly large in absolute terms.

### Postmortem trigger

Open a postmortem if the high-cost window traced back to a retry storm that
also produced dead-lettered jobs, or if spend continued after the test window
should have been closed.


<a id="mctlagentmanagedglobalcaphit"></a>
## MctlAgentManagedGlobalCapHit — managed global daily budget exhausted

### Symptom

- Alert `MctlAgentManagedGlobalCapHit` fires when
  `increase(mctl_agent_budget_exhausted_total{scope="global_day"}[15m]) > 0`:
  a managed claim found the global day budget durably exhausted (settled plus
  held usage).
- Every managed account with pending jobs is paused until the UTC day ends
  (`budget_paused_until`), and its owner is notified once. Messages are not
  dropped; jobs stay pending.

### Likely causes

- Genuine volume: many managed accounts or long conversations.
- A retry storm or a looping model spending within jobs.
- Reservation drift: `held` rows that were never reconciled still count
  against the budget.
- A cap set too low. The code default of `MANAGED_BUDGET_USD_GLOBAL_DAY` is
  `20.00`; tg-preview deploys `5.00`.

### Diagnostic queries

```promql
sum by (scope) (increase(mctl_agent_budget_exhausted_total[1h]))
sum by (scope) (increase(mctl_agent_budget_deferred_total[1h]))
sum by (model) (increase(mctl_agent_usage_cost_usd_total{runner="openai"}[24h]))
mctl_agent_usage_held_usd
mctl_agent_usage_held_rows
```

`mctl_agent_budget_exhausted_total` is durable exhaustion. In-flight
reservations alone only defer a claim (`mctl_agent_budget_deferred_total`,
no pause, no notification) and clear when the running jobs finish.

### Mitigation

1. Compare settled spend with `mctl_agent_usage_held_usd`. A large held value
   with little settled spend is drift, not spend: investigate the held rows
   before raising anything.
2. If spend is real and expected, wait for the UTC day to end; the pause lifts
   itself.
3. Raise `MANAGED_BUDGET_USD_GLOBAL_DAY` only after the owner agrees, through a
   reviewed mctl-gitops PR, never to silence the alert.
4. If spend is a storm, follow [Managed runtime rollback](#managed-runtime-rollback).

### Escalation

- **Warning**: investigate within 1 business day; the owner decides on any cap
  change.

<a id="mctlagentmanagedspendhigh"></a>
## MctlAgentManagedSpendHigh — managed OpenAI spend high

### Symptom

- Alert `MctlAgentManagedSpendHigh` fires when
  `increase(mctl_agent_usage_cost_usd_total{runner="openai"}[1h]) > 1.00`.
- This is a leading signal: it fires before the daily caps are reached.

### Likely causes

- A burst of managed traffic, or one account with a long conversation.
- A looping model: per-job spend is bounded by `MANAGED_MAX_JOB_COST_USD`
  and `AGENT_MAX_BUDGET_USD`, but retries multiply it.
- Wrong `MODEL_INPUT_USD_PER_MTOK` or `MODEL_OUTPUT_USD_PER_MTOK` on the
  worker, which skews the computed cost.

### Diagnostic queries

```promql
sum by (model) (increase(mctl_agent_usage_cost_usd_total{runner="openai"}[1h]))
sum by (direction, model) (increase(mctl_agent_usage_tokens_total[1h]))
sum by (status) (increase(mctl_agent_jobs_total[1h]))
mctl_agent_managed_accounts
```

### Mitigation

1. Check whether failed or retried jobs drive the spend (jobs by status).
2. If one account is responsible, switch it back to `runtime: own` or pause
   it; do not close the whole pool.
3. If the spend is unexplained, follow [Managed runtime rollback](#managed-runtime-rollback).

### Escalation

- **Warning**: investigate within 1 business day. Escalate to the owner if the
  hour's spend is near the global day cap.

<a id="mctlagentmanagedpoolworkerdown"></a>
## MctlAgentManagedPoolWorkerDown — managed pool worker down

### Symptom

- Alert `MctlAgentManagedPoolWorkerDown` covers preview. It fires when the
  preview server reports managed accounts and no `up` series of
  `labs-agent-worker-managed-preview-base-service` has been positive for 10
  minutes.
- Alert `MctlAgentManagedProdWorkerDown` covers production
  (`labs-agent-worker-managed-base-service`) and also links here.
- Managed accounts exist but nothing is claiming their jobs; jobs wait.

### Likely causes

- The worker is scaled to zero (`replicaCount: 0`), for example after a
  rollback that left accounts on `managed`.
- The pod is crash-looping: a bad `AGENT_POOL_MODE` or other env value
  (refuses to start), an expired or revoked pool token, or an unsynced
  ExternalSecret.
- `MANAGED_RUNTIME_ENABLED` is off, so the pool token is refused (401).

### Diagnostic queries

```promql
# preview
max(mctl_agent_managed_accounts{namespace="labs", service="labs-mctl-telegram-preview-base-service"})
up{namespace="labs", service="labs-agent-worker-managed-preview-base-service"}
# production
max(mctl_agent_managed_accounts{namespace="labs", service="labs-mctl-telegram-base-service"})
up{namespace="labs", service="labs-agent-worker-managed-base-service"}
```

Check the Argo CD Application, the pod state and the worker log for the
refusal reason. Check the ExternalSecrets for `SecretSynced`.

### Mitigation

1. If the worker is expected to run, fix the cause above. For an expired or
   revoked token, mint and roll a new one (see "Managed runtime: pool token").
2. If the pool was deliberately stopped, switch the accounts back to
   `runtime: own` so their jobs are not left waiting.

### Escalation

- **Preview (warning)**: investigate within 1 business day.
- **Production (critical)**: investigate at once; recruiters are not answered.

<a id="mctlagentmanagedaccountmonthcaphit"></a>
## MctlAgentManagedAccountMonthCapHit — managed account monthly budget exhausted

The thresholds of this and the next three alerts are proposed values, pending
the owner's decision D3 on mctlhq/mctl-telegram#334.

### Symptom

- Alert `MctlAgentManagedAccountMonthCapHit` fires when
  `sum(increase(mctl_agent_budget_exhausted_total{scope="account_month"}[15m])) > 0`.
- One account's settled plus held usage reached
  `MANAGED_BUDGET_USD_PER_ACCOUNT_MONTH`. Its jobs wait until the UTC month
  rolls over. Other accounts are not affected.

### Likely causes

- One account's real traffic over the month.
- Held rows counted against the budget without a confirmed cost. See
  [MctlAgentManagedUsageHeld](#mctlagentmanagedusageheld).

### Diagnostic queries

```promql
sum by (scope) (increase(mctl_agent_budget_exhausted_total[24h]))
mctl_agent_usage_held_usd
sum by (model) (increase(mctl_agent_usage_cost_usd_total{runner="openai"}[24h]))
```

### Mitigation

1. Separate real spend from held rows before anything else.
2. If the spend is real and expected, leave the account paused until the month
   rolls over, or switch it to `runtime: own`.
3. Raise the cap only after the owner agrees, through a reviewed mctl-gitops
   PR, never to silence the alert.

### Escalation

- **Warning**: investigate within 1 business day; the owner decides on any cap
  change.

<a id="mctlagentmanagedbudgetdeferredsustained"></a>
## MctlAgentManagedBudgetDeferredSustained — managed claims deferred for 30 minutes

### Symptom

- Alert `MctlAgentManagedBudgetDeferredSustained` fires when
  `sum(increase(mctl_agent_budget_deferred_total[15m])) > 0` holds for 30 minutes.
- A deferral means in-flight reservations alone used up a budget. It causes no
  pause and no notification, and it normally clears when the running jobs
  finish. Sustained deferral means that reservations are not clearing.

### Likely causes

- A job stuck in processing, which holds its reservation.
- A budget so close to its reservation size that one job fills it.

### Diagnostic queries

```promql
sum by (scope) (increase(mctl_agent_budget_deferred_total[1h]))
sum by (status) (increase(mctl_agent_jobs_total[1h]))
mctl_agent_usage_held_usd
```

### Mitigation

1. Find the scope that defers and check for a job stuck in processing.
2. If nothing is stuck, compare the cap with `MANAGED_MAX_JOB_COST_USD`. A cap
   change is the owner's decision.

### Escalation

- **Warning**: investigate within 1 business day.

<a id="mctlagentmanagedusageheld"></a>
## MctlAgentManagedUsageHeld — managed usage rows held

### Symptom

- Alert `MctlAgentManagedUsageHeld` fires when
  `max(mctl_agent_usage_held_rows) > 0` holds for 15 minutes.
- A held row is a reservation that ended without a settled cost report. It
  counts against the budget at its reserved amount.
- The gauge covers the current UTC day, so the alert resolves at the day
  rollover at the latest. That does not mean the row was reconciled.

### Likely causes

- A worker that died or was rolled during a job, before it reported the cost.
- A cost report refused by the server (see `ErrUsageConflict` and
  `ErrUsageCredential` in `internal/db/agent_usage.go`).

### Diagnostic queries

```promql
max(mctl_agent_usage_held_rows)
max(mctl_agent_usage_held_usd)
sum by (status) (increase(mctl_agent_jobs_total[1h]))
```

Read the worker log around the attempt for the failed report. Log lines carry
no message bodies.

### Mitigation

1. Identify the attempt and why its report did not arrive.
2. Compare the reserved amount with the provider's usage before you treat the
   amount as lost or as spent.
3. Do not edit `agent_usage` rows by hand to clear the alert.

### Escalation

- **Warning**: investigate within 1 business day. Escalate to the owner if held
  rows are what exhausted a budget.

<a id="mctlagentproviderratelimithigh"></a>
## MctlAgentProviderRateLimitHigh — provider rate limits failing agent jobs

### Symptom

- Alert `MctlAgentProviderRateLimitHigh` fires when more than 2 jobs in the last
  hour, and more than 20 percent of finished jobs, ended on a usage limit or an
  exhausted provider 429 retry loop.
- [MctlAgentClaudeUsageLimit](#mctlagentclaudeusagelimit) is the presence test
  for one such job. This alert is the rate.

### Likely causes

- Managed traffic above the provider limit of the key's quota domain.
- Another consumer of the same provider project, if the limit is shared at
  project level. That scope is unread (mctlhq/mctl-telegram#334, W5).

### Diagnostic queries

```promql
sum(increase(mctl_agent_claude_result_errors_total{class="usage_limit"}[1h]))
sum by (status) (increase(mctl_agent_jobs_total[1h]))
```

Check the Nebius console for the limit and the current usage of the project.

### Mitigation

1. Reduce the load: pause the account responsible, not the whole pool.
2. If the limit is too low for the expected traffic, the owner requests a
   higher one from the provider.

### Escalation

- **Warning**: investigate within 1 business day. Escalate to the owner if it
  persists for more than one hour of traffic.

---

<a id="mctltelegramnearcapacity"></a>
## MctlTelegramNearCapacity — session pool near capacity

### Symptom

- Alert `MctlTelegramPoolNearCapacity` fires with severity **warning** when
  `mctl_telegram_client_pool_size / mctl_telegram_pool_capacity > 0.85` for
  5 minutes.
- Alert fires with severity **critical** when the ratio exceeds **0.95** for
  2 minutes.
- Both alerts only fire when `mctl_telegram_pool_capacity > 0`. When
  `mctl_telegram_pool_capacity == -1`, the cap is disabled and these alerts
  will not fire.

### Likely causes

- Organic user growth: more users are using Telegram tooling concurrently
  than the current cap can accommodate.
- A previous scale-down reduced pod count without adjusting
  `TELEGRAM_MAX_SESSIONS`, leaving fewer total pool slots.
- A session leak: clients that should be removed from the pool are not being
  cleaned up by the pool GC goroutine.
- Cap is too low for the actual memory headroom available in the pod.

### Diagnostic queries

Current pool utilization ratio:

```promql
mctl_telegram_client_pool_size / mctl_telegram_pool_capacity
```

Absolute pool size and capacity:

```promql
mctl_telegram_client_pool_size
mctl_telegram_pool_capacity
```

Session lifecycle counters (connected vs. revoked):

```promql
rate(mctl_sessions_connected_total[5m])
sum(rate(mctl_sessions_revoked_total[5m])) by (reason)
```

### Mitigation

1. **Check whether the cap is intentionally enabled.** If
   `mctl_telegram_pool_capacity == -1`, the pool is uncapped. Do not proceed
   to raise `TELEGRAM_MAX_SESSIONS` without first deciding on a cap. Set an
   explicit cap, then re-evaluate whether HPA or a higher `TELEGRAM_MAX_SESSIONS`
   is appropriate.

2. **Verify RAM headroom before raising `TELEGRAM_MAX_SESSIONS`.** Use the
   3 MB-per-session planning figure from [docs/hpa.md](hpa.md). Consult the
   `TELEGRAM_MAX_SESSIONS` table in that document for recommended values per
   pod memory tier (256 MiB → 45, 512 MiB → 110, 1 GiB → 270). Do not raise
   the cap past what the pod memory limit can safely accommodate.

3. **Scale out via HPA.** If the Prometheus Adapter HPA is configured,
   confirm it is reacting. A target of 70% utilization is recommended; see
   [docs/hpa.md](hpa.md) for the Kubernetes HPA stanza.

4. **Raise `TELEGRAM_MAX_SESSIONS` on the Deployment** (Recreate restart):
   ```sh
   kubectl -n mctl-telegram set env deployment/mctl-telegram \
     TELEGRAM_MAX_SESSIONS=<new-value>
   ```
   Only do this after confirming RAM headroom as above.

5. **Critical severity.** If the critical alert fired, scale out immediately.
   New connections will be rejected once the pool is full, causing tool
   invocation errors that will trigger the `MctlTelegramToolAvailabilityFastBurn`
   alert. See [SloBurnRate](#sloburnrate).

### Escalation

- **Warning**: investigate within 30 minutes. No immediate page.
- **Critical**: page the mctl-telegram on-call immediately. Pool exhaustion
  causes user-visible tool failures.
- Escalate to the platform team if pod memory limits cannot be increased and
  more replicas are not available.

### Postmortem trigger

Open a postmortem if:
- The critical alert fires and pool exhaustion causes tool errors that
  consume more than 10% of the monthly error budget.
- The pool hit 100% utilization (pool_size >= pool_capacity) for any
  measurable duration.

---

<a id="mctltelegramfloodwaitspike"></a>
## MctlTelegramFloodWaitSpike — Telegram flood-wait rate spike

### Symptom

- Alert `MctlTelegramFloodWaitSpike` fires with severity **warning** when
  `sum(rate(mctl_telegram_flood_wait_events_total[5m])) > 0.5` per second for
  2 minutes.
- Alert fires with severity **critical** when the rate exceeds **2 events/s**
  for 2 minutes.
- Each FLOOD_WAIT_X event from Telegram is counted even if the subsequent
  retry succeeds. The `waited` label is `false` when the call was refused at
  once because the wait was too long to sleep on.

### Likely causes

- One or more MCP tools are generating excessive Telegram API calls, either
  due to a burst of user requests or a misbehaving client.
- A single high-volume user is invoking tools faster than Telegram's
  per-account rate limit allows.
- A load test or bot is targeting the MCP endpoint with no rate limiting on
  the client side.
- Telegram temporarily lowers rate limits during an incident on their side.

### Diagnostic queries

Identify which MCP tool is generating the most flood-wait events:

```promql
topk(5, sum by (tool) (rate(mctl_telegram_flood_wait_events_total[5m])))
```

Total flood-wait event rate across all tools:

```promql
sum(rate(mctl_telegram_flood_wait_events_total[5m]))
```

Correlate with tool invocation rate to find the offending tool:

```promql
sum(rate(mctl_tool_invocations_total[5m])) by (tool)
```

Which TL method draws the waits, and how long Telegram asks for:

```promql
sum by (method) (increase(mctl_telegram_flood_wait_seconds_count[1h]))
histogram_quantile(0.95, sum by (method, le) (rate(mctl_telegram_flood_wait_seconds_bucket[1h])))
```

Every FLOOD_WAIT on a pooled client is also logged at WARN as
`telegram flood wait`, with `user_id`, `method`, `peer_kind`
(`user`/`chat`/`channel`/`self`/`other`/`none`, never the peer id) and
`wait_seconds`. That covers waits the retry absorbed, not only exhausted ones,
and calls outside an MCP tool (background executor, agent listener). To find
the account and method behind a spike:

```sh
kubectl -n labs logs -l app.kubernetes.io/instance=labs-mctl-telegram \
    --since=1h --max-log-requests=10 \
  | grep '"telegram flood wait"' | jq -r '[.user_id, .method, .peer_kind] | @tsv' \
  | sort | uniq -c | sort -rn | head -20
```

A FLOOD_WAIT that `borrowWithRetry` waits out also shows up as tool latency:
`get_messages` p95 above 5s (`HighToolLatency`) with the same hours here is
Telegram's rate limit, not slowness in this service.

### Mitigation

1. **Warning severity.** The `borrowWithRetry()` function retries up to 3
   times, sleeping only on waits of 60 seconds or less that also fit the time
   the request has left. A longer wait is returned to the client at once as
   `flood_wait` with `retry_after_seconds`. Warning-level events may
   self-resolve without intervention.

2. **Identify the offending tool and user** using the queries above. If a
   single `user_id` is responsible, consider revoking their session or
   applying a stricter per-user rate limit.

3. **Reduce tool fan-out.** If the flood-wait is tied to a specific tool
   (e.g., `list_dialogs` called in tight loops), coordinate with the calling
   agent to add client-side backoff.

4. **Critical severity.** Tool invocations on the affected user's account
   will fail once retries are exhausted. Those failures count against the
   tool-availability SLO. Check [SloBurnRate](#sloburnrate).

5. If flood-wait pressure is coming from a bot scan, check
   [RateLimitSpike](#ratelimitspike) and consider IP-level blocking at the
   ingress layer.

### Escalation

- **Warning**: investigate within 1 hour if the rate does not self-resolve.
- **Critical**: page mctl-telegram on-call. Sustained critical-level
  flood-waits will exhaust tool-availability error budget.
- Escalate to Telegram if the flood-wait pattern is account-wide rather
  than isolated to specific tools — this may indicate a Telegram-side
  incident.

### Postmortem trigger

Open a postmortem if:
- A critical flood-wait spike lasts more than 30 minutes.
- The flood-wait spike causes tool-availability SLO fast-burn alert to fire.

---

<a id="mctltelegramoauthpendingstuck"></a>
## MctlTelegramOAuthPendingStuck — OAuth pending authorizations stuck

### Symptom

- Alert `MctlTelegramOAuthPendingStuck` fires with severity **warning** when
  `mctl_oauth_pending_auth_size > 100` for **15 minutes**.
- `mctl_oauth_pending_auth_size` is refreshed every minute by the OAuth
  server's background sampler.

### Likely causes

- **Sweeper goroutine stopped.** The OAuth server contains a background
  sweeper that removes expired pending auth flows. If the goroutine panicked
  or was not started, stale entries accumulate.
- **Telegram OIDC IdP is down.** Users start the authorization flow
  (`/oauth/authorize`) but Telegram cannot complete the callback
  (`/oauth/telegram/callback`), leaving flows in the pending map.
- **Bot scan against `/oauth/authorize`.** Automated scanners or bots
  initiating OAuth flows without completing them will grow the pending count.
- **Deployment with `UseDBForOAuth=true`.** In this mode pending flows are
  stored in the database. A stuck DB transaction or migration failure can
  prevent cleanup.

### Diagnostic queries

Current size of the pending auth map:

```promql
mctl_oauth_pending_auth_size
```

OAuth endpoint error rate (look for 5xx on the callback route):

```promql
sum(rate(mctl_http_requests_total{route="/oauth/telegram/callback",status_code=~"5.."}[5m]))
```

HTTP traffic to `/oauth/authorize` (detect bot scan):

```promql
sum(rate(mctl_http_requests_total{route="/oauth/authorize"}[5m])) by (status_code)
```

When `UseDBForOAuth=true`, run the following against the production database
to count recent pending flows:

```sql
SELECT COUNT(*) FROM oauth_pending_auth
WHERE created_at >= NOW() - INTERVAL '10 minutes';
```

### Mitigation

1. **Check pod logs for sweeper errors:**
   ```sh
   kubectl -n mctl-telegram logs -l app=mctl-telegram --since=20m \
     | grep -E 'oauth|sweeper|pending'
   ```

2. **Restart the pod** to clear the in-memory pending map. Trade-off: any
   users currently in the OAuth flow will have their flow interrupted and
   will need to restart the authorization.
   ```sh
   kubectl -n mctl-telegram rollout restart deployment/mctl-telegram
   ```

3. **If a bot scan is suspected**, check access logs for the
   `/oauth/authorize` route and coordinate with the platform team to apply
   IP-level blocking or CAPTCHA protection at the ingress.

4. **If Telegram IdP is down**, monitor Telegram's status page. The pending
   flows will time out naturally once the sweeper runs. The alert will clear
   once the map drains below 100 after the sweeper catches up.

5. **`UseDBForOAuth=true` mode:** After a pod restart, verify the DB count
   from the query above is decreasing. If rows are not being deleted, inspect
   DB connection health and migration state.

### Escalation

- **Warning**: investigate within 30 minutes. If a bot scan is identified,
  escalate to the platform/security team immediately.
- Escalate to the platform team if the OAuth server restart does not clear
  the count and the DB query shows no cleanup activity.

### Postmortem trigger

Open a postmortem if:
- The OAuth pending map grows to over 1 000 entries, suggesting active
  abuse or a prolonged sweeper outage.
- The stuck pending state prevents legitimate users from completing OAuth
  authorization for more than 30 minutes.

---

<a id="oauthclientregistrations"></a>
## Rejected dynamic client registrations (issue-668)

No dedicated alert ships with this yet — see design.md's Out-of-scope note;
a baseline is needed before choosing thresholds. This section documents what
is available today.

Every `POST /oauth/register` call now reaches a terminal outcome logged as a
single `oauth: client_registration audit` line and counted in
`mctl_oauth_client_registrations_total{outcome,reason}`:

- `outcome` is one of `accepted`, `rejected`, `rate_limited`, `error`.
- `reason` is a closed, compile-time token set: `ok`, `rate_limited`,
  `malformed_body`, `no_redirect_uris`, `too_many_redirect_uris`,
  `redirect_uri_too_long`, `redirect_scheme_not_allowed`,
  `redirect_host_not_allowed`, `redirect_userinfo`, `redirect_backslash`,
  `redirect_unparseable`, `persist_failed`, `redirect_not_on_dcr_list`.
  Neither label is ever a client-supplied string, so the series count is
  bounded.

`redirect_not_on_dcr_list` means a registration named at least one URI on
`OAUTH_DCR_REDIRECT_URIS` together with one that is not; such a set is refused
whole. An `accepted` line carries `dcr_allowlisted=true` when the registration
went through that exact list (the Cloudflare MCP portal in automatic mode)
rather than the implicit-host path. If the portal's registration is refused,
compare the `redirect_host` on the rejection with the list: the portal's
dashboard callback embeds the account id and the portal server id, and each
must be listed byte for byte.

A rejection's log line also carries `client_name`, `user_agent`, and — only
when the refusal concerns a redirect URI — `redirect_scheme` and
`redirect_host` (never the full URI, its path, or its query string). A
rate-limited attempt carries neither the caller's IP nor `client_name`.

Rejected registrations are deliberately **not** written to `audit_logs`:
`/oauth/register` is unauthenticated and has no `user_id` to key a
hash-chained row on. See design.md's Alternatives section.

Useful queries:

```promql
sum(rate(mctl_oauth_client_registrations_total{outcome="rejected"}[15m])) by (reason)
```

```sh
kubectl -n mctl-telegram logs -l app=mctl-telegram --since=1h \
  | grep 'oauth: client_registration audit' | grep 'outcome=rejected'
```

A sustained run of `redirect_scheme_not_allowed` or
`redirect_host_not_allowed` from one `client_name`/`user_agent` is a client
whose redirect URI the current policy refuses — see the issue's own open
question about RFC 8252 §7.1 private-use schemes before changing that
policy. A regression in `validateRedirectURIShape`/`validateImplicitRedirectURI`
that starts refusing every client would show up as `accepted` dropping to
near zero while `rejected` climbs — that is the case this counter exists to
catch quickly.

---

<a id="connectfirstcall"></a>
## Connect first-call funnel (issue #960)

`mctl_connect_first_call_total{client,outcome,reason}` answers, for every
OAuth `authorization_code` grant, whether the same user and client then made
a successful MCP call: a `tools/list` answered, or a `tools/call` that did
not come back `isError`. A connector that is granted a token and never uses
it is the shape of the 2026-10-30 "action discovery failed" failure, where
ChatGPT got a token and then posted to `/` instead of `/mcp`.

- `client` comes from the redirect URI: `claude`, `chatgpt`, `portal` (the
  Cloudflare MCP portal, `mcp.mctl.ai` and its `dash.cloudflare.com` callback)
  or, for a loopback redirect, `codex`, `claude_code` or `local_agent` by
  registered name. `other` is the rest. A registered name is self-declared and
  only separates loopback clients. Rows and series from before this split carry
  `other` for all of these, so compare only `claude` and `chatgpt` across it.
  No client id or user id is ever a label.
- `outcome="ok"`: a successful call within 1 hour of the grant.
- `outcome="none_within_window"`: none within 1 hour. A call that
  comes later does not change it. The window was 5 minutes before
  mctl-telegram#1657: a working client need not call right after it
  connects, so a short window reported healthy connects.
- `outcome="unknown"`: the process could not observe the answer, and
  `reason` says why. `insert_error` means the grant's row could not be
  written. `restart` means it was granted before the current process
  started: a close that failed in the previous process left no trace.
  `close_error` means a close failed while the row's window was open.
  `unknown` is never folded into `none_within_window`.

The unit counted is a connection attempt. A re-authorization by the same
user and client while their earlier grant is still open joins it and adds
nothing to the counter. The window stays anchored at the first grant, so a
client that re-authorizes in a loop is still judged once an hour; a call that
comes more than an hour after that first grant does not close it, however
recent the last re-authorization was. A grant is never joined to a row from
before the current process started.

Each attempt is a row in `connect_first_call`, so the correlation survives a
restart. The first successful call closes it with
`UPDATE ... WHERE outcome IS NULL RETURNING`, so a concurrent call or a retry
cannot count twice. A reconciler inside the server runs every minute. It
classifies rows whose window ended more than a minute ago (the grace for a
close still in flight) and deletes classified rows after 7 days. The counter
is incremented once per row, when its outcome is decided. A row left open
across a restart can still be closed by a call inside its window; otherwise
it is classified `unknown/restart` once that window has ended. Self-connect
(`/telegram/connect`) is not recorded: it is the browser's own sign-in, not a
connector.

`mctl_connect_first_call_errors_total{op}` (`insert`, `close`, `classify`,
`sweep`) counts store errors. A non-zero `classify` rate means outcomes are
waiting, not lost: open rows stay open until a pass succeeds.

```promql
# Share of grants with no successful call within 1 hour, per client
sum by (client) (increase(mctl_connect_first_call_total{outcome="none_within_window"}[6h]))
/
sum by (client) (increase(mctl_connect_first_call_total{outcome=~"ok|none_within_window"}[6h]))
```

Unknown outcomes stay out of both sides of that ratio. Watch them separately:
a sustained `unknown` share says the funnel is blind, not that clients are
healthy. To find the grants behind a spike, read the table, not the logs:

```sql
SELECT client, outcome, reason, granted_at, classified_at
FROM connect_first_call
WHERE granted_at > now() - interval '6 hours'
ORDER BY granted_at DESC;
```

---

<a id="loginpathsignals"></a>
## Login-path signals (issue #960, signals 2-4)

Three counters make the rest of a real user's login path visible without a
synthetic login. Every label is a closed set, primed at 0 on start, so the
first occurrence registers in `increase()`.

**Rejected OIDC returns.**
`mctl_login_callback_rejected_total{route,reason}` counts the browser coming
back from Telegram and being turned away. `route` is `oauth_callback`
(`/oauth/telegram/callback`, connectors and enable_access) or `connect_done`
(`/telegram/connect/done`, self-connect). `reason` is the same value the
`oauth: callback request rejected` and `connect: request rejected` log lines
carry: `missing_state`, `missing_code`, `oidc_error` (the user cancelled or
Telegram refused), `unknown_state` (a reused or never-issued link),
`expired_state`, `exchange_failed` (the server-side token exchange with
Telegram failed) and `prefetch_refused` (a browser or crawler prefetch,
answered 204 and harmless). A self-connect link reopened in a browser that is
already connected is redirected to `/telegram/connect/manage`; that is not a
rejection and is not counted.

```promql
sum by (route, reason) (increase(mctl_login_callback_rejected_total{reason!="prefetch_refused"}[1h]))
```

The canary's `callback_unknown_state` probe sends one never-issued state to
`/oauth/telegram/callback` on every run, so `oauth_callback/unknown_state`
has a floor of one per canary run (six an hour at `*/10`); read it above that
floor. A rise in `exchange_failed` points at Telegram's token endpoint or our
JWKS fetch. A rise in `unknown_state` beyond the canary floor, with no
matching rise in grants, is users reopening old sign-in links.

**MCP on the bare origin.** `mctl_root_mcp_requests_total{method,ua_family}`
counts requests on `/` that are served as MCP rather than as the landing page:
a client configured with `https://<host>` instead of `https://<host>/mcp`
(mctl-telegram#957). `method` is `GET` (the SSE stream), `POST`, `DELETE` or
`other`; `ua_family` is `claude`, `chatgpt`, `perplexity`, `canary` or
`other`, matched on the User-Agent and never trusted for anything else. The
canary's `mcp_root` probe makes one `POST/canary` per run, so exclude it:

```promql
sum by (ua_family) (increase(mctl_root_mcp_requests_total{ua_family!="canary"}[24h]))
```

Non-zero means real connectors still use the bare origin; the alias is
keeping them working.

**Login flows started and finished.** `mctl_login_flow_started_total{method}`
counts enable_access login flows launched (`code` for phone, `qr`), next to
the existing `mctl_login_flow_total{method,result}`. Every launched flow
finishes exactly once, so the difference over a window is flows a restart cut
off. Both counters are primed at 0 for every method and result, so the
subtraction below keeps a method that had no finished flow in the window. `mctl_login_flow_total` now reports a QR login that Telegram confirmed
but whose session connect did not finish in time as `result="stalled"`
(previously folded into `error`). Together with
`mctl_login_phone_step_total{result="timeout"}` for the phone side, this
covers started, succeeded (`ok`), stalled and abandoned for both methods.

```promql
sum by (method) (increase(mctl_login_flow_started_total[1h]))
- sum by (method) (increase(mctl_login_flow_total[1h]))
```

---

<a id="jwtfailures"></a>
## JwtFailures — authentication failure spike

### Symptom

- No dedicated alert rule fires for JWT failures by default, but a spike in
  `mctl_auth_failures_total` will surface in the SLO burn-rate alerts if
  failures reach tools that are counted in the tool-availability SLI.
- Operationally monitor: `rate(mctl_auth_failures_total[5m]) > 0` as an ad
  hoc query during incidents.
- `mctl_auth_failures_total` is labeled by `reason` and `provider`.

### Likely causes

- **`jwt_expired`**: Caller's token has expired. Normal at low rates;
  a spike indicates a misconfigured token TTL or a client not refreshing
  tokens.
- **`jwt_invalid_signature`**: The signing key used to generate the token
  does not match the key currently configured in the server. Often caused by
  a JWT secret rotation that was not propagated to all pods simultaneously.
- **`jwt_invalid_issuer`**: The `iss` claim in the token does not match the
  server's expected issuer value (`OAUTH_JWT_ISSUER` env var).
- **`jwt_missing_audience` / `jwt_wrong_audience`**: The `aud` claim is
  absent or does not match the server's audience (`OAUTH_JWT_AUDIENCE` env
  var).
- **`bearer_scheme_error`**: The `Authorization` header is malformed —
  missing the `Bearer ` prefix or the header is absent entirely.
- **`token_revoked`**: The token verified but its `jti` (or its account /
  origin anchor) is on the revocation list — an operator's
  `revoke_worker_token` / device eviction doing its job. A daemon looping
  here has been evicted and needs a new credential, not a retry.
- **`profile_denied`**: Not a failed verification. The token is valid but
  carries a tool profile (`prf`), and profiled credentials are admitted
  only on the MCP endpoint, so every other route answers 403 (see
  [Client tool profiles](#client-tool-profiles)). A spike means a bound
  client is calling `/api/*` or the manage page, which is the client's
  bug, not ours.
- **`unverifiable`**: Nothing was decided about the token: the revocation
  list, the user row or the signing keys could not be read. Answered with
  503 and `Retry-After`, not 401. Check the database first.
- **`other`**: Catch-all for unexpected validation errors; check pod logs.
- **Provider context:** `provider` label values are `local-jwt`,
  `shared-hmac`, and `local-dev`.

### Attribution (issue-668)

The `auth failed` WARN line itself now carries more than `err`:
`edge_request_id` and `edge_route` (from `Cf-Ray`/`Cf-Worker`, `direct` when
neither header is present) and the chi route pattern in `route`, on every
failure. When the failure happened *after* the token's HMAC signature
verified — expired, wrong issuer, wrong audience, revoked — it additionally
carries `sub`, `client_id`, `jti` and `exp`, taken from the token's own
claims and omitting any the token did not carry. A token that fails at or
before the signature check (malformed JWT, bad signature, malformed payload,
non-Bearer scheme) NEVER carries any of the four: that payload is
unauthenticated attacker-controlled input, and logging claims from it would
turn the log into a write channel for whoever sends the token. `sub` /
`client_id` / `jti` / `exp` are not treated as sensitive by the redacting
slog handler — they are identifiers this service itself minted and signed,
not secrets — see the comment in `internal/audit/redact.go`. No new counter:
`mctl_auth_failures_total{reason,provider}` is unchanged.

### Diagnostic queries

Auth failure rate by reason and provider:

```promql
sum(rate(mctl_auth_failures_total[5m])) by (reason, provider)
```

Top failure reasons:

```promql
topk(5, sum(rate(mctl_auth_failures_total[5m])) by (reason))
```

Failure rate for JWT signature/expiry reasons specifically:

```promql
sum(rate(mctl_auth_failures_total{reason=~"jwt_invalid_signature|jwt_expired"}[5m])) by (provider)
```

### Mitigation

1. **`jwt_invalid_signature` spike** indicates a secret rotation issue.
   - For `local-jwt` provider: the server uses `OAUTH_JWT_SIGNING_KEY`
     (preferred) or `OAUTH_JWT_SECRET` (deprecated fallback). Ensure the
     new key is deployed to **all** pods before rotating the issuing
     service's key. Preserve the workload's `Recreate` strategy and complete
     the replacement before rotating the issuer.
   - For `shared-hmac` provider: `OAUTH_JWT_SECRET` must match between the
     token issuer and the mctl-telegram server. Redeploy both in the same
     release.

2. **`jwt_expired` spike**: investigate whether client token TTL
   configuration has changed, or whether a clock skew exists between token
   issuer and server. Check NTP sync on both sides.

3. **`jwt_invalid_issuer` / audience failures**: check `OAUTH_JWT_ISSUER`
   and `OAUTH_JWT_AUDIENCE` environment variables are consistent with the
   values embedded in issued tokens.

4. **`bearer_scheme_error` spike**: usually a misconfigured calling client.
   Identify the caller from pod logs (search for `bearer_scheme_error` in
   structured slog output) and fix the client's `Authorization` header
   construction.

5. **Sustained high failure rates** that cause 401 responses at scale do not
   count against any availability SLO: the tool-availability SLI excludes
   them (unauthenticated requests are rejected before a tool is invoked), and
   the OAuth burn-rate rules count only `status_code=~"5.."`, so authn-driven
   401s from the token endpoint never burn that budget either. Treat a 401
   spike as a client-misconfiguration or attack signal, not an SLO event;
   investigate the failure reason directly rather than waiting on burn alerts.

### Escalation

- If `jwt_invalid_signature` or `jwt_expired` spikes to >10% of all
   requests and a secret rotation is not in progress, page the
   mctl-telegram on-call — the key material may have been corrupted or
   leaked.
- Escalate to the security team if `jwt_invalid_signature` failures persist
  after confirming the deployed key is correct (possible token forgery
  attempt).

### Postmortem trigger

Open a postmortem if:
- A JWT secret rotation causes a user-visible outage lasting more than 5
  minutes.
- `jwt_invalid_signature` failures are confirmed to be caused by an
  unauthorized key (security incident).

---

<a id="telegramclienterrors"></a>
## TelegramClientErrors — Telegram client error rate spike

### Symptom

- No dedicated alert rule is wired by default; this metric is a raw signal
  used for triage during pool-related or flood-wait incidents.
- `mctl_telegram_client_errors_total` is a plain Counter with no labels. It
  counts every Telegram MTProto client goroutine exit with a non-context-canceled
  error.
- A rising rate indicates that live client goroutines are crashing or
  disconnecting unexpectedly.

### Likely causes

- Telegram data center connectivity issues causing MTProto connections to
  drop.
- MTProto authentication key invalidation (Telegram revoked the session
  server-side).
- Telegram server returning unhandled error codes that cause the `gotd/td`
  client goroutine to exit.
- Resource exhaustion on the pod (OOM, file descriptor limit) causing
  connection failures.
- Network policy change blocking egress to Telegram data centers (ports 443
  and 80 to `149.154.0.0/16` and `91.108.0.0/14`).

### Diagnostic queries

Rate of Telegram client errors:

```promql
rate(mctl_telegram_client_errors_total[5m])
```

Correlate with pool size (client errors reduce the pool):

```promql
mctl_telegram_client_pool_size
```

Session revocation rate (client errors often trigger revocations):

```promql
sum(rate(mctl_sessions_revoked_total[5m])) by (reason)
```

To retrieve the actual error category, inspect pod logs for the structured
slog warning emitted on each client exit:

```sh
kubectl -n mctl-telegram logs -l app=mctl-telegram --since=10m \
  | grep 'telegram client exited' \
  | jq -r '{user_id, err}'
```

The log line has the form:

```json
{"level":"WARN","msg":"telegram client exited","user_id":"...","err":"..."}
```

### Mitigation

1. **Isolated error for a single user**: the pool will remove the failed
   client and the user will receive an error on next invocation. This is
   self-healing; the client is re-established on the next `Borrow()` call.

2. **Sustained error rate affecting many users**: check pod logs for
   recurring `err` values. If the error is a Telegram connectivity issue
   (e.g., `EOF`, `connection reset by peer`), check network egress from the
   pod to Telegram data centers:
   ```sh
   kubectl -n mctl-telegram exec deploy/mctl-telegram -- \
     nc -zv 149.154.167.51 443
   ```

3. **Auth key invalidation (`AUTH_KEY_UNREGISTERED`)**: the session is
   permanently broken and must be revoked. The user must re-authorize via
   the OAuth flow. Check whether a bulk Telegram session invalidation
   occurred.

4. **OOM / fd exhaustion**: check pod memory usage and `kubectl describe`
   for OOMKilled events. Reduce `TELEGRAM_MAX_SESSIONS` or scale out.

### Escalation

- Escalate to the platform team if Telegram DC connectivity is interrupted
  for all pods simultaneously (network policy regression).
- Escalate to Telegram support if `AUTH_KEY_UNREGISTERED` errors affect
  a large fraction of sessions simultaneously (Telegram-side mass revocation).

### Postmortem trigger

Open a postmortem if:
- Telegram client errors cause a measurable reduction in `mctl_telegram_client_pool_size`
  (>5% of pool) and tool failures exceed the fast-burn SLO threshold.
- Connectivity to Telegram DCs is interrupted for more than 5 minutes.

---

<a id="ratelimitspike"></a>
## RateLimitSpike — HTTP rate-limit event spike

### Symptom

- No dedicated alert rule is wired by default. Monitor this metric during
  traffic incidents or bot-scan investigations.
- `mctl_rate_limit_events_total` counts HTTP 429 responses, labeled by
  `identity_kind`: `user` (authenticated — bucketed by `identityKey()`, which
  prefers the JWT subject, then the GitHub login, then the numeric user ID) or
  `anon` (unauthenticated — all such requests share a single global token
  bucket, not per-IP buckets).
- A spike in `anon` rate-limit events typically indicates a bot scan or DDoS
  attempt. A spike in `user` events indicates one or more authenticated
  callers exceeding per-user request budgets.

### Likely causes

- **`anon` spike**: bot scan, vulnerability scanner, or load test targeting
  the service from unauthenticated endpoints.
- **`user` spike**: a misbehaving or misconfigured MCP client sending too
  many requests. May also indicate an agent loop that is not respecting
  backoff signals.
- **`anon` spike coinciding with `mctltelegramoauthpendingstuck`**: bots
  targeting `/oauth/authorize` will generate both `anon` rate-limit events
  and pending OAuth flows. Check [MctlTelegramOAuthPendingStuck](#mctltelegramoauthpendingstuck).

### Diagnostic queries

Rate-limit event rate by identity kind:

```promql
sum(rate(mctl_rate_limit_events_total[5m])) by (identity_kind)
```

Overall HTTP request rate (for context):

```promql
sum(rate(mctl_http_requests_total[5m])) by (route, status_code)
```

Break the 429s down by identity kind (`anon` vs `user`):

```promql
sum(rate(mctl_rate_limit_events_total[5m])) by (identity_kind)
```

Note: 429 responses are not structured-logged with a `user_id`, and
`mctl_rate_limit_events_total` carries only the `identity_kind` label — it
cannot attribute a spike to a single user. To pin down a specific abusive
caller, correlate the request-path audit logs (which do carry `user_id`)
over the same window.

### Mitigation

1. **`anon` spike from a specific IP range**: coordinate with the platform
   team to apply IP-level blocking at the ingress (nginx / cloud load
   balancer WAF rules). Rate-limiting at the application layer is a last
   resort.

2. **`user` spike from a specific caller**: identify the offending
   `telegram_id` via `list_telegram_identities`. Contact the user or, if the
   behavior is abusive, revoke their session with the admin-only
   `revoke_telegram_session` MCP tool (requires the `admin:users` scope).
   There is no REST admin endpoint; it is an MCP `tools/call` against the
   `/mcp` endpoint (after the standard `initialize` handshake):
   ```sh
   curl -X POST https://tg.mctl.ai/mcp \
     -H "Authorization: Bearer <admin-token>" \
     -H "Content-Type: application/json" \
     -H "Accept: application/json, text/event-stream" \
     -H "Mcp-Session-Id: <id from initialize>" \
     -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"revoke_telegram_session","arguments":{"telegram_id":<id>}}}'
   ```

3. **The rate limiter is protecting the Telegram pool.** High `anon` or
   `user` rate-limit events at the HTTP layer mean the pool is protected;
   do not lower the rate-limit thresholds without understanding the traffic
   source.

4. **Sustained `anon` flood coinciding with OAuth pending stuck**: prioritize
   fixing the bot scan first (ingress block) before restarting the OAuth
   server, to avoid the pending map refilling immediately after restart.

### Escalation

- Escalate to the platform/security team for any `anon` spike that persists
  for more than 10 minutes and cannot be attributed to a known load test.
- Escalate to the mctl-telegram on-call if legitimate authenticated users are
  being incorrectly rate-limited (confirmed via support reports or a `user`
  spike with no matching abuse pattern). Note: HTTP 429s are emitted by the
  pre-tool middleware and never increment `mctl_tool_invocations_total`, so a
  rate-limit spike does not register as tool-availability SLO burn — judge
  user impact from the 429 rate and reports, not the burn-rate alerts.

### Postmortem trigger

Open a postmortem if:
- An `anon` spike causes authenticated users to experience degraded
  availability due to shared infrastructure resource contention.
- Rate-limit configuration is found to be incorrect (e.g., thresholds too
  low, causing legitimate traffic to be throttled).

---

<a id="sloburnrate"></a>
## SloBurnRate — SLO error-budget burn-rate alerts

### Symptom

One or more of the following multi-window burn-rate alerts fire:

| Alert | Severity | Window | Threshold |
|-------|----------|--------|-----------|
| `MctlTelegramToolAvailabilityFastBurn` | critical (page) | 1h | error rate >7.2% |
| `MctlTelegramToolAvailabilitySlowBurn` | warning (ticket) | 6h | error rate >3.0% |
| `MctlTelegramOAuthAvailabilityFastBurn` | critical (page) | 1h | error rate >1.440% |
| `MctlTelegramOAuthAvailabilitySlowBurn` | warning (ticket) | 6h | error rate >0.600% |
| `MctlTelegramSessionBorrowFastBurn` | critical (page) | 1h | error rate >14.4% |
| `MctlTelegramSessionBorrowSlowBurn` | warning (ticket) | 6h | error rate >6.0% |

Fast-burn (page severity) means 14.4x the allowed burn rate — at that rate
the full 30-day error budget is exhausted in about 2 days (30d / 14.4 ≈ 50
hours). The 1h alert window is what makes it page-worthy: it catches the
burn early, long before the budget is gone. Slow-burn (ticket severity)
means 6x — the 30-day budget is exhausted in about 5 days (30d / 6).

### Likely causes

- **MctlTelegramToolAvailabilityFastBurn/SlowBurn**: Telegram client errors
  (see [TelegramClientErrors](#telegramclienterrors)), pool exhaustion
  (see [MctlTelegramNearCapacity](#mctltelegramnearcapacity)), or
  flood-wait retries exhausted (see [MctlTelegramFloodWaitSpike](#mctltelegramfloodwaitspike)).
- **MctlTelegramOAuthAvailabilityFastBurn/SlowBurn**: OAuth server errors (500s on
  `/oauth/token` or `/oauth/telegram/callback`). Check the OAuth pending
  state (see [MctlTelegramOAuthPendingStuck](#mctltelegramoauthpendingstuck))
  and JWT failures (see [JwtFailures](#jwtfailures)).
- **MctlTelegramSessionBorrowFastBurn/SlowBurn**: Session store errors, database
  connectivity failures, or session corruption. TTL expirations
  (`expired_idle`, `expired_absolute`), calls with no connected account
  (`no_session`), Telegram replies over a working session (`flood_wait`,
  `call_error`) and the canary's own borrows (`traffic="canary"`) are
  excluded from the SLI denominator.

### Diagnostic queries

MCP tool availability error rate (1h window), the same ratio the alert
evaluates. `caller_error` and `no_session` calls and the canary's own calls
are outside it (see `docs/slo.md`, "Exclusions"), so a query without these
filters reads something other than what the alert reads:

```promql
sum(rate(mctl_tool_invocations_total{status="error",traffic!="canary"}[1h]))
/
sum(rate(mctl_tool_invocations_total{status=~"ok|error",traffic!="canary"}[1h]))
```

Caller errors by tool, to tell a confused client from a broken service:

```promql
sum(rate(mctl_tool_invocations_total{status="caller_error"}[5m])) by (tool)
```

Tool error rate broken down by tool:

```promql
sum(rate(mctl_tool_invocations_total{status="error"}[5m])) by (tool)
```

#### Tool-call error breakdown (mctl-telegram#696)

`mctl_tool_invocations_total{tool,status="error"}` says *that* a tool
failed; it does not say why. `mctl_tool_call_errors_total{tool,reason}`
adds the classification — a closed, compile-time reason set (`auth_required`,
`scope_denied`, `profile_denied`, `invalid_argument`, `mode_unsupported`, `refused`,
`rate_limited`, `not_found`, `confirmation_rejected`, `telegram_error`,
`bridge_error`, `store_error`, `encode_failed`, `handler_error`, `panic`,
`media_capacity`,
`unknown`, plus the JSON-RPC-only `tool_not_found`, `unparsable_message`,
`capability_disabled`, `jsonrpc_error`) — recorded for every tools/call
failure, including the early-return paths that used to leave no audit row
at all (`internal/mcp/record.go`).

Break down failures by reason, across all tools:

```promql
sum by (tool, reason) (rate(mctl_tool_call_errors_total[5m]))
```

Isolate a suspected scope-change regression:

```promql
sum(rate(mctl_tool_call_errors_total{reason="scope_denied"}[15m])) by (tool)
```

The corresponding Loki lines: `mcp tool call` at WARN carries `tool`,
`user_id`, `status`, `reason` (plus `peer`/`call_path`/edge fields when
present) for any call that resolved a handler and failed; `mcp jsonrpc
error` at WARN carries `mcp_method`, `tool`, `jsonrpc_code`, `reason`,
`user_id` for a tools/call that mcp-go rejected before a handler ever ran
(unknown tool, unparsable body, disabled capability). Neither line ever
carries raw tool arguments, message text or an unredacted peer.

**Caveat:** unlike the zero-baselined agent counters elsewhere in this
registry, `mctl_tool_call_errors_total` is **not** pre-created at zero —
`internal/metrics` does not know the tool list, and the full cross product
(~36 tools × ~18 reasons) would be several hundred mostly-zero series. A
`(tool, reason)` pair's series does not exist until its first occurrence,
so `increase()` over a window that starts before that first occurrence
under-counts by exactly the samples before the series existed — in
practice, the *first* occurrence of a new `(tool, reason)` pair is never
visible to `increase()`, only to the running counter value and to the Loki
lines above. Prefer `sum by (tool, reason) (rate(...))` for a live view; do
not rely on `increase()` alone to catch a brand-new failure mode's first
occurrence.

**Why the two families deliberately disagree.**
`mctl_tool_call_errors_total` counts every `tools/call` failure, including
client faults and the JSON-RPC rejections that never resolve a handler.
`mctl_tool_invocations_total{status="error"}` (the availability SLO input;
`status` is `ok`, `error`, `caller_error` or `no_session`, and only the first
two enter the SLI) counts only records staged by a handler's own
`Server.audit` call, and of those not the ones Telegram refused as the
caller's mistake, which are `caller_error` (as are a peer missing from a
successfully read dialog list of the 200 most recent chats, a message id that is missing or belongs to
another chat, and a `file_url` its own server answers with a 4xx), nor calls
by a user with no
connected account, which are `no_session`. Records
synthesized by `flushRecordedCall` — every Rule 1 appended error record, every
Rule 2 record (a failure that never reached `Server.audit`) and every Rule 3
record (an unaudited success) — never feed the SLO pair, whatever their
reason. Neither do refusals staged through `Server.auditRefusal` (the per-peer
`:rate_limited` refusals, the "no active session" `rows == 0` paths, write-gate
blocks, demo-reviewer account guards, device-ownership refusals, `get_media`
confirmation/ref refusals and `provision_local_account` refusals): they
are audited as `error` with their reason, but a client tripping a policy limit
does not burn the availability SLO. The reason-error counter therefore runs **higher** than the SLO
numerator, permanently; a difference is not a lost sample. Server faults are
visible in `mctl_tool_call_errors_total` and through the
`MctlToolHandlerFaults` alert, not in the availability SLO.

**Row volume.** Every Rule 2 client-fault rejection (scope denied, invalid
argument, ...) is a hash-chained `audit_logs` write, bounded per identity by
`RATE_LIMIT_PER_USER` (default 30/min, i.e. at most 1800 rows/hour/identity).
Each such write serializes on that user's chain lock (`SELECT ... FOR UPDATE`
on Postgres, `BEGIN IMMEDIATE` on SQLite), so a client looping on a scope error
costs write throughput on that user's chain and audit-table growth until
`AUDIT_RETENTION_DAYS` sweeps it.

Reason notes: the reason is named by the failing code path where one exists
(`store_error` via `Server.storeErr`, `telegram_error` via `borrowErrResult`,
`bridge_error` for a call that reached the Local Bridge path,
`mode_unsupported` for a local-mode refusal that never called the bridge) and
only otherwise inferred from the error text. A completed action's staged `ok`
audit row (for example `send_message:sent`) is never rewritten by a later
failure; the failure is appended as its own `error` row.

<a id="mctltoolhandlerfaults"></a>
##### MctlToolHandlerFaults

Fires (warning) when `mctl_tool_call_errors_total{reason=~"panic|handler_error"}`
has a non-zero rate over 15 minutes, sustained for 5 minutes. `panic` is a
recovered panic in a tool handler; `handler_error` is a handler returning a Go
error instead of an error result. Both are server bugs, and neither burns the
availability SLO, so this alert is their only signal. Find the tool from the
alert's `tool` label, then the `panic recovered in tool handler` line (with
stack) in Loki. `store_error` and `encode_failed` are observable in
`mctl_tool_call_errors_total{reason}` but are deliberately **not** part of this
alert.

OAuth endpoint 5xx rate (1h window):

```promql
sum(rate(mctl_http_requests_total{route=~"/oauth/token|/oauth/telegram/callback",status_code=~"5.."}[1h]))
/
sum(rate(mctl_http_requests_total{route=~"/oauth/token|/oauth/telegram/callback"}[1h]))
```

Session borrow error rate (1h window), the same ratio the alert evaluates:
TTL expirations, `no_session`, `flood_wait`, `call_error` and the canary's
own borrows are outside it:

```promql
sum(rate(mctl_sessions_borrow_total{result="error",traffic!="canary"}[1h]))
/
sum(rate(mctl_sessions_borrow_total{result=~"ok|error",traffic!="canary"}[1h]))
```

Current sessions active:

```promql
mctl_sessions_active
```

### Mitigation

1. **Identify the root-cause alert.** A tool-availability burn is typically
   downstream of a Telegram-layer or pool-layer problem. Check the other
   sections in this runbook in the following order:
   - [MctlTelegramNearCapacity](#mctltelegramnearcapacity)
   - [MctlTelegramFloodWaitSpike](#mctltelegramfloodwaitspike)
   - [TelegramClientErrors](#telegramclienterrors)

2. **Halt non-critical rollouts during the incident.** Any in-progress
   deployment that is not a hotfix for the current incident must be paused:
   ```sh
   kubectl -n mctl-telegram rollout pause deployment/mctl-telegram
   ```
   Resume after the incident is resolved:
   ```sh
   kubectl -n mctl-telegram rollout resume deployment/mctl-telegram
   ```

3. **Fast-burn incidents: page if root cause not identified within 30 minutes.**
   If the root cause cannot be identified and mitigated within 30 minutes
   of the fast-burn alert firing, page additional on-call responders.

4. **Error budget exhausted: activate feature freeze.** When the 28-day
   rolling SLI drops below the SLO target, activate the error-budget policy
   from [docs/slo.md](slo.md):
   - Freeze all non-`reliability` and non-`security` PRs.
   - Gate production deploys: only proceed when the 6h burn rate is below 1x.
   - Resume normal flow once the SLI returns to target and the remaining
     budget is at least 50%.

5. **Slow-burn alerts (ticket severity)**: file a reliability ticket
   immediately. Root-cause investigation should begin within one business
   day.

6. **Session borrow burn**: check database connectivity and migration state.
   A schema migration that locks the `sessions` table will cause borrow
   errors for the duration of the lock.

### Escalation

- **Fast-burn page**: on-call must respond within 5 minutes. If root cause
  not identified within 30 minutes, escalate to the second on-call and
  notify the engineering manager.
- **Slow-burn ticket**: assign to the reliability rotation within one
  business day. No page required unless it escalates to fast-burn.
- Escalate to the platform team for infrastructure-layer issues (database
  outage, Kubernetes control-plane degradation).

### Postmortem trigger

Open a postmortem if:
- A fast-burn incident lasts more than 30 minutes, OR
- The incident consumes more than 10% of the monthly error budget for any
  SLO.

See [docs/slo.md](slo.md) for the full error-budget policy and recovery
criteria.

---

<a id="mctltelegramcallererrorsharehigh"></a>
## MctlTelegramCallerErrorShareHigh — most tool calls are caller errors

### Symptom

Over the last hour more than half of all MCP tool calls (at least 20 of
them) were labeled `mctl_tool_invocations_total{status="caller_error"}`. In
normal traffic the share is around 1%.

The tool-availability SLI, its burn-rate alerts
(`MctlToolAvailabilityFastBurn` / `SlowBurn`) and mctl-gitops'
`HighToolErrorRate` count only `ok|error`, so they cannot see this: if every
call becomes a caller error, their ratios lose their input rather than going
red (see `docs/slo.md`, "Caller errors").

### Likely causes

1. **One client looping on a request Telegram refuses.** An agent retrying
   a call with a peer that is unknown or inaccessible to its account, or a
   chat the account may not write to. Only Telegram 400/403 refusals reach
   this metric: argument and scope refusals are synthesized records that
   never feed it. The service is healthy; the client is not.
2. **A server-side regression that Telegram answers with 400s.** Lost or
   stale access hashes (`PEER_ID_INVALID` / `CHANNEL_INVALID` for peers that
   used to work), a peer-resolution bug, or a request built wrongly after a
   `gotd/td` bump. This is an outage the SLI cannot see.

### Triage

Which tools, and how broad:

```promql
sum by (tool) (increase(mctl_tool_invocations_total{status="caller_error"}[1h]))
```

Then the log lines, which keep `status=error` and carry
`slo_status=caller_error`:

```bash
kubectl -n mctl-telegram logs -l app=mctl-telegram --since=1h \
  | grep '"slo_status":"caller_error"'
```

Group by `user_id` and `reason`, and read the error text:

- **One `user_id`, one tool, the same error repeated**: cause 1. Nothing to
  roll back. Contact the client owner if it persists; the per-user rate
  limits bound the cost.
- **Many users, many tools, a code that used to succeed** (often
  `PEER_ID_INVALID` or `CHANNEL_INVALID` on peers from `list_dialogs`):
  cause 2. Correlate the start with the last deploy (`image.tag` bump in
  mctl-gitops) and roll back if it lines up.

### Resolution

Cause 1 resolves itself when the client stops. For cause 2, roll back the
release, and file an issue with the error codes and the start time. If the
code turns out to be a deployment fault rather than a caller mistake, add it
to the `deploymentFaultCodes` map in `internal/telegram/callerror.go` so it
counts as `error` from then on. A `CONNECTION_*` code needs nothing: the
prefix check in `isDeploymentFault` already covers that family.

---

<a id="mctltelegramloginsendcodestalls"></a>
## MctlTelegramLoginSendCodeStalls — logins stalling at SendCode

### Symptom

- Alert `MctlTelegramLoginSendCodeStalls` fires with severity **warning** when
  at least 2 `enable_access` phone steps hit the SendCode wait timeout within
  15 minutes.
- Users report that the in-browser login spins on the phone-number screen and
  never reaches the code screen.

The counter behind it is `mctl_login_phone_step_total{result="timeout"}`,
incremented when the handler's own `enableSendCodeWait` ceiling of **90 s**
expires before Telegram's `SendCode` returns
(the `enableSendCodeWait` constant in `internal/oauth/enable_access.go`, and
the `select` arm that waits on it in `handleEnableStart`). A `timeout` is
therefore always a server-side abandonment, never a user closing the tab.

### Likely causes

- **Telegram is slow or refusing `SendCode` for this datacenter.** The usual
  cause. It typically shows up as a simultaneous rise in
  `result="error"` on other flows.
- **Flood-wait against the shared `TG_API_ID`.** All logins authenticate under
  one app id (`internal/telegram/clientpool.go:89`), so a burst of login
  attempts can put the whole deployment into flood-wait.
- **Egress network problems from the pod.** Connect, not `SendCode`, is the
  step that hangs; the "telegram login: connecting" breadcrumb appears without
  the matching "connection established".
- **A deploy mid-flight.** `strategy: Recreate` means the pod is gone for a
  few seconds; any flow waiting on `SendCode` at that moment is counted as a
  timeout on the next scrape.

### Diagnostic queries

Timeout rate against total phone steps. The denominator excludes
`mode_conflict` and `mode_check_error`: those two outcomes refuse the connect
*before* Telegram is contacted (a Local Bridge account is active, or the store
could not say whether one is), so counting them would widen the denominator
and pull this ratio down while Telegram itself is stalling just as hard.

```promql
sum(increase(mctl_login_phone_step_total{result="timeout"}[15m]))
  / sum(increase(
        mctl_login_phone_step_total{result!~"mode_conflict|mode_check_error"}[15m]))
```

Split by outcome, to separate a stall from an RPC error. A run dominated by
`mode_conflict` is not a Telegram problem at all — it means hosted connects are
being attempted against accounts already bound to a Local Bridge, and the
answer is in the users' account mode, not in this alert.

```promql
sum(increase(mctl_login_phone_step_total[15m])) by (result)
```

Correlate with flood-wait:

```promql
sum(rate(mctl_telegram_flood_wait_events_total[15m]))
```

Localise the hang in the logs — the pair of breadcrumbs is the whole
diagnosis:

```sh
kubectl -n mctl-telegram logs -l app=mctl-telegram --since=30m \
  | grep -E 'telegram login: (connecting|connection established)|enable: telegram login failed|enable: onboarding abandoned'
```

"connecting" with no "connection established" is a network or datacenter
problem. Both present, followed by the deferred failure line, means
`SendCode` itself is slow — see `MctlTelegramLoginSlow` below.

`enable: onboarding abandoned` (WARN, added by issue-668) is the same
deferred goroutine's line for a flow that ran out its `CodeTTL` deadline
while parked waiting for a code or password no one ever submitted — i.e. a
user who walked away, not a Telegram-side stall. It carries `step` and
`elapsed`, but no `err`, and `step` is always one of the two prompt states,
`code_requested` or `password_requested`: the arm is gated on them because
the same deadline also covers the `SendCode` and sign-in RPCs. A deadline
that fires at any other step (`phone_submitted`, `code_submitted`,
`password_submitted`) is a Telegram- or DB-side stall and keeps the ERROR
line with its `err` — so an `enable: telegram login failed` at
`step=phone_submitted` with `context deadline exceeded` is a reliable
"Telegram never answered SendCode" signal, not something to disambiguate.
A `/start` re-submission superseding a live flow logs `enable: login flow
superseded` (INFO) with the same `uid`/`step` and is not a failure at all,
but only when the flow's own error is the cancellation; a flow that already
held a real failure (FLOOD_WAIT, identity mismatch) when it was superseded
still logs the ERROR line. A drop in `enable: telegram login failed` volume
after this change is expected, not a regression: it means abandoned and
superseded flows stopped being counted as failures, which is the point.

### Mitigation

1. **Confirm it is not a deploy.** Check the rollout history; if the timeouts
   line up with a `Recreate` cycle, the alert is an artefact and clears on its
   own.
2. **If flood-wait is elevated**, there is nothing to fix in the service —
   logins will recover as the wait expires. Do not restart the pod; a restart
   drops every in-flight login and produces a fresh batch of timeouts.
3. **If connect never completes**, check egress from the pod to Telegram's
   datacenters and the NetworkPolicy on the namespace.
4. **If only `SendCode` is slow**, follow `MctlTelegramLoginSlow`.

### Escalation

- **Warning**: investigate within 30 minutes. Logins are the entry point for
  new users, so a sustained stall is a silent acquisition outage.
- Escalate to the platform team if pod egress is implicated.

### Postmortem trigger

Open a postmortem if the timeout ratio stays above 20% of phone steps for
more than an hour, or if any user-reported login failure is traced to a cause
other than Telegram-side slowness.

---

<a id="mctltelegramloginslow"></a>
## MctlTelegramLoginSlow — SendCode p95 above 30s

### Symptom

- Alert `MctlTelegramLoginSlow` fires with severity **warning** when the p95 of
  `mctl_login_phone_to_code_duration_seconds` exceeds **30 s** over a 30-minute
  window, sustained for 10 minutes.
- Logins still succeed, but slowly. This alert is the leading indicator for
  `MctlTelegramLoginSendCodeStalls`: the histogram buckets stop at 90 s
  precisely because that is the `enableSendCodeWait` ceiling
  (`internal/metrics/metrics.go:118-127`), so a p95 climbing through 45 s means
  timeouts are the next thing to happen.

Note that the histogram observes **successful phone steps only**
(`metrics.go:136-145`), so a rising p95 is not diluted by failures — it is
genuinely the healthy path getting slower.

### Likely causes

Same set as `MctlTelegramLoginSendCodeStalls`, differing in degree rather than
kind: Telegram-side latency, flood-wait pressure on the shared `TG_API_ID`,
or degraded egress. A healthy `SendCode` lands in the low single digits of
seconds, so a p95 above 30 s is already an order of magnitude off.

### Diagnostic queries

The alert expression itself:

```promql
histogram_quantile(0.95,
  sum(rate(mctl_login_phone_to_code_duration_seconds_bucket[30m])) by (le))
```

Where the distribution sits, to distinguish "everything is slow" from "a tail
is stuck":

```promql
sum(rate(mctl_login_phone_to_code_duration_seconds_bucket[30m])) by (le)
```

Whether timeouts have started:

```promql
sum(increase(mctl_login_phone_step_total{result="timeout"}[30m]))
```

### Mitigation

1. **Check flood-wait first** — it is the one cause with a local remedy
   (reduce concurrent login pressure), and it is visible in
   `mctl_telegram_flood_wait_events_total`.
2. **Otherwise wait it out.** Telegram-side latency is not actionable from
   here. Restarting the pod does not help and drops in-flight logins.
3. **If the p95 sits above 60 s**, expect timeouts and pre-empt user reports.

### Escalation

- **Warning**: investigate within 1 hour. Escalate together with
  `MctlTelegramLoginSendCodeStalls` if both are firing — that combination is a
  login outage in progress, not a latency blip.

### Postmortem trigger

Open a postmortem if the p95 stays above 45 s for more than 2 hours, or if it
crosses into sustained timeouts.

---

<a id="mctlbridgeauthfailing"></a>
## MctlBridgeAuthFailing — /bridge refusing a daemon

### Symptom

- Alert `MctlBridgeAuthFailing` fires with severity **warning** when the
  bridge refuses more than 2 daemon credentials in 5 minutes for 10
  minutes running
  (`sum by (reason) (increase(mctl_auth_failures_total{provider="bridge",reason=~"jwt_expired|jwt_invalid_issuer|jwt_missing_audience|jwt_wrong_audience|token_revoked|no_device_binding|device_inactive|device_revoked"}[5m])) > 2`).
  The lookback is shorter than the hold on purpose: a burst that a 15-minute
  window would still be reporting after ten minutes would fire, while at five
  minutes it ages out and only a sustained loop survives. The counter carries
  no daemon label, so the alert is fleet-wide and the log is what names the
  host.
  The alert is an allowlist of reasons that need a token the server signed
  (`Verify` checks the HMAC before expiry, issuer and audience; the
  revocation check and the device reasons come after verification), which
  is also the set a real daemon produces — a changed `BRIDGE_ISSUER` or a
  tightened audience policy loops the whole fleet under the issuer /
  audience reasons, an operator's eviction under `token_revoked`. `/bridge`
  is public and unrated, so reasons reachable without a signed token —
  `no_token`, `bearer_scheme_error`, `jwt_invalid_signature`, `other` —
  are counted and logged but never page: a scanner sending `Basic`
  credentials for ten minutes is background noise, not a daemon. `other`
  is mixed: besides a malformed JWT it holds the two post-verification
  store failures (`check worker token revocation: …`, `ensure user: …`),
  which refuse the whole fleet at once but are a store outage — the
  database alerts own that — not a daemon on a dead credential.
  `provider="bridge"` is emitted by both the websocket endpoint `/bridge`
  and the token endpoint `POST /api/bridge/token`; the `reason` label is
  the verifier's set (`jwt_expired`, `jwt_invalid_signature`,
  `jwt_invalid_issuer`, …) plus the handlers' own: `no_token`,
  `no_device_binding` (a credential without a device — the #612 shape),
  `device_inactive` (device revoked in the store), `device_revoked` (device
  blocked in the hub after the upgrade — revoked while the server ran).
- One log line per refusal: `bridge: authentication failed` on `/bridge`
  with the **claimed** numeric identifiers of the token (`claimed_tg_id`,
  `claimed_exp`, `claimed_iat` — read unverified; they say *which* daemon,
  never decide anything) and `user_id`/`device_id` when the token did
  verify; `bridge token: credential refused` on the token endpoint with
  `user_id`, `jti`, `device_id`.
- What is **not** under `provider="bridge"`: a `401` that `auth.Middleware`
  issues in front of the token endpoint (an expired or malformed MCP token
  on the legacy `connect --token` path) is labelled by the middleware's
  provider name (`local-jwt`, `shared-hmac`) like every other API auth
  failure, and the device-signed refresh path's `403`s are deliberately
  generic (per-IP fail budget, expired nonce, revoked device all look the
  same) and are not counted. A 0.63.1+ legacy daemon exits on a refused
  refresh and is restarted by its service manager on its throttle, so its
  refusals keep coming at that cadence; the device-signed daemon keeps
  retrying instead, and a revoked device on that path is visible only in
  the daemon's own log.
- Why `MctlBridgeDaemonsFlapping` stays silent: a refused daemon never
  reaches `Register`, so `mctl_bridge_connections_total` does not move.
  The two alerts cover disjoint failures.

### Likely causes

- **Legacy credential after device binding became mandatory (0.62.3,
  #612).** A daemon on the `connect --token` path refreshes its bridge
  token through `POST /api/bridge/token`; since `9160785` that endpoint
  answers `403 device-bound credential required` to a credential without
  a device binding. Daemons older than 0.63.1 then kept dialing `/bridge`
  with the expired bridge token once a minute. From 0.63.1 the daemon
  exits on a 401/403 refresh with an `action` line; older binaries must be
  upgraded and re-activated.
- **Revoked device or lapsed worker token.** Same 401/403 shape; the
  daemon log says which.
- **Clock skew on the daemon host** producing `jwt_expired` on a fresh
  token — check `claimed_exp` against the server time.

### Resolution

1. Read the identity from the log line and find the host running that
   daemon: `claimed_tg_id` → account, always present when the token was a
   JWT at all; `device_id` → device, present only when the token verified
   *and* carried a device (`device_inactive`, `device_revoked`). For
   `no_device_binding` — the #612 shape, and the common one — the field is
   empty by definition, and for a token that did not verify there is no
   device to name either: the account is the only handle, and the host is
   found from it.
2. On the host: upgrade the binary, run
   `mctl-telegram-local activate --server https://tg.mctl.ai` (the account
   owner approves the device in a browser), restart the service.
3. The alert resolves once the refusals stop; the daemon's own
   `bridge connected` line is the confirmation.

---

<a id="mctlbridgedaemonsflapping"></a>
## MctlBridgeDaemonsFlapping — Local Bridge daemons reconnecting

### Symptom

- Alert `MctlBridgeDaemonsFlapping` fires with severity **warning** when a
  single daemon registers more than 3 times in 10 minutes
  (`increase(mctl_bridge_connections_total[10m]) > 3`). The alert carries the
  `user_id` label, so it names the daemon rather than the fleet.
- `mctl_bridge_connections_total` is incremented on every `Register`
  (`internal/bridge/hub.go`). A healthy daemon registers exactly once per
  relay rollout, so 4 in ten minutes is a loop, not churn.
- **Why not the `mctl_bridge_active_daemons` gauge.** It cannot see a flap.
  A reconnect that lands while the old entry is still registered replaces it
  with net zero gauge change, and a disconnect/reconnect pair nets out to zero
  over any window containing both. The previous expression,
  `changes(mctl_bridge_active_daemons[10m]) > 20`, was worse than merely
  insensitive: the daemon's reconnect backoff caps at 60s and only resets
  after a session lasting 60s (`cmd/local/daemon.go`), so a genuinely flapping
  daemon settles at ~10 cycles per 10 minutes = 20 changes — not `> 20`. The
  alert fired for the first two minutes while the ladder was still climbing,
  then **resolved itself once the flap became permanent**, which reads to an
  operator as "it recovered".

Local Bridge is operator-enabled and currently has very few accounts, so this
alert is expected to be silent. If it fires, one specific daemon is almost
certainly responsible.

### Likely causes

- **Bridge-token expiry loop.** The bridge token has a 1 h TTL
  (`internal/bridge/tokenhandler.go`). The daemon re-exchanges its stored MCP
  token before expiry; if that MCP token has itself expired, every reconnect
  fails authentication and retries. This is the most likely cause, because
  an OAuth access token lives at most 24 h, so a daemon configured with one
  will start flapping when it lapses — the supported credential is instead a
  worker token minted via `POST /api/mcp/worker-token` with
  `{"telegram_id": ..., "purpose": "local-bridge"}`
  (`internal/workertoken`), which the daemon can self-renew via
  `POST /api/mcp/worker-token/renew`. Check the most recent "worker token
  minted"/"worker token renewed" log line's `expires_at` field for this
  account first — it is a five-second way to confirm or rule out this cause
  before digging further.
- **The account is no longer in local mode.** `/bridge` refuses any account
  whose `mode` is not `'local'` (`internal/bridge/server.go:65-75`), and
  `GetAccountMode` reports `'hosted'` for a revoked account
  (`internal/db/store.go:1091`). The idle sweeper revokes accounts that have
  not been used, and **bridge calls do not stamp `last_used_at`** — only
  `Pool.Borrow` does — so an actively used local account can be revoked out
  from under its daemon and start flapping. Check `ttlExemptClause`
  (`store.go:905-907,938-941`) before looking anywhere else.
- **Two daemons for one account.** The Hub keeps one connection per user;
  a second daemon displaces the first, which reconnects, which displaces the
  second. Two machines running `daemon` against the same config produce a
  steady oscillation.
- **A relay rollout.** The Hub is in-process, so every daemon reconnects when
  the pod restarts. A single burst around a deploy is expected and clears.
- **Network instability on the daemon host.** A laptop sleeping and waking, or
  a flaky uplink, produces the same signature from one user.

### Diagnostic queries

Current daemon count and its transition rate:

```promql
mctl_bridge_active_daemons
increase(mctl_bridge_connections_total[10m])
```

The second query is the one the alert uses; per-daemon, so its output names
the account. The gauge is still worth a glance for "is anything connected at
all", but do not read a steady gauge as "not flapping" — see above.

Whether calls are failing while the daemon flaps:

```promql
sum(increase(mctl_bridge_calls_total[15m])) by (status)
```

Registration and refusal breadcrumbs — this is where the account id appears:

```sh
kubectl -n mctl-telegram logs -l app=mctl-telegram --since=30m \
  | grep -Ei 'bridge|daemon'
```

Confirm the account is still eligible, and that traffic is actually taking the
bridge:

```sql
SELECT user_id, mode, revoked_at, last_used_at
FROM telegram_accounts WHERE mode = 'local';

SELECT call_path, COUNT(*) FROM audit_logs
WHERE created_at >= NOW() - INTERVAL '1 hour'
GROUP BY call_path;
```

### Following one call across the layers

`audit_logs` records how each MCP call arrived (`mctl-telegram#617`). Join on
the ray to line an mctl row up with edge evidence, and read `edge_route` to see
which path it took:

```sql
-- Everything that carried one Cloudflare ray.
SELECT created_at, user_id, tool_name, edge_route, mcp_method, mcp_name
FROM audit_logs WHERE edge_request_id = :cf_ray;

-- Portal versus direct traffic in the last hour.
SELECT edge_route, COUNT(*) FROM audit_logs
WHERE created_at >= NOW() - INTERVAL '1 hour'
GROUP BY edge_route;
```

Two cautions before drawing a conclusion from these columns:

- **They are headers as received, not identity.** A direct caller chooses every
  one of them, so `edge_route = 'portal'` is evidence, never proof. Nothing in
  the service authorizes on them, and neither should a human.
- **A ray is per request, and one portal tool call is two upstream requests**
  (`server/discover`, then `tools/call`), each with its own ray. `Cf-Ray` also
  arrives on the direct route, because the zone is proxied — its presence says
  nothing about which path was used.

NULL columns mean the row did not come from an MCP call through the HTTP path:
the OAuth `connect:*` events and the agent API do not capture them.

`mctl-telegram#617` shipped in two slices, both complete: Slice 1 measured the
inbound header set on the Portal and direct routes and established the
`Cf-Worker` route discriminator; Slice 2 persists and mirrors the five
correlation columns above to slog. The same values are also copied onto the
request's OpenTelemetry span when one is recording, so a future trace can be
joined the same way a Loki line already can be — but mctl-telegram has no
tracer wired today. Producing and exporting that span (the provider, exporter,
propagator and sampling policy) is owned by `mctlhq/.github#55`, the
vendor-neutral observability epic; #617 only provides the attribute adapter
that the span will carry once #55 lands here. Until then the adapter is inert.
As with the audit columns, every span attribute is a header as received, never
identity or authorization evidence.

### Mitigation

1. **If the account row shows `revoked_at IS NOT NULL`**, the sweeper has
   taken it. Add the account's telegram_id to `SESSION_TTL_EXEMPT_TG_IDS`
   first — otherwise this recurs in 30 days — clear the revocation, then call
   `set_account_mode` (`mode="local"`) to flip the mode back; the tool refuses
   the flip until the exemption is in place.
2. **If the daemon's token has lapsed**, re-issue the MCP token and re-run
   `mctl-telegram-local connect --token <t>` on the user's machine. Until a
   supported long-lived token exists, record the issue date so the next lapse
   is predictable rather than a surprise.
3. **If two daemons are running**, stop one. There is no server-side way to
   tell them apart; ask the user which hosts have the config directory.
4. **If it coincides with a rollout**, no action — confirm the gauge settles
   within a few minutes of the pod becoming ready.
5. **Do not restart the relay to "reset" a flapping daemon.** A restart
   disconnects every daemon and produces exactly the signature the alert
   watches for.

### Escalation

- **Warning**: investigate within 1 business day. Local Bridge is beta and
  operator-enabled, so the blast radius is the individual users who have it.
- Escalate only if the flapping coincides with relay errors affecting hosted
  accounts, which would point at the Hub rather than at one daemon.

### Postmortem trigger

Open a postmortem if a local-mode account was revoked by the idle sweeper
while in active use — that is the known correctness gap described in
`internal/bridge/DESIGN.md`, and each occurrence is evidence for fixing it
rather than re-applying the exemption.

---

<a id="mctlworkertokenrevocationrefreshfailing"></a>
## MctlWorkerTokenRevocationRefreshFailing — worker-token revocation list cannot be refreshed

### Symptom

- Alert `MctlWorkerTokenRevocationRefreshFailing` fires with severity
  **critical** when the worker-token revocation snapshot of some pod has been
  past its 15-second bound in every minute for 5 minutes running
  (`max by (job) (max_over_time(mctl_worker_token_revocation_snapshot_age_seconds[1m])) > 15`).
  The gauge is the snapshot's age from when its read began, the same measure
  the bound uses, computed at each scrape. `> 15` is the bound itself: the
  server refuses at an age above 15 seconds. `max_over_time` over `[1m]`
  keeps a store that flaps between failing and healthy from resetting the
  hold; the window is shorter than the hold, so one stale minute during a
  failover cannot page.
- What it means: since mctl-telegram#1346 (release 0.140.0) the revocation
  cache fails closed. It serves its last good snapshot for at most 15
  seconds (`localjwt.MaxRevocationSnapshotAge`). Past that, **every** token
  checked against it is refused as unverifiable, with 503 and `Retry-After`
  (never 401, which workers take as a refused credential and exit on): worker tokens, the managed pool
  token, Local Bridge daemon tokens, agent job tokens and PA job tokens. All
  of them share one cache in the server.
- Why the age and not request traffic: the signal must not depend on whether
  refused clients keep calling. Before the 503 answer, workers exited on their
  first 401 and requests stopped just as the outage began. The server
  therefore refreshes on its own: a background refresher reloads the list
  every 5 seconds (`localjwt.RevocationRefreshInterval`), one read at a time,
  each bounded by a 5-second deadline (`localjwt.RevocationRefreshTimeout`).
  On a healthy store, even a slow one, the age stays at or under 10 seconds.
  While the store is unreadable it climbs without limit, traffic or not.
- A pod that starts into the outage and never loads the list reports its
  age since the cache was created, never 0, so it pages too.
- How the failure counter moves (diagnostic only):
  `mctl_worker_token_revocation_refresh_failures_total` counts failed reads.
  The refresher adds one per tick (at least one per 10 seconds while the
  store hangs to its deadline), and a request that finds the snapshot stale
  and refreshes inline adds its own. A read its caller abandons
  (`context.Canceled`, including server shutdown) is not counted; a read
  that hits its own deadline is.
- On the client side: agent workers log the 503 and keep polling; Local
  Bridge daemons reconnect with backoff. `mctl_auth_failures_total` rises
  with `reason="unverifiable"` for the worker providers; the PA claim route
  logs `pa claim: pool credential could not be verified`. A worker older
  than the server needs no change: 503 was already retryable to it.
- The gauge exists only from the release containing #1360, the first one
  after 0.140.0. **0.140.0 itself refuses tokens (#1347) and exports no
  gauge, so on 0.140.0 a shared-pg outage stops every agent worker and pages
  nothing**; the gap closes only when the release containing #1360 is
  deployed, so ship it promptly. Releases before 0.140.0 fail open and have
  nothing to page on. On any release without the gauge this rule has no
  data and is silent. A server that is down or not scraped gives this rule
  no data at all; that case is `ServiceUnavailable` (the `/healthz` probe),
  not this alert.

### Likely causes

1. **shared-pg is down, restarting or failing over** for longer than the
   15-second bound. The most likely cause, and usually visible as a
   `SharedPg*` alert (`SharedPgNoPrimary`, `SharedPgInstanceDown`) at the
   same time.
2. **The database refuses the query**: connections exhausted on the
   shared-pg side (`SharedPgConnectionsHigh`, `SharedPgRoleConnectionsHigh`),
   credentials rotated without a restart, or the `worker_token_revocations`
   table missing or unreadable after a bad migration.
3. **Network path to shared-pg broken** from the mctl-telegram pod (network
   policy change, DNS).

4. **shared-pg hangs instead of failing**, or the server's own connection
   pool is held by slow queries. Each refresh read has its own 5-second
   deadline (`localjwt.RevocationRefreshTimeout`), derived from the
   refresher's or the request's context, so a hung read ends as a counted
   failure and the age climbs exactly as in an outright failure. A request
   that has to refresh inline waits at most those 5 seconds and is then
   refused: an inline refresh starts only once the snapshot is a TTL (10s)
   old, so a read that runs to the deadline returns past the 15-second
   bound. That is the fail-closed outcome, not a stale answer.

### Diagnostic queries

```promql
# Snapshot age per pod, in seconds; above 15 that pod refuses worker tokens.
mctl_worker_token_revocation_snapshot_age_seconds

# Failed refresh reads per minute (refresher ticks plus inline refreshes).
sum by (job) (rate(mctl_worker_token_revocation_refresh_failures_total[5m])) * 60

# The refusals the outage causes, by provider.
sum by (provider) (increase(mctl_auth_failures_total{reason="unverifiable"}[5m]))
```

Server logs (the platform MCP `get_service_logs` tool, for the
mctl-telegram service in the `labs` tenant):

- `auth failed` with `err` containing `check worker token revocation` or
  `check pool token revocation`, followed by either
  `revocation cache snapshot is older than its bound` (the snapshot aged
  past 15s) or `revocation cache cold-start refresh` (a fresh pod that never
  loaded the list). The wrapped database error after
  `refresh worker token revocation cache:` names the real cause
  (connection refused, too many clients, missing relation, or
  `revocation refresh read exceeded RevocationRefreshTimeout` when the read
  hung until its own deadline).
- `worker token revocation refresher: refresh failing` (logged once when
  the background refresher's reads start failing, with the same wrapped
  error) and `worker token revocation refresher: refresh recovered`.
- Unrelated database errors from other paths at the same time confirm the
  store, not this cache, is the problem.

Database: check the `SharedPg*` alerts in vmalert and the shared-pg cluster
status (read only). The platform MCP `get_service_status` and
`get_service_pods` tools show whether mctl-telegram itself is healthy and how
many pods serve.

### Impact

Every agent worker, the managed pool worker, PA jobs and Local Bridge
daemons are refused for as long as the store stays unreadable. Interactive
users (OAuth sessions) are not affected: their tokens skip the revocation
check. No data is lost; jobs stay pending and are claimed once workers are
back. The server itself recovers within one refresher tick (5 seconds) of
the database coming back; workers recover on their next CrashLoopBackOff
restart, which can be up to 5 minutes later.

### Mitigation

1. Restore the database. This is the only fix. Within 5 seconds the
   refresher loads a fresh snapshot (the age gauge drops under 10) and
   token checks pass again. Crashed agent workers come back on their next
   CrashLoopBackOff restart, up to 5 minutes later; to skip the wait,
   restart the worker pods once the gauge is back under 10.
2. If only mctl-telegram cannot reach a healthy shared-pg, restart the
   mctl-telegram pods after fixing the path or credentials.
3. **Do not raise or disable the 15-second bound** (no
   `WORKER_TOKEN_REVOCATION_CACHE_TTL` change helps either: it is clamped to
   15s). The bound is the promised propagation delay for a revocation; an
   outage is exactly when a stolen or leaked worker token must not keep
   working. Waiting for the store is the designed behaviour.

### Escalation

If shared-pg is healthy and refreshes still fail, or the outage lasts longer
than 15 minutes, escalate to the platform owner with the wrapped database
error from the log.

### Postmortem trigger

Any firing: every agent worker was stopped. Record how long the store was
unreadable and whether a `SharedPg*` alert fired first.

---

<a id="auditing-accounts-with-send-disabled"></a>
## Auditing accounts with send disabled

`send_message` (and the other write tools) fall back to a dry-run preview
whenever the per-account `send_enabled` flag is false — see
`evaluateSendGateAccountFlag` in `internal/mcp/tools.go`. This section is for
an operator who wants to see which connected accounts are sitting in that
state, and whether anyone has actually hit it recently.

Accounts with an active session that have never opted into real sends:

```sql
SELECT ta.user_id, ta.telegram_user_id, ta.username, ta.connected_at,
       ta.last_used_at
  FROM telegram_accounts ta
 WHERE ta.send_enabled = FALSE
   AND ta.revoked_at IS NULL
 ORDER BY ta.last_used_at DESC NULLS LAST;
```

Of those, which ones tried to send recently and got a silent dry-run:

```sql
SELECT al.user_id, COUNT(*) AS draft_attempts,
       MIN(al.created_at) AS first_attempt, MAX(al.created_at) AS last_attempt
  FROM audit_logs al
  JOIN telegram_accounts ta ON ta.user_id = al.user_id
 WHERE al.tool_name = 'send_message:draft'
   AND ta.send_enabled = FALSE
   AND ta.revoked_at IS NULL
   AND al.created_at >= NOW() - INTERVAL '7 days'  -- adjust window as needed
 GROUP BY al.user_id
 ORDER BY draft_attempts DESC;
```

`send_enabled=false` is the default state for a newly connected account, not
evidence that anything was revoked or that the user did something wrong — do
not treat a nonzero result from the first query as an incident by itself.
The 7-day window in the second query is a starting point, not a rule; 30 days
is equally plausible depending on how long you want the audit to look back.
Both queries target the Postgres/production schema (`NOW() - INTERVAL` and
`NULLS LAST` are Postgres-specific) — they do not run as-is against the
SQLite dev schema.

---

<a id="revokingaleakedworkertoken"></a>
## Revoking a leaked worker token

A worker token minted via `POST /api/mcp/worker-token` (`internal/workertoken`)
is a bounded but still send-capable credential (purpose `local-bridge` carries
`telegram:messages:send`/`telegram:messages:pin`) that normally lives as a
plaintext file on a user's or worker's machine. Before this feature, the only
way to stop a single leaked worker token was `OAUTH_JWT_SIGNING_KEY` rotation
— which invalidates every user's token, not just the compromised one. The
`revoke_worker_token` MCP tool (`admin:users` scope, `internal/mcp/tools.go`)
is the targeted alternative.

### Which input to use

- **`jti`** — revoke one specific token (and every renewal of it, since
  `POST /api/mcp/worker-token/renew` carries the `jti` forward unchanged).
  Use this when you have the token itself, or its `jti` from a
  `"worker token minted"` / `"worker token renewed"` log line. Exactly this
  token and its lineage stop working; a token minted for the same account
  afterward is unaffected.
- **`telegram_id`** — revoke every worker token minted for that account up to
  the moment of the call, known `jti` or not. Use this when only the affected
  account is known, not which specific token leaked — this is the more
  common operator scenario, since there is deliberately no registry of every
  issued `jti`. A token minted for this `telegram_id` **after** the call is
  unaffected: mint a fresh one once the leak is contained, and it works
  immediately even though the blanket revocation is still on record.

Exactly one of the two is required; the tool rejects a call with both or
neither.

### What revoking does and does not do

- Takes effect for new `/mcp`, `/api/bridge/token`, and `/bridge` requests
  within the revocation cache's TTL (`WORKER_TOKEN_REVOCATION_CACHE_TTL`,
  default 10s, hard ceiling 15s — see `internal/auth/localjwt.RevocationCache`).
  It is not instantaneous.
- Also calls `Hub.Unregister` for the target account when revoking by
  `telegram_id`, dropping an already-open Local Bridge daemon connection
  (`hub_evicted: true` in the tool's response) — without this, a daemon that
  is already connected is never re-authenticated and would otherwise keep
  serving calls until its socket happens to drop. Revoking by bare `jti`
  cannot evict a connection: a `jti` alone carries no recoverable account
  linkage, so if the leaked credential's daemon is still connected, prefer
  the `telegram_id` form (or revoke by `jti` and separately ask the user to
  restart/disconnect the daemon).
- Reaches the **derived** credentials a worker token has already spawned, not
  just the worker token itself. A Local Bridge daemon does not present its
  worker token at `/bridge`; it exchanges it at `POST /api/bridge/token` for a
  short-lived token with `aud="bridge"`. That child inherits the parent's
  `jti` and `orig_iat`, so revoking the parent by `jti` kills the children it
  already handed out, and a blanket `telegram_id` revocation reaches even a
  child whose parent predates `jti` (recognised by the derived audience —
  `internal/auth/localjwt.needsRevocationCheck`). Without the inheritance,
  eviction only made a compromised daemon reconnect, and containment waited
  out the child's remaining hour.
- `POST /api/mcp/worker-token/renew` for a revoked token is rejected with 401
  by the same auth middleware every other endpoint runs through — the renew
  handler itself never needs its own revocation check.
- Interactive (non-worker) sessions on `/mcp` are entirely unaffected: they
  carry no `jti` and no worker audience, so they never reach the revocation
  check. One deliberate exception: a bridge token derived from an interactive
  session carries `aud="bridge"` and *is* checked, so a blanket `telegram_id`
  revocation also drops that account's daemon. That is the intended reading of
  "revoke everything for this identity" — a containment call should not leave
  a live bridge behind because the daemon happened to be started from a
  browser session.
- Revocation is one-directional. If a blanket `telegram_id` revocation was a
  mistake, mint a fresh worker token for that account rather than trying to
  "un-revoke" — old tokens for the id stay dead, the new one works.
- If the revocation table itself is unreachable, verification fails closed
  (a `jti`-bearing request is rejected, not silently treated as valid) —
  expect a burst of `worker token revoked`-shaped 401s from
  `internal/auth/localjwt`'s revocation-cache error path during a database
  outage, not a fail-open gap.

### When this is not enough

`revoke_worker_token` only covers worker tokens (this endpoint's JWT class).

Revocation is enforced by `internal/auth/localjwt`'s provider, which is only
wired under `AUTH_MODE=local-jwt`. The mint endpoints are therefore mounted
only in that mode — under `shared-hmac`/`shared-hmac-legacy` (or `local-dev`)
the server logs `worker token endpoints not mounted` at startup and
`POST /api/mcp/worker-token` returns 404. If an operator needs worker tokens
on a `shared-hmac` deployment, move it to `local-jwt` rather than re-enabling
the mint: a token minted under `shared-hmac` verifies against
`sharedhmac.Provider`, which has no denylist, so `revoke_worker_token` would
report success while the credential kept working until its TTL expired.

For a suspected compromise of the signing key itself, or to invalidate every
credential across every user at once, the existing lever remains: rotate
`OAUTH_JWT_SIGNING_KEY` (see the [JwtFailures](#jwtfailures) mitigation
steps above).

---

<a id="canary"></a>
## Canary

Canary incidents (alert `MctlTelegramCanaryFailing`) use separate canary-specific
metrics that are not part of the main server metrics registry. See
[docs/runbooks/canary.md](runbooks/canary.md) for the full canary runbook.

## Inbound events for Claude Remote (event outbox)

Epic mctlhq/.github#87. When `EVENTS_VALKEY_URL` is set, every incoming private
message and edit that the agent listener ingests also gets an `event_outbox` row
**in the same transaction**, and a relay publishes it to platform Valkey
(`XADD mctl:events:telegram`) right after commit.

- **References only.** The envelope (`mctl.events/v1`) carries `account_id`,
  `chat_id`, `message_id` and `peer`; never the body or sender names. The consumer
  hydrates the text with `get_messages(peer, before_id = message_id + 1, limit = 1)`.
- **Envelope id** = `telegram:` + the listener's deterministic `event_id`, so a
  gotd redelivery or a relay retry yields the same id and the consumer deduplicates.
- **Valkey down:** rows stay pending; the relay retries with backoff (max 1 min)
  and a 30 s safety pass. Nothing is lost; `mctl_events_outbox_backlog` grows and
  `mctl_events_publish_failures_total` counts attempts. `event_outbox.last_error`
  holds the last reason. A new ingest does not cut a failure backoff short.
- **Several replicas:** only the replica holding the `event_outbox_lease` row
  publishes; the lease is renewed per batch, released at the end of each pass and
  expires after 1 min if its holder dies. Others retry after 1 s, so a normal
  pass publishes rows in order without two replicas racing. Delivery is still
  at-least-once: a failed `MarkOutboxPublished`, a crash after XADD, or a holder
  stalled past its lease can republish a row, and consumers deduplicate by
  envelope `id`.
- **Retention:** published rows are purged after 7 days.
- **Audit (best effort):** each publish attempts a `stage=published` entry in
  `mctl:events:audit`, bounded to 1 s. An audit failure never blocks delivery;
  after one failure the rest of that pass skips the trail and logs a warning.

| Env | Meaning |
|---|---|
| `EVENTS_VALKEY_URL` | `redis://telegram-producer@valkey.platform-events.svc.cluster.local:6379/0`; empty disables |
| `EVENTS_VALKEY_PASSWORD` | the `telegram-producer` ACL password (from `secret/platform/valkey`) |
| `EVENTS_STREAM` | default `mctl:events:telegram` |


---

<a id="login-bot-update-receiver"></a>
## Login-bot update receiver

> **Production does not use this receiver.** The login bot's webhook is set to
> mctl-agent, which owns it (the operator channel lives on the same bot), and
> `getUpdates` answers `409 Conflict` for as long as a webhook is set. A
> client's `/start` therefore reaches this service through the bot-start bridge
> (see "Login bot `/start` and onboarding (issue-679)" below). Never enable
> `BOT_RECEIVER_ENABLED` against a webhook-owned token and never call
> `deleteWebhook` to make it work: that takes the bot away from mctl-agent.
> The receiver remains for bots without a webhook (local/dev).

Inbound Bot API updates for the login bot (issue-619). **Transport only** — it
makes updates durable and hands them to a handler registry. It implements no
commands: `/subscribe` and `/settings` belong to the #438 split, delivery
results to #439, and clarification callbacks to #571. It does not send
anything, and the daily digest and the MCP tools are unaffected by it.

### Transport: long-poll, not a webhook

`getUpdates`, chosen from the deployment rather than preference:

- The service runs `strategy: Recreate` at `replicaCount: 1` with no HPA, so
  every rollout has a window with **no pod at all**. A webhook would receive a
  502 in that window and the Bot API abandons a failing webhook after an
  undocumented number of attempts. `getUpdates` leaves the updates queued on
  Telegram's side for **24 hours**, so the window costs latency, not data.
- `getUpdates` permits exactly one consumer per token (a second one gets
  `409 Conflict`). `Recreate` plus one replica already guarantees that, and is
  the same exclusivity the MTProto session depends on.
- No new internet-facing endpoint, and no webhook secret to store or rotate.

### Rotating the secret

**There is no webhook secret, because there is no webhook.** The only credential
this receiver uses is the bot token it shares with the digest sender:

- Production: `secret/platform/mctl-telegram/login`, key `TELEGRAM_LOGIN_BOT_TOKEN`
- Preview: `secret/platform/mctl-telegram-preview/login`, same key

To rotate it, issue a new token in BotFather, write it to the Vault path, and let
the ExternalSecret refresh (`refreshInterval: 1h`) or restart the deployment to
pick it up immediately. Rotation is safe at any time: the receiver's position is
the `bot_updates` table, not anything held in the process, so a restart resumes
from the same offset.

If the bot is ever moved to a webhook, that is the point at which a secret-token
rotation procedure has to be written — it does not exist today and a runbook
describing one would be fiction.

### Enabling it

Off unless `BOT_RECEIVER_ENABLED=true`. This is deliberate: two environments
sharing one bot token must not both poll, or they will take turns evicting each
other with `409 Conflict`. Enable it in exactly one environment per token.

| Env | Meaning |
|---|---|
| `BOT_RECEIVER_ENABLED` | `true` starts the receiver; default off |
| `TELEGRAM_LOGIN_BOT_TOKEN` | shared with the digest; unset disables the receiver rather than failing startup |

### What to look at

`mctl_bot_updates_total{kind,outcome}`. Outcomes:

| Outcome | Meaning | Normal? |
|---|---|---|
| `handled` | dispatched to a registered handler | yes |
| `no_handler` | no handler registered for that kind yet | yes, until #439/#571 land |
| `unknown_chat` | the chat is not a client we recognise | yes — anyone can message a public bot |
| `unsupported` | an update kind the receiver does not route | yes |
| `duplicate` | Telegram redelivered an update already accepted | yes, occasionally |
| `routing_mismatch` | bot-start bridge only: the `update_id` is already stored, pending or processed, as a different kind or for a different chat, so the observation is not dispatched (the caller still gets `202`) | **no** — a correct forwarder never sends a colliding `update_id`; check what mctl-agent forwards |
| `handler_error` | a registered handler failed; the update stays pending and is retried | **no** |
| `dispatch_error` | routing or the database failed, not a handler | **no** — look at the database, not at handler code |

Deliberately **not** logged: message text, callback payloads, phone numbers and
the bot token. None of it is decoded by the receiver at all, so an unknown chat
is a counter increment and not a log line. If you need to know *what* someone
sent, that information does not exist in our systems by design.

### Symptom: `409 Conflict: terminated by other getUpdates request`

If the error text instead says `can't use getUpdates method while webhook is
active`, the receiver was enabled against a webhook-owned token (in production,
mctl-agent's). Turn `BOT_RECEIVER_ENABLED` off; do not delete the webhook.

Otherwise two consumers are polling one token. Check whether the receiver is enabled in
more than one environment, or whether a developer is running a local instance
against the production token. The poll fails, backs off and retries; **no update
is lost** while this is happening, because a failed poll acknowledges nothing.

### Symptom: updates stop being handled, `handler_error` climbing

A handler is failing. The update is not lost — `DispatchOnce` rolls the claim
back with the handler, so the row stays `processed_at IS NULL` and is retried by
the sweep on the next loop and at every startup. Pending work is visible with:

```sql
SELECT update_id, kind, received_at FROM bot_updates
 WHERE processed_at IS NULL ORDER BY update_id LIMIT 50;
```

The sweep runs on **every** poll iteration, not only at startup, so a transient
failure recovers on its own within one poll interval without a restart.

A permanently poisonous update can be retired by hand so it stops being retried
every cycle:

```sql
UPDATE bot_updates
   SET processed_at = NOW(), outcome = 'handler_error'
 WHERE update_id = :id AND processed_at IS NULL;
```

(`Store.MarkUpdateFailed` does the same thing in Go; nothing calls it
automatically, on purpose — only an operator can judge that retrying has stopped
being useful.)

### Retention of `bot_updates`

The table grows with inbound message volume and is not purged. That is a
deliberate choice at this size — a row is `update_id`, `kind`, `chat_id`, three
timestamps and an outcome, and the login bot's inbound volume is bounded by how
often clients message it — but if it ever needs trimming, **a purge must never
delete the row holding `MAX(update_id)`**. The poll offset is derived from that
value, so removing it would rewind the offset and make Telegram redeliver
everything it still holds (up to 24h), every one of which would then be accepted
as new. Delete processed rows *older than* a cutoff, and keep the newest row
unconditionally.

### Why there is no queue

Telegram already provides the durable boundary. An update is acknowledged only
when `getUpdates` is called with a higher offset, and the receiver derives that
offset from `MAX(update_id)` in `bot_updates` — read from the database, never
from the batch in memory. So:

- crash before the row is written → the offset never moved → Telegram redelivers;
- crash after the row is written, before dispatch → the row is durably pending
  and the startup sweep picks it up;
- crash during dispatch → the claim and the handler share one transaction and
  roll back together.

Adding a queue would introduce a second place to lose an update in exchange for a
guarantee Telegram already gives for 24 hours.

## Broadcast delivery (issue-439)

A broadcast is a campaign that one call prepares (a preview) and a human
operator approves. Delivery is done by a background worker through the login
bot, and only ever for an approved campaign. The worker starts only when
`BROADCAST_OPERATORS` is non-empty **and** `TELEGRAM_LOGIN_BOT_TOKEN` is set.
With the default empty allow-list the whole workflow is off.

| Env | Default | Meaning |
|---|---|---|
| `BROADCAST_OPERATORS` | empty (off) | Telegram ids allowed to prepare, approve and cancel broadcasts |
| `BROADCAST_RATE_PER_SEC` | `10` | messages per second across all campaigns, **per replica** (Telegram's bot-wide ceiling is about 30). The limiter is in-process: with N replicas running the worker the bot sends up to N× this rate |
| `BROADCAST_BATCH_SIZE` | `20` | deliveries claimed per worker pass (every 5 s) |
| `BROADCAST_MAX_ATTEMPTS` | `5` | sends per recipient on transient failures (429 / 5xx / connection refused) |
| `BROADCAST_RECIPIENT_LIMIT` | `1000` | per-campaign audience cap, enforced at preview and again at start (stored on the campaign when it is prepared) |
| `BROADCAST_APPROVAL_TTL` | `30m` | how long a preview stays approvable |

### Who can do what

| Step | Where | Requires |
|---|---|---|
| prepare (preview), list, get, cancel | MCP tools `prepare_broadcast`, `list_broadcasts`, `get_broadcast`, `cancel_broadcast` | the `admin:broadcast` scope: a platform admin (`TG_LOGIN_ADMINS`) who is also in `BROADCAST_OPERATORS` |
| **approve** (and cancel) | web page `/telegram/connect/broadcasts` | the same operator, signed in with Telegram **in a browser** |

There is no approve tool. The approval page accepts only an access token whose
`client_id` is the built-in self-connect client (`oauth.ConnectClientID`). Such a
token is minted only by the browser Telegram login (`/telegram/connect`); the
token endpoint refuses that client's codes and refresh tokens. An assistant's
MCP token -- even an operator's, even presented as the connect cookie --
carries its own client id and is refused (403, audited as
`broadcast_approve_web` with status `error`). Every POST must also carry a
same-origin `Origin` header. Access tokens issued before this release carry no
`client_id`; an operator signed in before it simply signs in again.

To approve: open the `approval_url` the assistant returns, sign in with
Telegram if asked (`/telegram/connect`), check the exact text, selector and
preview counts, and press **Approve and send**. The approval is bound to the
text and selector hashes the page rendered; if the campaign changed, it is
refused.

### Message format (`format`)

`prepare_broadcast` takes an optional `format`: `plain` (the default, sent with no
parse mode) or `html` (sent with `parse_mode=HTML`). The format is stored on the
campaign and folded into the content hash, so changing it after preview or after
approval is refused by `Approve` and again by the delivery worker, and nothing is
sent.

HTML is validated when the campaign is prepared, against a strict allow-list:
`<b>`, `<i>`, `<u>`, `<s>`, `<code>`, `<pre>`, `<blockquote>` and
`<a href="https://...">`. Write `&lt;` `&gt;` `&amp;` `&quot;` for literal
characters; no other entity, attribute, tag or non-https link is accepted, tags must
nest and close, and the visible text (tags removed) counts against Telegram's
4096-unit limit. The approval page shows the message as recipients will see it,
lists every link target, and keeps the exact source under "Source HTML".
HTML broadcasts are sent with the link preview card disabled
(`link_preview_options.is_disabled`), so a link in the text does not add a card
under the message.

### Daily digest format (`DIGEST_FORMAT`)

The daily new-client digest is sent as HTML by default (bold header, ids in
`<code>`), using the same validator as an approved broadcast. Every value that
comes from the database or a client (username, display name, acquisition label,
revoke reason) is escaped. If many clients joined, the rows that fit Telegram's
4096-unit limit are listed and the rest are counted ("...and N more").

A body that fails validation is a renderer bug: the digest logs
`digest: html render failed, nothing sent` at ERROR and sends nothing. It never
falls back to plain text on its own. Set `DIGEST_FORMAT=plain` to switch the
sender back to the pre-0.135 plain text; any other value aborts the boot.

If Telegram still rejects the markup at send time, that delivery fails with reason
`rejected_400`. It is not retried and is never re-sent as plain text, because that
would deliver a message other than the one that was approved. Delivery of other
recipients continues.

### Digest schedule and recipients (`DIGEST_WEEKDAY`, `DIGEST_RECIPIENTS`)

By default the digest is daily at `DIGEST_HOUR_UTC` (9) and covers the last 24h.
Set `DIGEST_WEEKDAY` (`mon`..`sun`, full names accepted) to send it once a week
on that day at the same hour, covering the last 7 days; the header then reads
"in the last 7d". Any other value aborts the boot. The digest is skipped when
there are no new clients in the window.

`DIGEST_RECIPIENTS` is a comma-separated list of Telegram ids that receive the
digest. Unset, the digest goes to `TG_LOGIN_ADMINS` as before. Listing an id
here grants no scope, unlike `TG_LOGIN_ADMINS`. A malformed or non-positive id
aborts the boot rather than dropping a recipient. Each recipient must have
started the login bot, otherwise Telegram rejects that delivery (recorded as the
recipient's bot reachability); the others still get it.

### Lifecycle

`prepared → approved → sending → completed`, with two exits:

- `cancelled`: by an operator at any point before completion, or by the
  worker at start. Only unsent work stops.
- `expired`: a preview that was never approved in time.

At start the worker **resolves the audience again**. A client who unsubscribed,
was banned or became unreachable after the preview is not queued. Right before
**each** send it re-checks consent, eligibility and the campaign state again.

### Reading a delivery's `reason`

| Status / reason | Meaning |
|---|---|
| `delivered` | the Bot API accepted the message. This is **not** a read receipt |
| `skipped/unsubscribed`, `…/unreachable`, `…/policy`, `…/no_account`, `…/out_of_audience` | dropped by the pre-send re-check |
| `skipped/cancelled` | the campaign was cancelled (or halted by the integrity check below) before this recipient's turn |
| `failed/bot_blocked`, `…/user_deactivated`, `…/cannot_initiate_conversation`, `…/chat_not_found` | a permanent refusal; bot reachability is updated so the next campaign skips the client up front |
| `failed/rejected_<status>` | another 4xx that says nothing about the client; not retried, reachability untouched |
| `failed/retries_exhausted` | transient failures (or database errors while checking this recipient) until `BROADCAST_MAX_ATTEMPTS` |
| `failed/outcome_unknown` | the request may have reached Telegram (a timeout, or a crash mid-send). Deliberately **never re-sent**, so a recipient can get the message at most once |

A campaign-level `end_reason` is set when the worker ended a campaign:
`no_eligible_recipients_at_send` or `recipient_limit_exceeded_at_send` at
start, or `content_or_selector_integrity_mismatch` at start **or mid-send**
(the stored row no longer matches what was approved: nothing more of it is
delivered, and its remaining queue is closed as `skipped/cancelled`).

A claimed row that was never attempted -- a database error earlier in the
batch, a shutdown while waiting for the rate limiter, or too little lease left
to finish a send -- goes back to `pending` without counting an attempt. A
database error while checking a row itself counts as an attempt and backs the
row off, so a row that keeps failing ends as `retries_exhausted` instead of
holding its campaign open. `BROADCAST_BATCH_SIZE` is lowered automatically to
what the rate can send inside the 2-minute claim lease.

On shutdown the server waits up to 20 s for the worker: a send already under
way is completed and recorded (never aborted), and the rest of the batch goes
back to `pending`.

### Inspecting a campaign

Aggregates only. The table never stores Telegram's response text, and campaign
content is redacted from logs.

```sql
SELECT id, state, end_reason, approved_by, approved_at, completed_at
  FROM broadcast_campaigns ORDER BY created_at DESC LIMIT 10;

SELECT status, reason, COUNT(*) FROM broadcast_deliveries
 WHERE campaign_id = '<id>' GROUP BY status, reason;
```

---

<a id="media-response-memory-bounds"></a>
## Media response memory bounds (issue #705)

On 2026-09-28 a `get_messages` call with `fetch_media=true` that downloaded 5
media items OOM-killed the pod at its 256Mi limit within one 30s scrape
interval. The response envelope held several copies of the same base64
payload (the marshalled text block, its retained structured-content value,
and mcp-go's own encoding of both), the download buffer was never
preallocated, and there was no limit on concurrent media operations. See
`mctlhq/mctl-telegram#705` for the full investigation.

Three env vars, alongside the existing `MEDIA_DOWNLOAD_MAX_BYTES`
(single-file `get_media` cap, unchanged, default 20 MiB):

| Env var | Default | Meaning |
|---|---|---|
| `BULK_MEDIA_BYTE_CAP` | `8388608` (8 MiB) | Aggregate raw-byte budget for one `fetch_media=true` call across all items, independent of `MEDIA_DOWNLOAD_MAX_BYTES`. Lowered from the old 20 MiB alias and made configurable by #705. `0` or negative falls back to the 8 MiB default — the difference from the other two knobs below is not the handling of a negative value (all three now clamp to their default), but that `0` has no separate meaning here: it would silently skip every bulk media item instead of uncapping, so `Load` never lets it through. |
| `MEDIA_TEXT_INLINE_CAP_BYTES` | `1048576` (1 MiB) | Total base64 length above which a media-bearing tool result (`get_messages`, `get_unread_messages`, `get_media`) omits the bytes from the text content block — they remain in `structuredContent` only, and the text block carries a placeholder plus an additive `*_omitted_from_text` flag. A negative value falls back to the 1 MiB default. Only an explicit `0` restores the pre-#705 behavior (base64 always in both places) for a text-only client that cannot read `structuredContent`, at the pre-#705 memory cost — a typo that produces a negative value no longer re-arms that cost. |
| `MEDIA_MAX_CONCURRENT` | `2` | Maximum number of media operations (one `fetch_media=true` bulk fetch, one `get_media` download) allowed in flight at once. A caller beyond the limit waits up to 2s for a slot, then gets a retryable "media downloads are at capacity" error; no download is attempted. A negative value falls back to the default of `2`. Only an explicit `0` disables the gate entirely — documented as unsafe, since it removes the one bound that stops concurrent media calls from compounding. |

Rough memory estimate per concurrent media operation, with the raw download
buffer released before marshalling: `~4x` the operation's byte cap (1.33x for
base64 expansion, plus growth overhead in the final JSON marshal). This is an
estimate, not a guaranteed ceiling — `MEDIA_MAX_CONCURRENT` bounds concurrent
downloads and result construction, not the final mcp-go marshal, which
happens after the gate slot is released. Total worst case is roughly
`MEDIA_MAX_CONCURRENT * ~4 * cap` above baseline, where `cap` is
`BULK_MEDIA_BYTE_CAP` for bulk fetches or `MEDIA_DOWNLOAD_MAX_BYTES` for
`get_media`.

Not covered either: `send_media` is outside the gate, and one call can hold
up to `MEDIA_UPLOAD_MAX_BYTES` (default 20 MiB: the `file_url` body, or the
base64 argument plus its decoded bytes), with no limit on how many run at
once. Size the pod limit with concurrent sends in mind, not only with the
formula above.

Exception: for accounts in Local Bridge mode, `get_media` relays the file
from the daemon through `bridgeCall` before the admission gate and before
`mediaJSONResult`, so those relays are bounded by neither
`MEDIA_MAX_CONCURRENT` nor `MEDIA_TEXT_INLINE_CAP_BYTES` (only by the
bridge frame limit, `MaxMediaFrameBytes`). `fetch_media=true` is refused in
Local Bridge mode, so the bulk path is unaffected.

Two new Prometheus series expose the gate's behavior: `mctl_media_inflight`
(gauge, current in-flight media operations) and
`mctl_media_gate_rejections_total{tool}` (counter, admission refusals). A
non-zero rejection rate with the default `MEDIA_MAX_CONCURRENT=2` is a signal
to revisit the limit with the observed traffic, not necessarily a problem on
its own.

Config-only mitigation, without a redeploy, in increasing order of reversal:
`MEDIA_TEXT_INLINE_CAP_BYTES=0` restores inline text-block base64 for a
text-only client; `MEDIA_MAX_CONCURRENT=0` disables the admission gate;
`BULK_MEDIA_BYTE_CAP=20971520` restores the old 20 MiB aggregate cap. The
`mctlhq/mctl-gitops#1450` stopgap (768Mi pod limit, `GOMEMLIMIT=600MiB`)
stays in place until this change has run for a full week with
`mctl_media_inflight` and `mctl_media_gate_rejections_total` observed; only
then should a follow-up gitops PR lower the limit (target ~384Mi,
`GOMEMLIMIT≈300MiB`).

---

<a id="connectrejectionreasons"></a>
## Connect and OAuth callback rejection reasons

Two unauthenticated routes each emit a structured log line naming a `reason`
whenever they refuse a request: `/telegram/connect/done`
(`internal/web/connect.go`, self-connect flow) and
`/oauth/telegram/callback` (`internal/oauth/server.go`, every OAuth client and
the Local Bridge activation flow). The reason vocabulary is deliberately
duplicated as two separate const blocks — `internal/web` must not import
`internal/oauth` — so both packages carry a doc test
(`TestRunbookDocumentsConnectReasons`, `TestRunbookDocumentsCallbackReasons`)
that fails if a new `reason*` const is added without a row here.

Every line also carries a `prefetch` attribute. It is always `false` on these
reject lines — the routes already answered `204` and returned before any
reject path runs — and is kept anyway so one `prefetch=` query matches every
line both routes emit.

| Reason | Routes | Level | Meaning | First action |
|---|---|---|---|---|
| `missing_state` | both | WARN | The callback/done request carried no `state` query parameter at all. | Usually a hand-typed or truncated URL. Not actionable unless the rate is sustained, which suggests a broken client integration. |
| `missing_code` | both | WARN | `state` was present but `code` was not, and no `error` parameter explains why. | Check whether the upstream OAuth provider (Telegram, or `oauth.telegram.org`) changed its redirect shape; otherwise treat as a malformed/truncated redirect. |
| `unknown_state` | both | WARN | The `state` does not match any pending authorization — never issued or already consumed. Both stores report a state past its TTL separately as `expired_state`. | A single occurrence is normal (a reused bookmark, browser back-button, or double-click). A sustained rate suggests a forged or replayed link, or a client retrying a stale redirect. |
| `expired_state` | both | WARN | The `state` matches a pending authorization whose `created_at` is older than `CodeTTL` (default 10 minutes). On the DB-backed store this is `db.ErrOAuthExpired`, checked before the plain not-found case — see item 6 of `mctlhq/mctl-telegram#701`. | A slow user (stepped away from the browser) is expected occasionally. A sustained rate suggests `CodeTTL` is too short for real user behaviour, or clients are not completing the round trip promptly. |
| `exchange_failed` | both | ERROR | The server-to-server Telegram OIDC token exchange (`tgoidc.Exchange`) failed after `code`/`state` validated. The raw error is logged server-side only — it may embed Telegram's token-endpoint response body — and the browser gets an opaque message. | Check the logged `err` for the underlying cause (network failure to `oauth.telegram.org`, a JWKS fetch failure, an expired/replayed `code`). A spike correlates with a Telegram-side outage or a client that raced the code's single-use window. |
| `oidc_error` | both | WARN | The redirect carried Telegram's own `error` parameter — the user cancelled at `oauth.telegram.org`, or Telegram itself refused the request. | Normal at low, steady volume (users who back out of sign-in). A spike suggests users are hitting a problem at the Telegram consent screen itself, not this service. |
| `prefetch_refused` | both | INFO | A browser or crawler prefetch (`Sec-Purpose: prefetch`, or legacy `Purpose: prefetch`) of the single-use callback/done URL was refused with `204` before touching any pending state. Best-effort: Safari sends no prefetch-purpose header, and Firefox's legacy `X-moz: prefetch` is not matched (see both `isPrefetch` doc comments). | Informational; not a failure. Only worth investigating if the real (non-prefetch) request that should follow never arrives. |
| `recovered_redirect` | `/telegram/connect/done` only | INFO | The `state` was unknown/expired, but the browser already carried a valid connect-flow session cookie (set on a prior successful connect), so the request was redirected to `/telegram/connect/manage` (303) instead of shown the "link already used" page. This is a success path, logged under its own reason precisely so it does not inflate `unknown_state`/`expired_state` counts. | Informational; not a failure. If a user reports being redirected to `/manage` unexpectedly, this is the line that confirms why. |

### Startup failure: `auth provider init failed`

`cmd/server/main.go` logs `slog.Error("auth provider init failed; refusing to
start", "auth_mode", ..., "err", ...)` and calls `os.Exit(1)` when
`selectProvider` cannot construct the configured `auth.Provider` — a bad
`AUTH_MODE`, or (since `auth.Provider` construction was hoisted above the
OAuth wiring) a missing signing key or issuer for `local-jwt` mode. The
process does not start in a degraded state; it refuses to start at all. Check
the logged `err` for the specific missing/invalid configuration value, and
`internal/config`'s own `Load` errors (e.g. the `MCP_PATH` root-shadow guard
in item 4 of `mctlhq/mctl-telegram#701`) for a related class of startup
refusal.

## Connect funnel (issue-902)

Every step of the connect flow writes one `audit_logs` row whose `tool_name` starts with
`connect:` (`connect:oidc_callback`, `connect:phone_submitted`, `connect:code_submitted`,
`connect:2fa_submitted`, `connect:failed:<reason>`, `connect:success`). MCP tool calls are
logged to the same table under the bare tool name. The queries below use only `user_id`,
`tool_name` and `created_at`, and run on SQLite and Postgres.

A QR sign-in (#901, behind `ENABLE_ACCESS_QR_ENABLED`) writes `connect:qr_started` and
`connect:qr_scanned` instead of `connect:phone_submitted` and `connect:code_submitted`, and
ends in the same plain `connect:success` row, with `reason = 'qr'`. So the first query below
counts only phone submissions, while the success query counts both methods. Distinct users
who connected by QR:

```sql
SELECT COUNT(DISTINCT user_id) FROM audit_logs
WHERE tool_name = 'connect:success' AND reason = 'qr';
```

`connect:phone_submitted` carries the channel Telegram chose for the code in `reason` (`app`,
`sms`, `call`, `email` or `fragment`; empty for a channel the server does not know and for
rows before #1162's change). Phone submissions that never reached a code row, by channel:

```sql
SELECT p.reason, COUNT(*) AS submitted,
  COUNT(*) FILTER (WHERE NOT EXISTS (
    SELECT 1 FROM audit_logs n
    WHERE n.user_id = p.user_id AND n.created_at > p.created_at
      AND n.tool_name IN ('connect:code_submitted', 'connect:retry:code_invalid', 'connect:failed:code_invalid'))) AS no_code_row
FROM audit_logs p
WHERE p.tool_name = 'connect:phone_submitted'
GROUP BY p.reason;
```

Share of users who signed in with Telegram and then submitted a phone number:

```sql
SELECT
  COUNT(DISTINCT o.user_id) AS signed_in,
  COUNT(DISTINCT p.user_id) AS submitted_phone
FROM audit_logs o
LEFT JOIN audit_logs p
  ON p.user_id = o.user_id
 AND p.tool_name = 'connect:phone_submitted'
 AND p.created_at >= o.created_at
WHERE o.tool_name = 'connect:oidc_callback';
```

Users whose last row is `connect:success` with no tool call after it:

```sql
SELECT s.user_id
FROM audit_logs s
WHERE s.tool_name = 'connect:success'
  AND NOT EXISTS (
    SELECT 1 FROM audit_logs t
    WHERE t.user_id = s.user_id
      AND t.created_at > s.created_at
      AND t.tool_name NOT LIKE 'connect:%')
GROUP BY s.user_id;
```

The audit rows do not record which connect flow (external OAuth client or the self-hosted
wizard) a user took; to split them, join `oauth_refresh_tokens.client_name` on `user_id`.

Share of users active on exactly one day (any row counts as activity):

```sql
SELECT COUNT(*) AS one_day_users FROM (
  SELECT user_id FROM audit_logs
  GROUP BY user_id
  HAVING COUNT(DISTINCT DATE(created_at)) = 1) d;
```

### Re-measuring the funnel over a fixed window (issue-1157)

Use fixed timestamps, never "the last 30 days": a rolling window drifts across releases
and mixes regimes. Start at the Deployment's rollout time, not the GitHub release time
(`kubectl -n labs get deploy labs-mctl-telegram-base-service` conditions, type
`Progressing`). For 0.126.0 that is `2026-11-07T01:38:05Z`, so the window closes at
`2026-11-21T01:38:05Z`. Compare it with the 14 days before rollout. An older 30-day
window also covers the period before QR led the desktop step (0.103.0) and the SendCode
timeouts of October.

The operator accounts to exclude are passed in, and their ids stay out of this public
repository. Run inside `BEGIN READ ONLY`, Postgres only:

```sql
-- psql -v operators=<comma-separated user ids> -v a="'<window start>'" -v b="'<window end>'"
SELECT
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name = 'connect:oidc_callback') AS reached_step,
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name IN ('connect:phone_submitted', 'connect:qr_started')) AS started,
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name = 'connect:qr_started') AS qr,
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name = 'connect:phone_submitted') AS phone,
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name = 'connect:success') AS success,
  COUNT(DISTINCT user_id) FILTER (WHERE tool_name LIKE 'connect:failed:%') AS failed
FROM audit_logs
WHERE tool_name LIKE 'connect:%'
  AND created_at >= :a::timestamptz AND created_at < :b::timestamptz
  AND user_id NOT IN (:operators);
```

Reading the result:

- `connect:oidc_callback` is written after the identity check, for a user who is about to
  be shown the next step. A user with a live session takes the fast path and writes no
  row. Before #1161 the next step for the built-in wizard was the Permissions screen;
  since then it is the phone or QR page. For external clients it was always the phone or
  QR page. So call it "reached the step after OIDC", not "signed in".
- `started / reached_step` is the headline share. Both columns keep their meaning across
  these releases, so the share can be compared across #1161.
- `connect:failed:timeout` is written when the 90 s SendCode wait expires, but production
  holds no such row, although `mctl_login_phone_step_total{result="timeout"}` counted 25 in
  October. Read the metric for timeouts. It includes operators and resets on each deploy.
- Since 0.98.1 a wrong code with attempts left writes `connect:retry:code_invalid`, and only
  a terminal failure writes `connect:failed:code_invalid`. Count both when comparing eras.
- `telegram_accounts.revoked_reason = 'superseded'` with no Telegram account id on the row
  is the row a login wrote for itself midway, not a re-login over a live session.
- At about 40 users the share carries roughly plus or minus 13 points. Decide what change
  counts before reading the result.
- Every deploy in the window restarts the single pod (Recreate strategy): it cuts in-flight
  logins and resets process counters. List the window's deploy times next to the result.

`connect_first_call` rows are deleted 7 days after they are classified, so one read at the
end of a 14-day window misses its first half. Save this aggregate on days 6 and 12 and at
the close, so the copies overlap. Take each `granted_day` from the first copy saved after
that day ended, because a later copy may already have lost its rows:

```sql
SELECT DATE(granted_at) AS granted_day, client, outcome, COUNT(*)
FROM connect_first_call
WHERE granted_at >= :a::timestamptz AND granted_at < :b::timestamptz
  AND user_id NOT IN (:operators)
GROUP BY 1, 2, 3
ORDER BY 1, 2, 3;
```

## Login bot `/start` and onboarding (issue-679)

A `/start` the client sent to the login bot records "the bot may now message
this client". It arrives by one of two paths that share one business rule
(`bot.RecordBotStartTx`):

- **Production: the bot-start bridge.** The login bot's webhook belongs to
  mctl-agent. mctl-agent recognises a private `/start` and calls
  `POST /internal/bot-start-observations` with exactly
  `{"update_id", "telegram_id", "observed_at"}` (Telegram's `update_id`,
  `message.from.id`, `message.date` as RFC 3339). No text, payload, internal
  user id or state ever crosses: the Telegram id is resolved here.
- **Dev/local only: the long-poll receiver** (`BOT_RECEIVER_ENABLED`,
  issue-619), for bots without a webhook. See "Login-bot update receiver" for
  why it must stay off in production.

### The bot-start bridge

- **Auth.** `Authorization: Bearer <BOT_START_BRIDGE_TOKEN>`, compared in
  constant time; minimum 32 characters. Unset: the route is not mounted at all
  (404), and startup logs `bot-start bridge disabled`. Set but shorter than 32:
  startup fails before anything else is opened (`BOT_START_BRIDGE_TOKEN is
  set but unusable: bot-start bridge token is shorter than 32 characters`;
  the token itself is not logged), so a misconfigured pod never
  becomes ready rather than silently 404ing every forwarded `/start`. The route
  sits outside `auth.Middleware` and the MCP surface; it is not an MCP tool and
  accepts nothing but this observation. The authenticator is an interface
  (`bot.BridgeAuthenticator`), so the shared token can later be replaced by a
  Kubernetes service-account token review without touching the handler.
- **Responses.** `202 {"status":"accepted"}` for every authenticated,
  well-formed observation — known client, unknown id, ambiguous id, duplicate
  — so the caller learns nothing about who is a client. `401` missing or wrong
  token. `400` any other field (including `user_id`), a repeated field, a
  field not spelled exactly in lowercase (`UPDATE_ID` is not `update_id`),
  trailing data, a non-positive id, or an `observed_at` that is missing or
  more than 5 minutes in the future. `413` a body over 4 KiB. `503` a database or handler
  failure: retry with the same body.
- **Idempotency.** `update_id` is the key in `bot_updates`, as for the
  receiver. A repeat is counted `duplicate` and changes nothing; a row whose
  earlier dispatch failed is processed by the retry. An `update_id` already
  stored for another chat or kind is never dispatched as this one: it is
  answered `202`, counted `routing_mismatch` and logged at Warn without ids.
  A correct forwarder never produces it, so any count is worth investigating.
- **Recovery is the caller's retry, and nothing else.** In production no
  sweeper exists for a stranded bridge row: the receiver's pending-row sweep
  runs only inside the long-poll receiver, which is off. A row accepted on a
  `503` stays unprocessed until the caller resends the same body. The
  mctl-agent forwarder therefore retries on every 5xx (and on a transport
  error) with the identical `update_id`; a forwarder that gives up leaves that
  `/start` unrecorded.
- **Ordering.** `observed_at` is the observation time. A `/start` older than a
  stored conclusive outcome (for example a later `blocked` from a broadcast)
  does not overwrite it.
- **Metrics and logs.** The same `mctl_bot_updates_total{kind="start_command"}`
  series as the receiver, with the same split: `dispatch_error` is the
  database or routing failing, `handler_error` is the business rule failing,
  plus the bridge-only `routing_mismatch`. Error text is logged only after
  removing the token, the request's ids and phone-like digit runs; never
  message text.
- **Config.** `BOT_START_BRIDGE_TOKEN` on this service; the same value goes to
  mctl-agent through Vault/ExternalSecret (never in mctl-gitops values, which
  is public). Rotate by writing a new value to both and restarting both; until
  both have it, forwarded observations get 401 and mctl-agent should retry.
- **NextOffset.** Bridge rows share Telegram's `update_id` space and count
  toward the receiver's `NextOffset`. Harmless: the receiver cannot run on a
  webhook-owned token, and an update the bridge holds is durably owned.

### Handler semantics (both paths)

- **Kind (receiver).** A private `message` whose first entity is a `bot_command` at offset 0
  naming `/start` (bare, `@<bot>`-suffixed, or with a payload) is stored with
  kind `start_command`. Only that classification is kept; the text and payload
  are never held, logged or stored. Any other `message` keeps kind `message`,
  has no handler and ends `no_handler` (inert).
- **Effect.** The handler upserts `client_bot_reachability` with
  `state = reachable`, `reason_code = bot_start`, `source = bot_start`, in the
  dispatch transaction, and the update ends with outcome `reachability_recorded`
  in `mctl_bot_updates_total`. It changes no notification preference and sends
  nothing. A chat that is unknown, not private or ambiguous ends `unknown_chat`
  and records nothing.
- **Config.** `TELEGRAM_LOGIN_BOT_USERNAME` (optional) is the bot username used
  for the `https://t.me/<username>?start=onboarding` link on the connect success
  page and the manage page. An invalid value is ignored with a startup warning;
  without it the pages show plain-text instructions.
- **Rollout order.** Release this service with the bridge (route unmounted
  until configured) -> store `BOT_START_BRIDGE_TOKEN` in Vault for both
  services and wire it via a mctl-gitops PR (`TELEGRAM_LOGIN_BOT_USERNAME` in
  the same PR) -> release mctl-agent's forwarder -> live proof: onboarding,
  `/start`, reachability `reachable` with `source = bot_start`, explicit
  category preferences saved, a broadcast preview respects them.
  `BOT_RECEIVER_ENABLED` stays off throughout; this supersedes the earlier
  order that enabled the receiver.
- **Rollback.** Unset `BOT_START_BRIDGE_TOKEN` (or stop mctl-agent forwarding)
  to stop inbound writes. Rows with
  `source = bot_start` are valid observations; to remove them run
  `DELETE FROM client_bot_reachability WHERE source = 'bot_start'`.
- **Known limitation: external OAuth clients.** The "Choose your
  notifications" onboarding step (and the Start-the-bot link) is rendered only
  by `internal/web`'s self-hosted connect wizard success page
  (`connectSuccessTemplate` in `internal/web/connect.go`). External OAuth
  clients (claude.ai, chatgpt.com) complete via `internal/oauth`'s own
  `renderConnectSuccess` interstitial and never see this prompt. What such a
  client can do today:
  - **The manage page is not directly reachable.** `/telegram/connect/manage`
    authenticates a browser only with a Bearer token or the connect session
    cookie (`internal/auth/localjwt` `Provider.Authenticate`). That cookie is
    minted solely by `/telegram/connect/done` (`oauth.ExchangeConnect`, the
    built-in self-connect client `oauth.ConnectClientID`); the external OAuth
    flow never sets it. Opening
    `/telegram/connect/manage` from such a browser renders "Sign in to manage
    your session" with a link to `/telegram/connect`.
  - **Through the wizard.** Completing the `/telegram/connect` wizard once in
    that browser (Telegram sign-in, permissions, phone if no session yet) sets
    the cookie and lands on the success page, which carries the onboarding
    step; the manage page is reachable from then on.
  - **Through MCP.** The client can call `get_my_notification_preferences` /
    `set_my_notification_preferences` with its own OAuth token; a save there is
    the same explicit, recorded choice.
  Until one of these happens, product updates stay off by default for that
  client (authentication is not consent). Surfacing the step on the OAuth
  success page is an open owner decision, not part of issue-679.

## Human-input (agent clarification) adapter

Flags: `HUMAN_INPUT_ENABLED` (default `false`; requires `WORK_CONTEXT_ENABLED=true`, refused at startup otherwise) and `HUMAN_INPUT_POLL_INTERVAL` (default `30s`, minimum `10s`). The startup log line `human input adapter` shows whether it is on. With it off there is no poller goroutine and `/mctl input` is an unknown command.

Metrics (exported without the `mctl_` prefix, as named in issue-571): `human_input_telegram_events_total{event,outcome}` with events `delivery_attempt`, `delivered`, `response_received`, `response_submitted`, `response_rejected`; `human_input_telegram_deliver_latency_seconds` (delivery row queued to sent) and `human_input_telegram_respond_latency_seconds` (delivered to answer accepted). Outcomes on `response_rejected` are `superseded` and `not_active` (stale, expired or already answered questions), `answer_invalid`, `not_eligible` (answers from accounts the platform does not accept) and `link_*`. `response_submitted{outcome="unconfirmed"}` counts HTTP 202 `pending_delivery` answers the workflow has not confirmed yet. `delivery_attempt{outcome="undeliverable"}` counts pending requests this surface cannot render or answer (a `multi_choice` or `structured` type, no options, `can_respond: false`), logged once per request version with the reason as `outcome`.

Dormant actors: a 403 `link_not_found`/`link_revoked`/`link_expired` on the poll sets `human_input_actors.dormant_until` with exponential backoff (1 min doubling to 1 h) and records the class in `last_error`. This only stops wasted polling; it is not an authorization decision. Running `/mctl link`, `/mctl work status` or `/mctl input status` clears it. To inspect: `SELECT user_id, dormant_until, fail_count, last_error FROM human_input_actors`.

A request missing from one successful list is not closed on that basis: the poller reads `GET /api/v1/human-input/{request_id}` and closes the row only when mctl-api says it is no longer pending for that hash (or answers 404). A failed list or read, and the `unknown` state, change nothing.

Logs carry only `request_id`, `work_item_id`, `delivery_id`, `tg_message_id`, `outcome` and `correlation_id` (a per-call id this side generates and sends as `X-Request-Id`; mctl-api does not log it, so join with mctl-api's logs on `request_id`); question text, reason text, option labels and answers are never logged (`question`, `options`, `answer`, `value` are also in the slog redaction list; `reason` deliberately is not, because it is an ordinary operational key elsewhere, and `TestLogsCarryNoContent` holds the invariant for it).

Rollback: set `HUMAN_INPUT_ENABLED=false` and restart. Queued but unsent messages can be retired with `UPDATE owner_notifications SET status = 'failed' WHERE kind = 'human_input' AND status = 'pending'`. The `human_input_deliveries` and `human_input_actors` tables are additive and can stay.

## Assistant registry (issue #1020)

Flag: `ASSISTANT_REGISTRY_ENABLED` (default `false`; requires
`MCTL_SURFACE_TELEGRAM_TOKEN`, refused at startup otherwise). It reuses
`MCTL_API_BASE_URL`. The startup log line `assistant registry` shows whether
it is on. With it off, `PUT /api/admin/agent/install` uses the compiled-in
catalog and nothing calls mctl-api.

With it on:

- An install fetches the definition from mctl-api, checks its digest
  against the registry's `contentHash`, and stores it in
  `assistant_definitions` in the same transaction as the install revision.
  `503 assistant registry unavailable` means mctl-api could not be read:
  check its health and the surface token, then retry. `502 ... digest
  mismatch` means the registry holds a document whose content is not the
  digest it reports: do not retry, republish the version from the CI
  `assistants-materialized` artifact.
- Claims render from the stored definition and never call mctl-api; a
  restart while mctl-api is down changes nothing for installed accounts.
- A refresh reads every pinned version's lifecycle every 5 minutes; failures
  are logged as `assistant registry: lifecycle refresh failed`. A claim that
  answers `503 assistant disabled in the registry` is a version disabled in
  mctl-api: reinstall the account on another version.
- After 24 hours without a successful read, the lifecycle is unknown and the
  account's claims answer `503 assistant registry unreachable, lifecycle
  unknown`. The owner gets one alert per outage ("Your assistant
  name@version has stopped taking new messages ..."), logged as
  `assistant registry: lifecycle unknown, owner notified`. Jobs stay queued
  and run once a read succeeds; nothing else is needed.

To see what is stored:

```sql
SELECT digest, name, version, lifecycle, lifecycle_checked_at
  FROM assistant_definitions ORDER BY name, version;
```

Rollback: turning the flag off stops the refresh and the lifecycle gate;
claims keep rendering from the stored definitions.

Legacy digest: installs made while main carried #1023 but not yet #1025
pinned hr-recruiter@0.1.0 under the earlier digest scheme
(`sha256:715ac8851f4c7a0600d74a1a8acfdaa1c58bec3dcb90608034006828a231ae29`).
The schema migration clears exactly that value on startup, so those
accounts use the embedded catalog like an account that never pinned a
digest. A claim that answers `500 assistant instructions unavailable` for
any other pinned digest without a stored definition needs a reinstall.

## Assistant forks (issue #1043)

Flag: `ASSISTANT_FORKS_ENABLED` (default `false`). The startup log line
`assistant forks` shows whether it is on. Turning it off is the global kill
switch for private forks: `fork_assistant`, `update_fork` and installs of a
fork answer `forks_disabled`, and the claim of every account that runs a
fork answers `503 assistant fork may not run: forks are off, or the mode is
guarded` with its jobs left queued. `delete_fork` keeps working, so owners
can still remove their data. There is no per-fork admin switch: to stop the
forks of one catalog version, disable that version in the registry; every
fork of it stops within one refresh, as a pinned catalog version does.

The same `503` for one account with forks on means its profile's mode is
`guarded`. No fork version runs guarded before P4.3 promotion; set the mode
to `observe` (the policy engine already treats it as observe).

A fork lives in `assistant_forks`, sealed with the owner's key; the
instructions are never in a log, an audit row or a tool result. An audit
row of a fork write names `fork:<name>@<version> <digest>`. A claim that
answers `500 assistant instructions unavailable` for a fork account means
the pinned fork version or its base snapshot is missing: the owner
reinstalls a version that exists (`list_assistants` shows them).

## Schema migrations on Postgres

Every replica runs `db.Migrate` at startup. On Postgres it first takes the
session-level advisory lock `0x6d63746c74670001` (7882271781986697217) on
one connection and runs every migration step on that connection, so two
replicas starting together migrate one after the other instead of racing
`CREATE ... IF NOT EXISTS` into a duplicate-key error on `pg_class`. A
replica that has to wait logs `migrate: another instance holds the
migration lock; waiting`. A startup stuck there means the holder is stuck:
find it with

```sql
SELECT pid, state, query_start, query FROM pg_stat_activity
 WHERE pid IN (SELECT pid FROM pg_locks WHERE locktype = 'advisory'
               AND ((classid::bigint << 32) | objid::bigint) = 7882271781986697217);
```

and terminate that backend (`pg_terminate_backend(pid)`) only once its pod
is gone; ending the session releases the lock. A failed lock or unlock
fails startup, and a connection whose lock state is unknown is closed, not
returned to the pool. SQLite takes no lock (one process).

## Personal Assistant bot webhook and outbox (issue #1313 slice d2)

Everything here exists only while `PA_ENABLED=true`. With the PA off the
monitor does not start, its gauges are never created and no alert below
can fire. The rules are in `deploy/alerts/mctl-telegram.rules.yaml`
(group `mctl-telegram-pa`) and are not deployed yet: porting them to the
mctl-gitops vm-rules is part of enabling the PA (#1318).

- **Server wiring (#1343).** With `PA_ENABLED=true` the server builds the
  run loop: the webhook's update handler is `pa.Conversations`, and the
  worker routes `/api/pa/v1/jobs/{claim,turn,reply}` are mounted. Startup
  refuses an enabled PA without `ENCRYPTION_KEY` (it keys the conversation
  state, under its own HKDF info) or without `AUTH_MODE=local-jwt` and a
  set `OAUTH_JWT_SIGNING_KEY` (it signs the pool and pa-job tokens, issuer
  `PUBLIC_BASE_URL`; shared-hmac's shared secret and the legacy
  `OAUTH_JWT_SECRET` fallback are refused, because another service holds
  them). The run loop has no
  tools: the connector's tool route is not mounted and the dispatcher does
  not run until the tools slice (#1314). The outbox retry loop runs every
  15s. On shutdown the server stops serving first and then waits, at most
  20s, for deliveries already started; one still running is abandoned and
  its row becomes `unknown`, never resent.
- **Fragment format and rollback (#1664).** New conversation fragments are
  sealed in format v2, which also binds `pa_fragments.after_seq`. v1 rows
  written before the upgrade stay readable. A release older than this change
  cannot open v2 rows: after a rollback, a job whose conversation holds one is
  cancelled as unreadable until that conversation expires
  (`PA_CONVERSATION_TTL`, at most 24h).
- **Consent prompt and command answers (#1348).** The conversation's own
  answers -- the consent prompt with its "I agree" button, and the answers
  to `/new`, `/forget`, `/consent`, a pressed button and a refused message
  (rate limit, too long) -- are `pa_outbox` rows of their own: no job,
  keyed by principal and Telegram update (`update_id`), with
  `kind` naming the server text and, for the prompt only, `button` holding
  the opaque callback id. They are written in the update's transaction,
  so an update that rolls back leaves none, and the webhook starts
  delivering them once the update committed. They follow every outbox
  rule below (order per principal, send-once, `unknown` never resent) and
  count to the same `mctl_pa_outbox_total` outcomes. `/forget` and consent
  withdrawal do not delete them: they carry no conversation content. A
  prompt is sent with exactly `convo.ConsentText`, the text its button's
  hash binds; a button pressed after the text changed is answered with a
  fresh prompt. Startup migrates a `pa_outbox` created before #1348 (it
  drops the `NOT NULL` of `job_id` in place on Postgres, and rebuilds the
  table on SQLite); its rows are kept.
- **Rollback below #1348.** A build from before #1348 reads `job_id` as a
  plain integer, so a single pending conversation row (`job_id` NULL)
  makes its `ClaimPAOutbox` fail on every pass, for every principal, and
  its `/forget` would delete such rows. Before rolling back past this
  release once PA has run, scale to zero and delete them:
  `DELETE FROM pa_outbox WHERE job_id IS NULL`. Their answers are lost,
  which is the price of the rollback; roll forward instead where you can.
  This is also why `PA_ENABLED` must only be turned on once every replica
  runs a build with #1348: an older pod in the same rollout claims the
  same table.
- **Conversation taint (#1321).** The same holds for the durable
  conversation taint: a build from before #1321 appends forwarded text and
  returns tool results without raising `pa_conversations.tainted`, so a
  conversation opened clean by a newer pod could stay clean beside an
  older one. Turn `PA_ENABLED` on only once every replica runs a build
  with #1321. The column is added with default 1, so rows from before it
  read as tainted.
- **Callback answer.** Once a press's update committed, the server answers
  its callback query (`answerCallbackQuery`, no text) so the client stops
  the spinner on the button; the reply itself is an outbox row as above.
  It is best effort: it runs after the commit, on its own 10s deadline, is
  never retried, and never fails or repeats the update. A duplicate,
  failed or given-up update is not answered. Outcomes are counted in
  `mctl_pa_callback_answers_total{outcome="answered|failed"}`; `failed`
  (logged as `pa callback not answered`) only leaves the spinner running
  until the client gives up, and needs no action unless it is most of
  them, which points at the bot token or egress to api.telegram.org.
- **Expired prompt button.** A consent prompt held back (flood waits, an
  outage) until its button would resolve for less than 5 more minutes, or
  whose callback id is gone, is not sent: the row becomes `dropped` and is
  counted `mctl_pa_outbox_total{outcome="button_expired"}`. The principal
  got no prompt for that message; their next message gets a fresh one. A
  button that could not be read is not dropped: the row is retried.
- **Reused update id.** Telegram may hand out an update id again after a
  week without updates; the dedup row (48h) is gone by then, so the update
  runs. If a conversation reply for that principal, update id and kind
  already exists, the new one is not queued: it is logged
  (`pa reply not queued: update id already has this reply`) and counted
  `mctl_pa_outbox_total{outcome="update_reused"}`. The update itself is
  accepted. Any non-zero count means a principal missed an answer.
- **Webhook URL.** `PA_ENABLED=true` without a valid `PA_WEBHOOK_URL`
  refuses to start; there is no fallback to polling (owner decision on
  #1313, 2026-11-20).
- **Monitor.** Every 5 minutes the server reads `getWebhookInfo` with
  `PA_BOT_TOKEN` and compares it with `PA_WEBHOOK_URL` and the expected
  `allowed_updates` (`message`, `callback_query`). It exports
  `mctl_pa_webhook_info_up` (1 readable, 0 not), `mctl_pa_webhook_info_ok`,
  `mctl_pa_webhook_problem{problem}`,
  `mctl_pa_webhook_problem_checks_total{problem}` (readable checks that
  found the problem), `mctl_pa_webhook_pending_updates`,
  `mctl_pa_webhook_info_last_error_timestamp_seconds` and
  `mctl_pa_webhook_info_last_success_timestamp_seconds`. A failed read sets
  `up` and `ok` to 0 and withdraws the per-state series: an unreadable
  webhook is an unknown state, never a healthy one. Logs name problems and
  counts only, never the URL Telegram reports or its error text.
- **setWebhook.** The server never registers the webhook. `pa.SetWebhook`
  exists for the operator step of #1318 and nothing in the server calls it
  (a guard test enforces that).
- **Outbox.** Every PA reply and notice (budget hold, run failed, request
  dropped, answer too long, and the conversation-level answers above) is written to `pa_outbox` in the transaction of
  the state change that owes it. Delivery starts after the request that
  wrote the row has been answered, on a context of its own, so neither a
  slow Telegram nor a worker that hangs up delays or cuts it off; the
  background pass (every 15s) retries whatever is left due. Each row is
  claimed right before its own send, so its 2-minute lease covers one send.
  Send-once: only a failure known to have left the message undelivered is
  retried (a failure before the request was written, or an explicit Bot API
  429 or 5xx, honouring `retry_after`), with backoff (15s doubling, at most
  10m, 8 attempts). A Bot API 4xx other than 429 fails the row at once. It
  is counted `refused` when the principal caused it: a 403 saying the bot
  was blocked or kicked, the user is deactivated or never started the bot,
  or a 400 "chat not found". Every other 4xx, an unexplained 403 included,
  is `failed`, which pages. Anything
  that may have reached Telegram (a connection dropped after the request
  was written, an unreadable or malformed answer) makes the row `unknown`,
  and so does a row still `sending` when its lease runs out: it is never
  sent again, because a duplicate is worse than a gap (owner decision on
  #1313, 2026-11-20: a lost reply is an accepted residual risk). A long reply goes out
  in parts and `sent_parts` records each part Telegram accepted, so a retry
  resumes after them. A reply whose conversation was closed, forgotten or
  withdrawn before it went out is dropped with it; `/forget` also deletes
  the principal's pending job notices.
- **Draft streaming (#1431, `PA_STREAMING_ENABLED`).** Off by default. With
  `PA_STREAMING_ENABLED=true` on the server and `AGENT_PA_STREAMING=true`
  on the worker, a run shows its answer as it is written, and a fixed
  status line while a tool runs ("Reading messages…"), as a Telegram
  draft (`sendMessageDraft`) in the principal's private chat. The server
  reads the flag from its environment on every claim, draft, tool status
  and refresh; any value but `true`/`false` is logged as unreadable and
  treated as off (drafts refused, replies unaffected). The answer is
  streamed only with both switches on. The tool status line needs the
  server flag alone, so it also shows for a worker that does not stream.
  A server without the flag runs exactly as before. Turn the server flag on only once
  every replica runs a build with the draft route; a worker that gets
  `404` from it stops streaming that job and still replies. What does not
  change with the flag on: the reply is stored, rendered, queued in the
  outbox and sent once, and the run's cost is settled the same way (a
  streamed model call that reports no usage settles at the full
  reservation). Limits: at most one draft per 700 ms and 120 per attempt
  per job (`429` beyond that, counted on the replica that got the
  request); a shown draft is re-sent every 20 s, each time only after the
  run gate (consent, conversation, allowlist, kill switches) passed again;
  the typing status stops once the first draft is shown. Presence lives
  on the replica that handed out the claim: a draft request that lands on
  another replica is answered `{"shown": false}` and nothing is shown.
  Rollback: set the flag to `false` (or unset it); drafts stop at the
  next request and the one on screen lapses within about 30 s.
- **Where a run's time goes.** `mctl_pa_run_phase_seconds{phase}` is a
  histogram per phase: `queue` (job created to claimed), `model` and `tool`
  (each summed over the run), `run` (claimed to reply) and `total` (created
  to reply). Each finished run also logs one `pa run timing` line with the
  job id, turns, tool calls and the same durations in milliseconds; it
  carries no principal and no text. `tool` is absent for a run that called
  no tool. The timing is kept in the replica's memory, so a run whose
  requests reached more than one replica is not given phase samples: a
  missing sample means "not observed", never "fast". A run that ended
  without a reply is observed in `mctl_pa_run_unanswered_seconds{outcome}`,
  and every terminal run is counted once in
  `mctl_pa_run_observations_total{completeness,reason}`. The `delivery`
  phase is the time from the reply being queued to its terminal send
  outcome. See [PA telemetry inventory](#pa-telemetry-inventory).
  `queue` and `total` start at the job's creation, so a job claimed again
  after a released or expired attempt counts the earlier attempts as wait.

<a id="mctlpawebhookinfounreadable"></a>
### MctlPAWebhookInfoUnreadable

More than a fifth of the checks in the last 30 minutes were unreadable
(`avg_over_time(mctl_pa_webhook_info_up[30m]) < 0.8` for 5 minutes),
in a row or on and off. The server log has
`pa webhook info unreadable` with the reason (`refused (HTTP 401)` means
the bot token is revoked; a transport error means egress to
api.telegram.org is failing). Until it reads again the webhook state is
unknown: check it by hand with `getWebhookInfo` from a trusted machine.

<a id="mctlpawebhookinfostale"></a>
### MctlPAWebhookInfoStale

No readable check for 30 minutes. If `up` is 0 this follows the alert
above. If `up` is 1, the monitor goroutine stopped: restart the pod and
open an issue.

<a id="mctlpawebhookmisconfigured"></a>
### MctlPAWebhookMisconfigured

`url_changed`: Telegram delivers PA updates somewhere other than
`PA_WEBHOOK_URL`. Treat it as a possible token compromise: rotate
`PA_BOT_TOKEN` with BotFather, then re-register the webhook (#1318).
`allowed_updates_changed`: the webhook was registered with another update
list; re-register it with the operator helper. The alert fires once two
checks within 20 minutes have seen the same problem, counted by
`mctl_pa_webhook_problem_checks_total{problem}`: one bad check stays
silent, while a URL that flips between checks, or an unreadable check in
between, still fires on the second bad one. It counts checks rather than
samples of `mctl_pa_webhook_problem`, which holds one check's value for
the whole 5-minute interval and so shows a single check as several
samples. The gauge must also have read 1 within the same 20 minutes, so an
old count from an earlier incident cannot page after a scrape gap. Under
Prometheus the first check after a start is not counted, so there it fires
at the third bad check.

<a id="mctlpawebhooksecretrejected"></a>
### MctlPAWebhookSecretRejected

Telegram's latest delivery error is our 401: the `secret_token` it was
given differs from `PA_WEBHOOK_SECRET` (usually a secret rotated in Vault
without re-registering the webhook). Re-register with the current secret;
`mctl_pa_updates_total{outcome="bad_secret"}` rises at the same time.
Telegram never reports the configured secret, so this alert is inferred
from a recent 401 in `last_error_message`; the owner accepted that heuristic
on #1313 (2026-11-20).

<a id="mctlpawebhookdeliveryerrors"></a>
### MctlPAWebhookDeliveryErrors

Most checks in 30 minutes saw a new delivery error. Check the ingress and
the pod; `mctl_pa_updates_total` by outcome shows what the webhook answers.

<a id="mctlpawebhookbacklog"></a>
### MctlPAWebhookBacklog

More than 100 updates are waiting at Telegram for 15 minutes. This
threshold and the bad-secret one below were confirmed by the owner on #1313
(2026-11-20) and are revisited once there is real traffic. Usually it
follows delivery errors; once they stop, Telegram drains the queue.

<a id="mctlpawebhookbadsecretburst"></a>
### MctlPAWebhookBadSecretBurst

More than 20 requests without the right secret in 15 minutes. Without
`MctlPAWebhookSecretRejected` it is someone probing the public URL; the
webhook refuses them before reading the body.

<a id="mctlpaoutboxundelivered"></a>
### MctlPAOutboxUndelivered

`failed`: a message used its attempts, could not be built, or got a Bot
API 4xx that is not the principal's doing: any 400 other than "chat not
found" (a request we built wrong), or a 401 or 404 (a bad or revoked
`PA_BOT_TOKEN`; check the token first after a rotation). None of these is
retried. `unknown`: a send may have reached Telegram (connection lost after
the request went out, an unreadable answer, or the pod died mid-send) and
is not resent; ask the principal whether it arrived if it matters.
`refused` is counted but does not fire this alert: it is only a 403 (the
principal blocked the bot) or a 400 whose description says the chat was
not found, both the principal's choice. `claim_error`: `pa_outbox` could
not be read; nothing was sent and the rows stay due. `button_expired` and
`update_reused` do not fire this alert either: see "Expired prompt button"
and "Reused update id" in the outbox section above. Inspect rows by principal with `Store.PAOutboxRows`;
rows carry no message text.

## MctlPAWorkerDown — production PA worker down (issue #1539)

### Symptom

- Fewer than 10 of the about 20 expected successful scrapes of
  `labs-agent-worker-pa-base-service` in the last 10 minutes, for 5 more
  minutes. Messages to the production bot wait or go unanswered.
- The alert does not fire for a worker that serves `/metrics` but cannot
  claim or finish jobs: if the bot is silent without this alert, read the
  worker log for `pa worker: claim failed` and `pa worker: job finished`.

### Likely causes

- `replicaCount: 0` in `services/labs/agent-worker-pa/values.yaml`
  (mctl-gitops), for example after a rollback. Silence the alert then.
- A crash loop: the pool token is expired or revoked (the worker stops when
  its credential is refused), an env value is refused at startup, or one of
  the three ExternalSecrets is not synced.
- The scrape itself is gone: `VMServiceScrape` `mctl-telegram-pa-worker`.

### Diagnostic queries

```promql
up{namespace="labs", service="labs-agent-worker-pa-base-service"}
sum(sum_over_time(up{namespace="labs", service="labs-agent-worker-pa-base-service"}[10m]))
```

### Remediation

- Check the pod state, restart count and last termination reason, then the
  log of the previous container.
- Pool token: mint a new one (`POST /api/agent/pool-token`, pool_name
  `agent-worker-pa`), write it to its Vault path without printing it, wait for
  the ExternalSecret to sync and restart the pod, because the token is read
  from the environment at start. Revoke the old token's jti.

## Personal Assistant: who may use it, and disabling one principal (issue #1318)

Both controls exist only while `PA_ENABLED=true`, and both are checked at
ingress (every update) and again at every run step (claim, turn, tool
admission, reply), so neither needs a restart.

- **Preview allowlist (`PA_ALLOWED_PRINCIPALS`).** A comma-separated list
  of Telegram user ids. Only those principals may use the PA. Unset or
  empty allows nobody: the server starts, logs `pa allowlist is empty:
  every principal is refused`, and answers every message with the fixed
  "not available" reply (owner decision on #1318, 2026-11-21). A malformed
  entry (empty, not a positive integer) refuses startup with an error that
  names the variable but not its value. Changing the list takes a rollout.
- **Disable one principal.** Call the tg MCP tool
  `set_pa_principal_disabled` (scope `admin:users`; not on the shared
  portal surface) with `telegram_id`, `disabled: true` and a one-line
  `reason` (at most 200 characters). Re-enable with `disabled: false`.
  Read the state with `get_pa_principal_status` (`admin:users` or
  `admin:users:read`). The call is audited to the admin; the row in
  `pa_principal_disables` records the admin's user id, the time and the
  reason, and survives the principal's account deletion.
- **What the principal sees.** A disabled (or not allowed) principal gets
  one fixed reply, "The assistant is not available for your account.
  /forget still deletes your conversations.", to each message; nothing they
  send is stored or queued and no consent prompt is offered. `/forget` and
  `/consent withdraw` still run. A request already running is cancelled at
  its next step, its reservation is held, and the principal is told once
  (outbox kind `principal_stopped`). A tool call refused for this reason is
  audited `refused` with `reason=principal_disabled` or
  `reason=principal_not_allowed`.
- **Unreadable status.** If `pa_principal_disables` cannot be read, the
  update is answered 5xx for Telegram to retry and nothing is stored; a
  run step is refused as unreadable and the job is kept, never treated as
  "not disabled".

## Personal Assistant catalog pin (issue #1315)

The PA dispatcher compares each catalog server's live `tools/list` with the
committed pin (`internal/pa/catalog/pin.json`) before every call, cached at
most 60s per connection and authority revision. A pinned tool whose
descriptor changed or disappeared is denied (`tool_changed`); a tool the pin
does not know is denied (`not_pinned`) and is not drift. Everything here is
inert unless `PA_ENABLED` and `PA_EXTERNAL_TOOLS_ENABLED` are both on.

The card emitter asks the server for the tool, uncached, when a write is
decided, and the write executor once more before it sends an approved or
lowered write. A call that either listing refuses is
counted in `mctl_pa_write_listing_refusals_total{server,reason}`: the
listing could not be read or used (`server_unavailable`, `listing_stale`,
`internal`), or the tool in it is not the one the pin and the card name
(`not_pinned`, `no_write_path`, `unknown_server`, `tool_changed`). The same
refusal is in `mctl_pa_dispatch_total{status="refused"}` under the same
reason when the executor refused it, where it cannot be told from a refusal
that asked no listing. `MctlPAWriteListingRefused` reads the counter. It stays
at 0 while `PA_WRITES_ENABLED` is off.

<a id="mctlpawritelistingrefused"></a>
### MctlPAWriteListingRefused

A write was refused because of the server's fresh `tools/list`
(`mctl_pa_write_listing_refusals_total{server,reason}` grew). Nothing was
sent, and the principal was told.

1. `server_unavailable` or `listing_stale`: check the server and its last
   release, and `mctl_pa_pin_listing_failures_total`.
2. `tool_changed` or `not_pinned`: follow `MctlPAPinDrift`.
3. `no_write_path`, `unknown_server` or `internal`: a wiring defect. Switch
   writes off (`PA_WRITES_ENABLED=false`) and read the server log.

<a id="mctlpaauditeventsstuck"></a>
### MctlPAAuditEventsStuck

The minute sweep that appends queued audit events (a permission granted or
revoked, an approval cancelled) to the per-user audit chain keeps failing.
`mctl_pa_audit_events_queued` is the queue after the last pass; it is absent
while the queue cannot be counted.

1. `queue_unreadable`: check the database.
2. `append_failed`: the log line `pa audit event not appended` names the queue
   id, the tries and the error. The event stays queued; fix the cause and the
   next pass appends it. Do not delete the row.

<a id="mctlpapindrift"></a>
### MctlPAPinDrift

`mctl_pa_pin_drift{server}` has read 1 for 5 minutes. The drifted tools are
already refused, so there is no data exposure to stop; the work is deciding
whether the change is legitimate.

1. Break the denials down by reason:
   `mctl_pa_pin_denied_tools{server="<server>"}` and
   `sum by (reason) (rate(mctl_pa_dispatch_total{server="<server>",status="refused"}[15m]))`.
2. If every pinned name is denied and the live names carry a `tg_` prefix,
   the endpoint points at the MCP gateway instead of tg directly. Fix the
   endpoint configuration; do not pin the prefixed names.
3. If the upstream release changed a descriptor on purpose, update the pin
   through a reviewed PR
   (`go test ./internal/pa/catalog -run TestPinMatchesUpstream -update-pin`). Do not loosen the comparison.
4. If nobody released the server, treat it as tampering: disable the
   server's flag (`PA_SERVER_<NAME>_ENABLED=false`) and investigate.

<a id="mctlpapinlistingunknown"></a>
### MctlPAPinListingUnknown

`mctl_pa_pin_listing_unknown{server}` has read 1 for 15 minutes while PA calls
reached the server: no connection has read the server's `tools/list`
successfully in the last 5 minutes (each connection's last observation
counts; the gauges aggregate them). Observations age out even with no
traffic, so an idle server also reads unknown; the alert expression leaves
that case out by requiring failed listing attempts
(`mctl_pa_pin_listing_failures_total` with a reason other than
`unauthorized`) in the same 15 minutes, rather than letting a stale 0 stand
in for a listing. Calls refused before the listing step (`flag_off`,
`tool_not_in_set`, `job_stale`, `tool_cap`) do not count, so switching a
server off does not raise this alert. Drift is
unknown (the drift and denied-tool series are removed, never 0) and PA calls
to the server are refused as `server_unavailable`. Check the server's own
health and the egress logs of the `mcp` purpose;
`mctl_pa_pin_listing_failures_total{server="<server>"}` breaks the failures
down by reason: `unavailable` (the read failed) or `invalid` (it was read but
did not parse); either one alone raises the alert. Every reason of every
configured server exists at 0 from the dispatcher's start, so the first
failure is an increase. A server refusing one user's token (`reason="unauthorized"`)
does not raise this alert: that user's calls are refused as `server_refused`
and the user has to reconnect (see MctlPAPinListingUnauthorized). The alert
clears on the next successful listing. A failed listing never erases a
fresh successful one: a connection whose last good listing drifted keeps
`mctl_pa_pin_drift` at 1 for the 5-minute window even if it then answers
errors. Both the gauges and the 60s listing cache are ordered by when a
read started: a slow read that finishes late neither replaces nor drops a
newer listing, and the call that made the slow read is authorized against
the newer cached listing rather than its own, so calls authorize against
the listing the gauges report.

### PA refusal audit bound

Refusals are written to the principal's audit chain at most 30 general
(`bad_request`, `flag_off`, `tool_cap`, ...) and, separately, 300 security
(`connection_unbound`, `tool_not_in_set`, `job_stale`, `token_*`) per
principal per minute per replica. The first refusal of each reason in a
minute is always written. Past the bounds, refusals are counted as
`mctl_pa_dispatch_total{status="refused_unaudited"}` and the closed window
writes a `refusals_suppressed` or `refusals_suppressed_security` row with
the count (` suppressed=N` in the record). A steady
`refused_unaudited` rate for security reasons means a worker is probing at
line rate: find the principal from its `refusals_suppressed_security` rows
and stop its runs.

### PA token refresh and expired connections

A connection's access token is refreshed through the server's
refresh-token grant (#1318 slice C2b):

- ahead of time, when its expiry is known (the token response's
  `expires_in`, counted from receipt) and less than 60s remains. An unknown
  expiry is never treated as "does not expire" and is never refreshed
  ahead;
- after a 401 from the MCP server, once per tool request, followed by one
  retry. A 403 is never retried.

Concurrent calls share one refresh (per replica a single flight, across
replicas the store lease), and a flight for a generation that another
flight already replaced does not rotate again. A refresh that fails for a
transient reason, or whose lease another replica holds, is not retried. A
refresh ahead that fails that way still hands out the current token while
it has not expired; past its expiry, and after a 401, the call fails as
`refresh_unavailable` (503). A refresh the server
answers `invalid_grant`, or a 401 on a connection without a refresh token,
moves the connection to `expired`: its secrets are destroyed, every later
call is refused as `connection_expired` (403) without contacting the
server, `/connections` lists it as expired with the `/connect` hint, and
the user gets one "link it again" message. That message is a
`connection_expired` row in `pa_outbox`, written in the transaction of the
`active -> expired` change and unique per (principal, connection), so a
restart or a second replica never sends it twice. A new `/connect` on the
same server revokes the expired connection (and any other active one there)
when it is confirmed, so the user never has two connections a run could
bind. A run bound after the expiry gets none of that server's tools: only
`active` connections are bound.

Rolling back past this change is safe for the outbox. A
`connection_expired` row stores minus its own id as `update_id`, so the
previous build's `idx_pa_outbox_update`, which its Migrate recreates at
start, still builds when one principal has several such rows. The previous
build has no template for that kind: it marks a pending row `failed` rather
than sending it, so a "link it again" message still pending at rollback is
not delivered. The connection itself stays `expired` and `/connections`
still shows it.

<a id="mctlpapinlistingunauthorized"></a>
### MctlPAPinListingUnauthorized

`mctl_pa_pin_listing_failures_total{server,reason="unauthorized"}` has grown
for 30 minutes: the server answers 401 to PA connection tokens on
`tools/list`. Since #1318 slice C2b a 401 is answered by one refresh of
that connection's tokens and one retry; only a 401 after the refresh is
refused as `server_refused` (a 403 is refused at once, never retried). Each
401 is counted, the recovered first one included, so a server whose tokens
carry no `expires_in` (never refreshed ahead) adds one count per token
lifetime per active user. One user with
a broken connection fires this only if they keep retrying; several users at
once usually means the server stopped accepting our tokens (key rotation,
changed audience, revoked client).

The alert is per server on purpose, not per connection and not on a count of
distinct connections: connection ids are private and unbounded, so they are
not a metric label. A single user retrying a broken connection for 30
minutes does fire it. That is a real, user-visible failure (every call they
make is refused), and step 2 sorts it out.

1. Compare with the server's own auth logs and its last release.
2. If only some connections are refused, those users reconnect; nothing is
   wrong with the server.
3. If every connection is refused, treat it like an outage of the server and
   check the token exchange configuration before anything else.

<a id="pa-telemetry-inventory"></a>
## PA telemetry inventory

Every Personal Assistant (PA) series and log line, so a change to one is made
knowingly. Correlation, metrics and logs do not depend on an OpenTelemetry
SDK: they are on whenever `PA_ENABLED` is. The only new per-job state is the
`pa_jobs.trace_context` column (a server-generated W3C traceparent, empty for
jobs queued before it existed). Inbound `traceparent`, `tracestate` and
`baggage` headers are ignored everywhere in the PA.

Server series (`internal/metrics/pa.go`):

| Series | Labels | Notes |
|---|---|---|
| `mctl_pa_run_phase_seconds` | `phase` = queue, model, tool, run, total, delivery | Existing semantics kept. `delivery` is new: the reply outbox row's creation to its terminal send outcome. |
| `mctl_pa_run_unanswered_seconds` | `outcome` = failed, cancelled, lease_expired | New. Claim-to-end of a run that ended without a reply, only when this replica saw the claim. It also includes a claim this request committed and then released terminally before the token was handed out (a conversation read that cannot open, a tool set the pin does not know, a signer outage at the claim-failure cap): that run is observed from the claim time it holds, as complete/none, or partial/unknown_created_at when the creation time is unknown, never partial/timer_missing, and it has no `queue` sample because the claim never reached a worker. A release that puts the job back in the queue records nothing. |
| `mctl_pa_run_observations_total` | `completeness`, `reason` | New. One count per terminal run, from the process whose conditional terminal update affected the row. Pairs: complete/none, partial/timer_missing, partial/unknown_created_at, missing/no_trace_context. |
| `mctl_pa_trace_spans_dropped_total` | none | Spans not confirmed exported: queue overflow, a span ended after shutdown, a batch whose export failed or timed out, or spans still held when shutdown's deadline passed. A timed-out batch may still have reached the Collector, so this is an upper bound on loss. Always 0 while tracing is disabled. Present on the server and the worker `/metrics`. |
| `mctl_pa_job_failures_total` | `reason` | Untouched. |
| `mctl_pa_updates_total` | `outcome` | Untouched. |
| `mctl_pa_outbox_total` | `outcome` | Untouched. |
| `mctl_pa_callback_answers_total` | `outcome` | Untouched. |
| `mctl_pa_webhook_*` | (see the webhook monitor section) | Untouched. |
| `mctl_pa_run_settled_usd_total`, `mctl_pa_run_settled_usd`, `mctl_pa_run_usage_reports_total`, `mctl_pa_run_tokens_total` | (usage telemetry, #1446) | Owned by #1446 and untouched by tracing: tracing on or off changes none of them. |

Worker series (the worker's own `/metrics`):

| Series | Labels | Notes |
|---|---|---|
| `mctl_pa_worker_model_attempts_total`, `mctl_pa_worker_tokens_total`, `mctl_pa_worker_estimated_cost_usd_total`, `mctl_pa_worker_run_usage_total` | (usage telemetry, #1446) | Owned by #1446 and untouched by tracing. |
| `mctl_pa_worker_stage_seconds` | `stage` = model_call, tool_call, reply_post; `result` = ok, error, timeout, cancelled, denied, approval_pending | New. `model_call` is the model call alone and differs from the server's `model` phase. A scrape gap loses samples: the per-run totals in the worker log are the durable record, and the histogram is a lower bound. |

The shared `mctl_agent_*` series (the communication-agent and managed
runtime) are not PA series and are untouched.

Log lines (ids and durations only; no message text, principal, chat or
prompt):

- `pa run timing` (server, replied runs): `job_id`, `trace_id` (when the job
  has a parsable context), turns, tool calls and the millisecond totals.
- `pa run failed` (server, every counted failure): `reason`, `job_id`,
  `trace_id`.
- `pa run dropped` (server, a run cancelled because its conversation closed
  or its principal stopped): `job_id`, `trace_id` when this replica claimed
  it.
- `pa worker: job finished` (worker): `job_id`, `attempt`, `outcome`,
  `trace_id` (from the claim's `trace_parent`), and `model_ms`,
  `model_calls`, `tool_ms`, `tool_calls` for the stages that happened.

A stage that did not happen (no tool call, no delivery yet, an unknown
creation time, a boundary held by another replica or lost on restart) leaves
no sample and no field. It is never recorded as zero.

To follow one run, find its `job_id` in the server log and read `trace_id`
from the same run's lines; the worker log line of the same attempt carries
the same `trace_id`.

## Query one PA run

This section follows one Personal Assistant run from a log line to its spans
and its latency. Every id below is a synthetic placeholder.

Tracing is off by default and this change does not enable it. Spans exist only
when `PA_TRACING_ENABLED=true` and `OTEL_EXPORTER_OTLP_ENDPOINT` is set (and
`OTEL_SDK_DISABLED` is not `true`). Without them, the logs and metrics above
still carry `trace_id`, and nothing here opens a connection.

1. Loki: find the run by its job id and read its trace id.

   ```
   {app="mctl-telegram"} | json | job_id="1234"
   ```

   The `pa run timing` or `pa run failed` line carries `trace_id`, for example
   `0af7651916cd43dd8448eb211c80319c`. The worker line `pa worker: job
   finished` for the same attempt carries the same `trace_id`.

2. Tempo: open the trace by that id. One sampled run is one trace:

   ```
   pa.job (root, created to terminal)
     pa.update         the webhook delivery that queued the run
     pa.queue          created (or retry) to claim
     pa.attempt        claim to reply, release or failure
       pa.turn, pa.tool.dispatch (pa.mcp.call), pa.reply
       pa.worker.model_call, pa.worker.tool_call, pa.worker.reply_post
     pa.delivery       reply outbox row to its terminal send outcome
   ```

   Spans carry ids, closed result labels and attempt numbers only: no message
   text, principal, chat, token, tool arguments or results, model name, token
   counts or cost, and no error text. Model, token and cost data stay in the
   usage series above.

3. PromQL: latency by phase and by worker stage (p50, p95, p99).

   ```
   histogram_quantile(0.95, sum by (le, phase) (rate(mctl_pa_run_phase_seconds_bucket[5m])))
   histogram_quantile(0.95, sum by (le, stage) (rate(mctl_pa_worker_stage_seconds_bucket[5m])))
   ```

   Use 0.5 and 0.99 for p50 and p99. Coverage of the phase series is
   `sum by (completeness, reason) (rate(mctl_pa_run_observations_total[5m]))`.

Sampling. The ratio `PA_TRACE_SAMPLE_RATIO` (default 1) is applied once, when
the job is queued, and stored in the flag of the job's trace context. The
worker's spans follow the flag of the claim's `trace_parent`. Changing the
ratio affects only new jobs. A job with flag `00`, or queued before the column
existed, records no span at all.

Absent and partial observations. A stage that did not happen has no span and no
sample. A `partial` observation (`timer_missing`, `unknown_created_at`) means
the process that ended the run did not see the claim (a restart or another
replica) or the creation time is unknown. In the first case its `pa.attempt`
span, where one is written, has `mctl.pa.observation=partial` and starts at its
end, and no duration is invented. `missing/no_trace_context` is a job with no stored
context.

The `pa.job` span is written at most once, and some ways a job ends write none:

- cancellation by `/new`, `/forget` or `/consent withdraw`, of a queued or a
  claimed job;
- cancellation while a claim is being taken, for example because the
  conversation expired;
- a claim released before handoff while a newer job of the principal is
  queued;
- a queued job replaced because a new conversation starts;
- a cancellation found while a tool result is being recorded, for example
  after the principal was removed from the allowlist;
- a cancellation first seen by a process that did not see the claim.

The draft refresh check can cancel a job in the same way as the tool result
case; that path has not been tested. This list may not be complete. A lease
expiry ended by a process that did not see the claim writes
`pa.job` without a `pa.attempt` span, and a process that did not see the claim
records no tool spans.

A job cancelled because claiming it failed has failure reason `claim_failed`
(#1596), and its row is `cancelled`. The outcome on its spans is `cancelled`
when the failure would recur, and `failed` when the job reached the cap of
five failed claims. If the claim itself failed, the job has a `pa.job` span
with a `partial` observation that starts at its end, no span for the failed
claim, and no `mctl_pa_run_unanswered_seconds` sample. If the claim was
committed and then released before handoff, it also has a `pa.attempt` span,
and the sample carries the same outcome.

Drops. `rate(mctl_pa_trace_spans_dropped_total[5m])` is the exporter health. A
slow, unreachable or refusing Collector makes the bounded in-memory queue drop
spans, and every span is counted exactly once, as exported or as dropped.
"Dropped" means not confirmed exported: a batch whose export timed out is
counted although the Collector may have received it, so the counter is an
upper bound on loss, never an undercount. Export has a 2 s timeout and no
retry, and no claim, turn, tool, reply or delivery path waits on it: a
Collector outage never changes a run, only its spans. The one read a span adds
on a delivery path (the stored context behind `pa.delivery`) is bounded at
250 ms and skipped on error. Shutdown flushes for at most 2 s; what is left
then is counted as dropped and never sent.

Destination. Spans go only to the in-cluster Collector:
`OTEL_EXPORTER_OTLP_ENDPOINT` must be an `http`/`https` URL whose host is a
`*.svc` or `*.svc.cluster.local` name or loopback, with no user info, query or
fragment; anything else leaves tracing off and logs `pa tracing disabled:
setup failed reason=endpoint`. `OTEL_EXPORTER_OTLP_HEADERS`,
`OTEL_EXPORTER_OTLP_TRACES_HEADERS` and `HTTP(S)_PROXY` are not used by the
PA exporter, and it follows no redirect (a 3xx answer counts the batch as
dropped). The short form `otel-collector.monitoring:4318` is not accepted:
use the full `*.svc.cluster.local` name, as the chart does. Each exported span carries only `service.name` (fixed per
process: `mctl-telegram` or `agent-worker-pa`; `OTEL_SERVICE_NAME` does not
change it), `service.namespace` when `OTEL_RESOURCE_ATTRIBUTES` sets a valid
namespace name, and `mctl.pa.*` attributes; any other resource or span
attribute is removed before export.

Kill switch. Set `PA_TRACING_ENABLED=false` (or `otel.enabled: false` in
gitops) and roll out. The provider becomes a no-op; correlation, the metrics and
the logs stay on. No code change or migration is involved.

Enablement preconditions. Tracing must not be enabled in any environment until
the retention, RBAC, access isolation and deletion or expiry of the
`job_id` -> `trace_id` -> Loki and Tempo path have been confirmed for the
target tenant, recorded here and accepted by the owner. The record for the
`labs` preview is below. It is not accepted yet, so tracing stays off. It does
not cover production or any other tenant.

### Tracing preconditions: labs preview (AC23, pilot P4)

Status: **not accepted yet**.

Retention. Configured values were read from the platform GitOps repository on
2026-12-11 (`mctlhq/mctl-gitops` at `427c431d`). Check them again before
sign-off.

| Data | Logical retention (configured) | Physical deletion |
|---|---|---|
| Spans in Tempo | `block_retention` 336h (14 days) | not verified; bucket lifecycle age declared: 30 days |
| Log lines in Loki carrying `job_id` and `trace_id` | `retention_period` 336h (14 days) | not verified; bucket lifecycle age declared: 60 days |
| Span lines in the Collector's `debug` exporter output, collected into Loki | `retention_period` 336h (14 days) | not verified; bucket lifecycle age declared: 60 days |
| Container log files on cluster nodes | not set by the values above | not verified |
| `pa_jobs.trace_context` in the service database | finished jobs are swept after 48 hours while the PA is on; account deletion removes the account's jobs | not verified; database backups follow the backup policy |

The 14-day values are configured retention in Loki and Tempo. They are not
evidence that stored objects are gone after 14 days. The declared bucket
lifecycle ages are 30 days (Tempo) and 60 days (Loki), counted from object
creation, plus the provider's processing delay. Neither their effect nor any
physical deletion has been verified, so no maximum age of stored data is
claimed. These settings say nothing about copies elsewhere, including container
log files on cluster nodes and database backups. Do not treat any run data as
completely deleted without a recorded check.

Logical retention is applied by a compactor to whole blocks or chunks, so a
record can still be returned after 14 days. The Loki query window is 720h and
does not hide older lines by itself. An earlier read-only check on 2026-11-30
reported `labs` log lines, and traces of other services, for 13 to 14 days back
and none for 15 days back or older. Its queries are not recorded here and it was
not repeated. It would show absence from those queries only, and no PA trace
existed.

Synthetic data only. The first pilot must use synthetic accounts and synthetic
messages, and no real user's conversation may run while tracing is enabled.
Sampling is not limited to chosen accounts: it applies to every job the process
queues. Check which principals may use the PA before the window.

Read access (RBAC): **not accepted yet**. The owner records acceptance before
tracing is enabled.

Tenant isolation: **not accepted yet**. Tracing stays off until it is recorded
here as accepted.

Deletion on request. There is no verified procedure that deletes one run or one
account from Tempo or Loki, and deleting a PA account does not remove them.
Disabling tracing stops new spans and does not remove stored ones.

Image digest pinning. A pilot window runs on one image digest per service,
`mctl-telegram-preview` and `agent-worker-pa-preview` in `labs`. The window
starts before the first baseline run and ends after the last evidence is read.
This section provides no mechanism that holds the digests still, and every
merge to `main` deploys the preview automatically. The window must not start
until a hold mechanism is linked and both digests are filled in below. The
record and the detection below are required in addition to it. Changes meant to
be part of the window must be merged and deployed before it starts.

- Record, per service, with the UTC time: the `mctlhq/mctl-gitops` commit read;
  `image.tag` and `image.digest` from the service values; and for each pod its
  name, uid, image, `imageID`, container start time and restart count.

  ```
  kubectl -n labs get pods -l app.kubernetes.io/instance=labs-<service> \
    -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,IMAGE:.spec.containers[0].image,IMAGEID:.status.containerStatuses[0].imageID,STARTED:.status.containerStatuses[0].state.running.startedAt,RESTARTS:.status.containerStatuses[0].restartCount'
  ```

- Start only if every pod's `imageID` digest equals `image.digest` in GitOps.
- Take the record again before and after each batch of runs and at the end, and
  read the GitOps history of both values files over the whole window, so a
  change that was reverted between two records is also seen.
- A changed tag or digest, an `imageID` that differs from GitOps, a pod uid,
  start time or restart count that a restart listed in advance does not explain,
  or a failed or partial read makes the window inconclusive. Its evidence does
  not count. A pod from a listed restart must report the same digest.

Before enabling, all of the following must be filled in. An empty line means
not accepted.

| Item | Value |
|---|---|
| Logical retention (14 days, configured) accepted | _not accepted yet_ |
| Physical deletion unverified; declared lifecycle ages of 30 and 60 days accepted as configuration only | _not accepted yet_ |
| Read access (RBAC) accepted | _not accepted yet_ |
| Tenant isolation accepted | _not accepted yet_ |
| Synthetic-data-only first pilot accepted, allowed principals checked | _not accepted yet_ |
| Digest hold mechanism for the window (link) | _to be filled in_ |
| Pinned image digests (sha256), server and agent worker | _to be filled in_ |
| Owner sign-off (name, date) | _to be filled in_ |

Acceptance does not enable tracing. Enabling it for the preview is a separate,
separately approved gitops change.
