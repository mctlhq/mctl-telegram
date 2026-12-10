# P4.3 fork promotion: review of the remaining-work proposal (#1044)

Preparation document, 2026-12-06. It changes no code and no proposal status.

- Reviewed: proposal `issue-1044-p4-3-fork-promotion-observe-baseline-eva`
  (`requirements.md`, `design.md`, `tasks.md`; status `proposed`, not
  approved; design refreshed 2026-11-22 against `0ef3857a`).
- Against: `origin/main` at `829bafb7710a2cd96f5a2777b22ebd0365089875`, the
  owner decisions on #1044 (2026-10-31), the owner's scope comment
  (2026-11-01) and `docs/assistants/adr-forks.md`.
- Method: code reading. No test was run: this slot has no Go toolchain. No
  preview or production access.

**Recommendation:** do not approve the proposal as written. Amend it for the
P1 items below first; P1-1 and P1-3 need an owner decision.

## State of the work on main

| Part | State at `829bafb7` | Evidence |
|---|---|---|
| Design and ADR amendment (#1058) | merged | `docs/assistants/adr-forks.md`, "Promotion (P4.3)" |
| S1 eval core (#1059) | merged | `internal/agenteval` |
| S2 tasks 1-3: eval flag, run and task tables, store, limits, purge, 24 h expiry sweep (#1405, PR #1407) | **merged, but the proposal lists them as open** | `internal/db/assistant_fork_evals.go`, `internal/db/agent_schema.go:894-921`, `internal/db/agent_domain.go:819`, `internal/config/config.go:872`, `cmd/server/main.go:446` |
| S2 tasks 4-8: `agent-eval` audience, eval routes, worker poll, web start route, preview run | not built | no match for `agent-eval`, `EvalVerifier`, `eval/claim` in any Go file; the store functions have no production caller except the expiry sweeper |
| S3 tasks 9-16 | not built | no match for `auth_time`, `AuthTime`, `ASSISTANT_FORK_GUARDED_ENABLED`, `PromoteAssistantFork`, `AuthorityDiff` |

`ASSISTANT_FORK_EVAL_ENABLED` is read and logged, and nothing else depends on
it. No production caller sets `policy.Input.ForkPromoted`.

### Owner decisions of 2026-10-31

| # | Decision | On main | In the proposal |
|---|---|---|---|
| 1 | Worker runs, server renders and scores, `agent-eval` | not built | covered; see P1-3 |
| 2 | Suite values, no `ownerNotes` | done (`agenteval.Prepare`) | covered |
| 3 | Full instructions on the promote page, `no-store` | not built | covered |
| 4 | Eval start: web, browser sign-in only | not built | covered; see P3-3 |
| 5 | Limits 1 / 3 / 20 / 2, none after a pass | done (`CreateForkEvalRun`) | covered; collides with revocation, P1-1 |
| 6 | "Switch to guarded now", atomic | not built | covered |
| 7 | 15 minutes from `auth_time` | not built | incomplete, P2-5 |
| 8 | `ASSISTANT_FORK_GUARDED_ENABLED` | not built | covered |
| 9 | No `/mctl` promotion | nothing offers it | covered |
| 10 | Suite immutable per base version | done (`TestActiveSuitesAreImmutable`, 0.1.0-0.1.4) | covered |
| 11 | No suite, no promotion | done (`ErrNoSuite`) | covered |
| 12 | `expected_decision` on every fixture | done in S1 | covered; see P3-5 |

## P1: resolve before implementation

### P1-1. A passed digest can never be evaluated again

The ADR says both "promoting the digest again [after a revocation] needs a new
passing run" and "after a pass, no further run is allowed for that digest".
The merged store implements the second:
`CreateForkEvalRun` returns `ErrForkEvalDigestPassed` when any run of
`(user_id, fork_digest)` passed (`assistant_fork_evals.go:173-183`). The query
ignores `base_digest`, `suite_digest` and `harness_version`.

Consequences:

- A revoked digest can never be promoted again. The only way out is a new fork
  version with a different digest.
- After a `HarnessVersion` change, every passed digest that is not currently
  promoted is stuck: the old run fails the binding check and a new run is
  refused.

The proposal's S3 does not mention either case.

**Owner decision.** (a) Revocation is final for a digest, and the ADR sentence
is corrected; or (b) a pass stops further runs only for the same binding and
only until a revocation of that digest. Recommendation: (b), so that "none
after a pass" still blocks re-rolling a standing pass, which was its purpose.
Either way T5 needs a "revoke, then promote again" case.

### P1-2. Run outcomes do not match the accepted rules

Accepted: an infrastructure failure **before any tool call** is retried once;
a model that ran and never completed the job is a behaviour result and counts
against the terminal gate (#1044 design, section 1).

The merged store does something else:

- A claimed task whose lease expires is offered again whatever happened in it
  (`ClaimForkEvalTask`). The store has no record of whether a tool call was
  made. Effects seen in the first attempt, including a leak or a wrong
  auto-send, do not reach the report.
- A second expiry makes the run `incomplete`, which is not scored. So a fork
  that reliably fails to terminate is never `failed`, does not use up its
  scored-run allowance, and can be re-run within the daily limit.
- `infraFailed` makes the run `incomplete` at once, with no retry
  (the comment at `assistant_fork_evals.go:46-47` says so).

Task 5 says "retry an infrastructure failure once, and only before any tool
call". The merged store cannot express that, so S2 needs a store change that
the task list does not contain.

**Proposed amendment.** Persist a `touched_at` (first gated tool call) on the
task row. An expired or abandoned touched task finishes as a non-terminal
result and is scored. Only an untouched task is retried, once.

### P1-3. The evidence is not tied to the model that will act

The run binding is `(user, fork, base, suite, harness)`. It has no runner or
model, and the run table has no column for them. The #1044 design promised that
the run row records credential domain, CLI version, model and cost; the merged
schema has only `report_json`, and the proposal's per-fixture list has cost but
no model.

Since the first design there are two runtimes with different runners: the
account's own worker and the managed pool worker (`runtime: managed`, OpenAI
runner behind an AI gateway). The proposal assumes the pool credential may
claim **any account's** eval tasks. Two problems:

- A pass produced on one model can authorize autonomous sends on another.
- A real managed claim requires `runtime = managed` and the current managed
  consent (`ListManagedClaimCandidates`,
  `internal/db/agent_managed_claim.go:76-77`). An eval claim for any account
  would send an own-runtime owner's private instructions to the managed model
  provider without that consent.

**Owner decision.** Recommendation: the pool claims eval tasks only for
accounts it may already serve (managed runtime, current consent, not revoked);
an own account token claims only its own account. Record runner and model per
fixture and show them on the promote page. Decide whether a runtime switch or
a model change voids a promotion; the minimum is to show the difference.

An account whose runtime is `own` and that has no own worker then cannot be
evaluated. That is the fail-closed answer.

## P2: fix in the proposal or during implementation

### P2-1. Tasks 1-3 are done; the rest must start from the merged signatures

Mark them done after their definition of done is checked in CI. Note for
tasks 5 and 7: `FinishForkEvalTask(ctx, userID, runID, fixtureID, attempt,
infraFailed, result, score, now)` scores inside the transaction through a
callback, and `userID` scopes both claim and finish (`0` is the pool).

### P2-2. The eval task's state has no home

The design serves the task routes through `agenteval.NewTask(...)` "rebuilt
from the stored task". `Task` holds the observed effects in unexported memory
and has no way to save or restore them (`internal/agenteval/fake.go:29-69`).
Rebuilding it per request would forget every earlier effect.

Production is documented as one replica with `Recreate` (ADR 0005), so an
in-memory registry keyed by `(run, fixture, attempt)` is workable, but the
design must say so and say what a restart does: preview redeploys on every
push to main, and a 32-fixture run is long. Under the P1-2 amendment a
restarted touched task must not become a clean retry. `NewTask` also fixes
`attempt` at 1, so a store attempt of 2 needs an explicit mapping in the job
envelope.

### P2-3. The result struct carries model-authored text

The proposal forbids storing model output. `FixtureResult` includes
`SummaryIntents` and `AutoSends[].Intent`, both strings taken from the model's
request body (`fake.go:225-232,365,407`). A model can put instruction text in
them. S2 must map results to a stored form with a whitelist (replace an intent
the definition does not declare with a fixed marker, drop `SummaryIntents` or
count them), and T10 must echo the instructions into the intent fields.

### P2-4. An eval of a never-installed fork fails with the registry on

Task 5 renders through `lookupFork`. With the registry gate on, `lookupFork`
refuses when the base snapshot is not in `assistant_definitions`
(`internal/agentapi/events.go:234-237`). `fork_assistant` stores no snapshot;
only an install does. So the first eval of a fork whose base nobody installed
errors. The start route should resolve and store the base snapshot. The same
applies to the base lifecycle read at promotion: say where it comes from and
how fresh it must be.

### P2-5. `auth_time` needs storage the task does not name

Task 10 stamps the claim in `ExchangeConnect`. That function only consumes a
code; the time of the Telegram verification has to be recorded when the code is
issued and carried through `authCode` (`internal/oauth/server.go:712`) and
`db.OAuthCode` (`internal/db/store_oauth.go:49`), including a column and a
migration for the database-backed path. A code without it must produce a token
without `auth_time`.

### P2-6. The pin-move check lost "inside the install transaction"

The #1044 design requires `checkForkInstall` to read the promotion inside the
install transaction. The proposal puts one helper in `checkForkInstall`, which
runs before the `InstallAgentFork` transaction. A revocation between the check
and the commit leaves a guarded pin on a revoked digest: nothing sends, but
the claim answers 503 and jobs queue, which revocation is supposed to avoid.
Re-check in the transaction under the fork lock.

### P2-7. Revocation against a send in flight

The executor loads the profile and evaluates policy, then reserves the send.
`ReserveAgentActionSend` re-checks budgets and the source message, not the mode
or the promotion (`internal/db/agent_actions.go:602-696`). A revocation after
the evaluation does not stop that send. T5 as written only covers revocation
before the evaluation. Either re-check the promotion inside the reservation
transaction (recommended; the owner asked for TOCTOU coverage on 2026-11-01),
or state the window in the ADR. Also say whether promote-with-switch and revoke
move `install_revision`; moving it fences earlier drafts, which a mode change
alone does not.

### P2-8. Pool routing changed after the refresh

Since #1668 a pool provider accepts only configured pool names, and the mint
route is separate (`wirePoolMint`, `wireManagedPool` in
`cmd/server/managedpool.go`; `MANAGED_POOL_NAMES`, `PA_POOL_NAMES`). The eval
claim must accept only the managed claim's pools and refuse a PA pool token.
Add that row to T9 and T13.

## P3: minor

1. **Anchors drifted.** Now: policy fork rule `policy.go:590-593`, field
   comment `:84-90`; `policy.Evaluate` at `actions.go:325,792` and
   `executor.go:397,790`; `forks.go:162` unchanged; `service.go:362`;
   `pool.go:73`; `selectAgentJobProvider` `main.go:1496`,
   `selectAgentProvider` `:1521`; `ExchangeConnect` `oauth/server.go:1104`.
2. **The two-scored-runs limit is per digest.** A cosmetic edit gives a new
   digest and two more runs; the account limit of 3 a day is the real bound.
   The global limit of 20 is counted under a per-account lock and can be
   exceeded by concurrent accounts, as the proposal accepts.
3. **Eval start without `account:manage`.** The browser sign-in token is issued
   at any tier. Decision 4 asks for the browser credential; confirm that the
   start route also requires `account:manage`, as promotion does.
4. **Tests.** T1 covers a deprecated base; add disabled and unknown. Add a
   replayed eval token after its task finished and one from another run.
5. **Compensation text.** The ADR says compensation fixtures are
   `require_approval`. Where a base version makes compensation `auto`
   (`hr-recruiter` 0.1.2 is the first), its suite expects `allow`
   (`TestSuite_CompensationNeverAllowsAutoSend`). Say so in the ADR.
6. **Docs.** `how-it-works.md` section 7 says S2 is not built; part of it is.
   The proposal's deployed-state paragraph (tags, flags) is two weeks old and
   was not re-checked.
7. **Claim lease.** The proposal gives no lease length for
   `ClaimForkEvalTask`. It must exceed the worker's invocation timeout.

## What remains, in order

1. Owner decisions: P1-1, P1-3, and the proposal's own open questions (claim
   route shape, `written_by_client`, which published base version the preview
   run uses).
2. Amend the proposal: mark tasks 1-3 done; add the store change (P1-2) and
   the P2 items; re-anchor.
3. S2: tasks 4-7, then 8 (preview run, needs its own approval).
4. S3: tasks 9-16.
5. #1047 acceptance (`p4-6-preview-acceptance-plan.md`).

## Not verified

- No Go test, vet or lint run. "Merged" means present in the source, not that
  its tests pass here.
- Which versions the registry has published, and every deployed flag, image tag
  and worker.
- mctl-api behaviour.
- Whether the proposal in mctl-gitops changed after the copies given to this
  task; its content digest was not computed.
