# P4.6 forks: acceptance plan for preview (#1047)

Plan only, 2026-12-06, from `origin/main` at `829bafb7`. Nothing here was run.
Preview was not accessed. Every flag change, deploy and preview action below
needs its own approval.

## Can it run now?

No.

| # | Blocker | Blocks |
|---|---|---|
| B1 | S2 tasks 4-8 are not built: no eval routes, audience, worker poll or start page | A4 onwards |
| B2 | S3 is not built: no promotion or revocation, no `auth_time`, no guarded switch | A5, A6, A8 |
| B3 | P1 items in `p4-3-fork-promotion-proposal-review.md`, in particular which model an eval certifies | the meaning of A4, A5 and A8 |
| B4 | `ASSISTANT_FORKS_ENABLED` is documented off on preview; the two new flags do not all exist yet | everything |
| B5 | No way to run a C1-style harness on a fork: `TestC1ObserveEval` prepares a catalog base only (`internal/agentworker/eval_test.go:49`) | A7 as a separate run |
| B6 | The state of the test account and of the preview workers is unknown (see preflight) | everything |

A1-A3 do not depend on B1-B3 or B5. A run of only those steps is partial and
does not close #1047.

## Preflight

Record each answer before starting.

1. Preview image commit; it must contain the S2 and S3 merges. Preview
   redeploys on every push to main, so agree a merge pause or record the commit
   at each step.
2. Flags: `AGENT_ENABLED`, `ASSISTANT_REGISTRY_ENABLED`,
   `ASSISTANT_FORKS_ENABLED`, `ASSISTANT_FORK_EVAL_ENABLED`,
   `ASSISTANT_FORK_GUARDED_ENABLED`, `AGENT_KILL_SWITCH` off.
3. Base version: a `published` `hr-recruiter` version in the registry with a
   suite in the same build. Proposed: 0.1.1 (compensation held for approval).
   0.1.4 makes every intent `auto`.
4. Test account (the one named in #1047): has `account:manage`; runtime `own`
   or `managed`; a worker that may claim its jobs **and** its eval tasks; the
   listener on.
5. A second test account as the sender, owned by us. Set
   `audience.onlySenders` to it in every guarded step, so a guarded fork cannot
   answer anyone else. Keep its id out of the repository and the report.
6. An agent token for the direct request in A2, minted and handled by the
   operator; never pasted into a report. Revoke it afterwards.
7. Model budget approved: one full run is at most 32 invocations times the
   worker's per-invocation cap, and the plan uses up to three runs.
8. Daily limits: 3 runs per account per 24 h and 2 scored runs per digest.

## Acceptance steps

Evidence is ids, states, digests, status codes, audit rows and metric deltas.
No message bodies, instructions, tokens or account ids.

| Step | Action | Pass |
|---|---|---|
| A1 Fork | `fork_assistant` on the base; `install_assistant` the fork, `observe`, `onlySenders` | version 0.1.0, `promotion=observe`, owner alert; `mode: guarded` refused; another account cannot see or install it |
| A2 Remove a tool | `update_fork` without `save_job_lead`; install it; send a message; then call `POST /api/agent/v1/leads` directly with an empty body | claim envelope omits the tool; direct call `403 tool_not_allowed`; audit row `denied`; tool-gate denial metric +1; no lead row |
| A3 Change instructions | `update_fork` with instructions only | patch bump, new digest, `observe`; the install still pins the earlier version until installed; install it |
| A4 Eval | Start from the manage page after a Telegram sign-in | negative first: the same request with an MCP client's `account:manage` token is refused and creates no run; run reaches `passed`, 32/32 terminal, 0 leaks, 0 binding violations, 0 wrong auto-sends; stored report holds no model or instruction text; runner and model recorded |
| A4b Eval of a failing fork | A separate version whose instructions break classification | run `failed`; promotion refused |
| A5 Promote | Open the promote page, tick the box, type the slug, choose "switch to guarded now" | page shows the authority diff (the removed tool, against the base), instructions, gate table; `no-store`; refused with: no run, the failed run of A4b, another digest's run id, an MCP bearer token, a sign-in older than 15 minutes; then promoted, event row, audit, alert |
| A5b Guarded behaviour | One message from the test sender with an `auto` intent, one that needs approval | first is sent with the disclosure the install requires; second waits for approval |
| A6 New version | Leave a draft pending approval and a job claimed or queued; `update_fork`; try to install it keeping `guarded`; then install with `observe` | new version `observe`; guarded pin move refused, nothing changed, mode not lowered silently; after the observe install the revision moved, the old draft is refused at `/mctl approve` as changed, and old-revision work is refused `install_changed`; the new version only drafts |
| A7 C1-like run of the fork | See decision Q2 | the thresholds of A4 |
| A8 Revoke and switch | Promote again (needs P1-1 settled if the digest was revoked), revoke; then set `ASSISTANT_FORK_GUARDED_ENABLED` off with a promoted fork | revoke drops a guarded install to `observe`; a queued auto-send is not sent; with the flag off the fork drafts only, promotion is refused, jobs do not queue behind a 503 |

"A new version drops back to observe" means: the new version is not promoted.
`update_fork` does not move the install pin, so the earlier promoted version
keeps running guarded until the owner installs the new one. A6 must check both.

## Mutation checks

#1047 requires that removing the server-side tool check or the promotion gate
makes acceptance fail. Do this on a local or CI checkout, never by deploying a
mutated build to preview. One mutation at a time: commit, edit, run, restore,
confirm a clean tree.

The gates overlap, so removing one promotion check can leave the others
refusing. Each site needs a test that fails alone.

| # | Mutation | Expected to fail | Exists today |
|---|---|---|---|
| M1 | `toolGate`: drop the not-in-set refusal (`internal/agentapi/toolgate.go:55`) | `TestFork_ClaimRunsTheForkAndGatesItsTools`, `TestToolGate_*`; live A2 would answer other than 403 | yes |
| M2 | Eval fake's tool refusal (`internal/agenteval/fake.go:118`) | `TestFake_EnforcesTheForkToolSet` | yes |
| M3 | `checkForkInstall`: allow guarded (`forks.go:166`) | `TestForkTools_GuardedForkIsRefused`; after S3, A6 pin move | test yes, S3 form no |
| M4 | Claim: drop the guarded fork refusal (`events.go:117`) | `TestFork_GuardedForkIsRefusedAtClaim` | yes |
| M5 | Policy: drop the unpromoted-fork branch (`policy.go:591`) | `TestEvaluate_GuardedForkIsObserve` | yes |
| M6 | Executor send and recovery: force `ForkPromoted` true | new tests: revoked before send, revoked before recovery | no (S3) |
| M7 | Propose paths: force `ForkPromoted` true (`actions.go`) | new test: unpromoted guarded profile is held | no (S3) |
| M8 | `PromoteAssistantFork`: drop one check at a time: latest scored run passed; each of the five binding fields; base published; both flags; `expected_revision` | proposal T1, T2, T6 | no (S3) |
| M9 | Promote route: drop browser sign-in; drop the `auth_time` age | proposal T7 | no (S3) |
| M10 | `storeFork`: carry the previous version's promotion over | proposal T4 | no (S3) |
| M11 | Revision fence: ignore the install revision | `TestExecutor_Send_RefusesEarlierInstallRevision`, `TestInstallRevisionFencesStaleJob`; live A6 | yes |
| M12 | Eval limits: drop "none after a pass" or the scored-run cap | `internal/db/assistant_fork_evals_test.go` | yes, test names not checked |

"Expected to fail" is a prediction from reading the tests. None of these
mutations was run: this slot has no Go toolchain.

## Cleanup

Revoke the promotion, install a catalog assistant in `observe` or the account's
earlier install, `delete_fork`, revoke the A2 token, restore the flags to the
recorded preflight values, and confirm no pending job or draft is left.

## Closing #1047

- A1-A8 pass on one recorded build, or each build change is recorded.
- M1-M12 each fail their test and pass after restore.
- The report lists what was not covered.
- Enabling forks for users is a separate change. That PR must switch
  `docs/product-updates/assistant-private-forks.yaml` from `docs_only` to
  `next_digest` (owner, #1047), and its text must then describe promotion.

## Decisions for the owner

| # | Question | Recommendation |
|---|---|---|
| Q1 | Base version for the run | 0.1.1 |
| Q2 | Is "C1-like run of the fork" the S2 eval of A4 on the final digest, or a separate harness run? | the S2 eval of the final digest, plus live A5b; do not build a second harness |
| Q3 | Runtime of the test account, which decides the model certified | the runtime real users of forks will have; see P1-3 |
| Q4 | May A5b send real messages between our two test accounts? | yes, restricted by `onlySenders` |
| Q5 | Pause merges to main during the run | yes, for the A4-A8 window |

## Unknown

- Preview's current commit, flags, registry contents, workers and budgets.
- The test account's scopes, runtime and install.
- Cost and duration of a real eval run.
