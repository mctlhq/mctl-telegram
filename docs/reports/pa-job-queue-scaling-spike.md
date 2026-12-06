# PA job-queue scaling spike: PostgreSQL polling claim path

Status: AWAITING D3 EVIDENCE. Documentation only. Refs #1430.

## 1. Scope, pin and HOLD

This report inventories the personal-assistant (PA) job-queue claim path and
sets up a measurement-first decision. It selects no outcome.

HOLD: code changes, schema changes, GitOps values, replica or concurrency
changes, benchmarks and load tests are NOT authorized by this report. Nothing
in it was measured. Every row below is labelled `OBSERVED (code)` (read from
source at the pin) or `HYPOTHESIS` (needs the stated measurement).

This is not a Phase 1 launch blocker. Treat polling as a blocker only on
measured evidence (D3) and an owner decision (D4).

Pin: `mctlhq/mctl-telegram@13fd2333a041c3a0a2634db29879bfa116250bf6`
(`main`, release 0.151.0). Re-verify at GO time.

Differences from the issue's `1a19b22` line references: the issue's line
numbers are not reused. All references here are symbols at `13fd233`. Two
clarifications versus the issue text: the dialect check per claim
(`resolveDialect`, `internal/db/agent_jobs.go`) is cached after the first
conclusive probe, so steady state costs no SQL round-trip; and the pick query
has no row lock and no `SKIP LOCKED`.

Deployed state seen when the proposal was written (not re-observed here):
`agent-worker-pa-preview` 1 replica, `AGENT_WORKER_CONCURRENCY=1`, image
`main-13fd233`, 500m CPU / 256Mi. `mctl-telegram-preview` 1 pod, 1 CPU /
512Mi, `PA_ENABLED=true`. `DB_MAX_OPEN_CONNS` is not set in values; the code
default is inferred, not observed at runtime. Not observed: PostgreSQL
version, `pg_stat_statements`, real claim rate, lock waits.

## 2. Current-state sequence

```mermaid
sequenceDiagram
    participant W as PAWorker.loop (internal/agentworker/parunner.go)
    participant S as RunLoop.serveClaim (internal/pa/runloop.go)
    participant D as Store.ClaimPAJob (internal/db/pa_jobs.go)
    participant P as PostgreSQL
    loop every slot
        W->>S: POST /api/pa/v1/jobs/claim (pool credential)
        S->>D: ClaimPAJob(lease 5m, budget, gate, build)
        D->>P: tx1 ExpirePAJobs: UPDATE pa_jobs expired RETURNING
        D->>P: tx1 per expired row: enqueuePANotice
        D->>P: tx1 UPDATE pa_usage reserved->held
        D->>P: COMMIT
        loop up to maxClaimTries (8)
            D->>P: txN pg_advisory_xact_lock (global)
            D->>P: txN pick SELECT (oldest-first, no row lock)
            alt empty
                D-->>P: ROLLBACK (lock released)
                D-->>S: ClaimNone
                S-->>W: no job
                W->>W: wait PollInterval (2s fixed, no jitter)
            else picked
                D->>P: LockPAPrincipal UPSERT pa_principal_locks
                D->>P: re-read job FOR UPDATE
                D->>P: runGate, budget sums, pa_usage reservation
                D->>P: UPDATE pa_jobs status=claimed, lease
                D->>P: COMMIT
                D-->>S: job + notices
                S-->>W: job
                W->>W: Run, then claim again immediately
            end
        end
    end
```

A claim error on the worker also waits `PollInterval` (same fixed wait).
A per-job failure calls `backoffPAJob` in its own transaction.

## 3. SQL and lock inventory

| Step | Statement / symbol | Tx | Lock | Writes rows | Idle poll |
|---|---|---|---|---|---|
| Dialect | `resolveDialect` (`agent_jobs.go`) | none | none | no | no SQL after first probe |
| Expire | `UPDATE pa_jobs SET status='expired' WHERE status='claimed' AND lease_until_ms <= now RETURNING` (`ExpirePAJobs`) | tx1 | row locks on matches only | only if matches | yes |
| Notices | `enqueuePANotice` per expired row | tx1 | none | yes | no |
| Release holds | `UPDATE pa_usage SET status='held' WHERE status='reserved' AND job_id IN (SELECT id FROM pa_jobs WHERE status <> 'claimed')` | tx1 | row locks on matches | only if matches | yes |
| Global lock | `pg_advisory_xact_lock(hashtextextended(managedBudgetLockKey,0))` (`lockManagedBudget`, `agent_usage.go`) | claimOnce | advisory-xact, global, exclusive | no | yes |
| Pick | `SELECT ... FROM pa_jobs WHERE status IN ('pending','held') AND retry_at_ms <= now AND (held_until_ms <= now OR ...) AND NOT EXISTS (claimed same principal) ORDER BY created_at_ms, id LIMIT 1` | claimOnce | none | no | yes |
| Principal lock | `LockPAPrincipal` UPSERT into `pa_principal_locks` (`pa_convo.go`) | claimPicked | row lock | yes | no |
| Re-read | job re-read `FOR UPDATE` (PostgreSQL) | claimPicked | row | no | no |
| Gate/budget | `runGate`, `paBudget`, `paWindowSums`, `pa_usage` insert | claimPicked | none extra | yes | no |
| Claim | `UPDATE pa_jobs SET status='claimed', lease_until_ms` | claimPicked | row | yes | no |
| Backoff | `backoffPAJob` (`claim_failures`, `retry_at_ms`, `MaxClaimFailures`=5) | own tx | row | yes | no |

Schema (`paJobsSchema`): `idx_pa_jobs_queued` (unique principal where
pending/held), `idx_pa_jobs_running` (unique principal where claimed),
`idx_pa_jobs_status(status, created_at_ms)`, `idx_pa_jobs_principal`.

Other paths that take the same global advisory lock (any wait is cross-path):

| Path | Location |
|---|---|
| Managed agent claim (budgeted) | `internal/db/agent_jobs.go` (`lockManagedBudget` call, SKIP LOCKED row claim) |
| Managed turn claim | `internal/db/agent_turn_claim.go` |
| PA running-job admission with budget | `beginRunningLocked`, `pa_jobs.go` |
| PA writes with budget | `internal/db/pa_writes.go` |
| PA claim | `claimOnce`, `pa_jobs.go` |

Precedent: the managed agent claim uses `FOR UPDATE SKIP LOCKED`
(`agent_jobs.go`); the PA claim does not.

Pool: PostgreSQL default 10 open / 2 idle connections (`internal/db/db.go`,
`DB_MAX_OPEN_CONNS` in `internal/config/config.go`). An idle claim holds a
connection for two short transactions.

Worker: `cmd/agent-worker/pa_mode.go` does not set `PollInterval`; there is no
env var for it. `Loop` starts `max(Concurrency,1)` goroutines.

Metrics today (`internal/metrics/pa.go`, `internal/pa/timing.go`):
`mctl_pa_run_phase_seconds{phase=queue|model|tool|run|total}` and
`mctl_pa_job_failures_total`. `phase="queue"` is observed in
`runTimer.claimed` as claim time minus the job's creation time, that is the
created-to-claim interval; it includes backoff and hold time. Nothing counts
claims, empty claims or lock wait.

## 4. Derived load (derived, not measured)

One idle slot at a 2 s wait makes 0.5 claims/s. Each claim is two
transactions and at least four statements, one an advisory-lock acquire.
Rate = slots / 2 s (ignores claim latency, which lengthens the cycle).

| Slots | Claims/s | Claims/day |
|---|---|---|
| 1 (current preview) | 0.5 | 43,200 |
| 5 | 2.5 | 216,000 |
| 10 | 5 | 432,000 |
| 20 | 10 | 864,000 |

These numbers are arithmetic. They say nothing about whether PostgreSQL copes.

## 5. Observations versus hypotheses

| ID | Statement | Label | Confirming measurement |
|---|---|---|---|
| O1 | Every claim runs `ExpirePAJobs` (2 UPDATEs), even with an empty queue | OBSERVED (code) `ClaimPAJob`, `ExpirePAJobs` | n/a |
| O2 | Every pick runs under one global exclusive advisory-xact lock shared with 4 other paths | OBSERVED (code) `lockManagedBudget` | n/a |
| O3 | Pick has no row lock and no SKIP LOCKED | OBSERVED (code) `claimOnce` | n/a |
| O4 | Worker poll wait is fixed 2 s, no jitter, same after errors | OBSERVED (code) `PAWorker.loop` | n/a |
| O5 | At most one queued and one claimed job per principal | OBSERVED (code) `paJobsSchema` | n/a |
| H1 | Idle polls serialize on the global lock with each other and other paths; hold is about the pick SELECT time; wait is negligible below 20 slots | HYPOTHESIS | lock-wait p50/p95/p99 per scenario, `pg_locks`/`pg_stat_activity` wait events |
| H2 | The `pa_usage` UPDATE cost grows with the ledger, not the queue | HYPOTHESIS | `EXPLAIN (ANALYZE, BUFFERS)` at 20/100/1,000 principals, ledger-size sweep |
| H3 | Idle claim yields near-zero WAL (no xid assigned by zero-row UPDATEs); picked path writes WAL | HYPOTHESIS | WAL bytes per claim, idle vs picked |
| H4 | Synchronized bursts are bounded by the global lock plus oldest-first pick; throughput limited by claim-transaction length | HYPOTHESIS | burst scenario: claims/s vs S, tx duration |
| H5 | Model/tool latency dominates time-to-start far more than the claim path at preview scale | HYPOTHESIS | claim-to-worker-start and runnable-to-claim vs run duration |

## 6. Invariant register

| ID | Invariant | Enforced by |
|---|---|---|
| I1 | One claimed job per principal | `idx_pa_jobs_running` |
| I2 | Lease and attempt fencing (pa-job token) | `loadRunningPAJob` `FOR UPDATE`, lease 5 min |
| I3 | Gate at claim and at every tool dispatch | `runGate`, `AdmitPAToolCall` |
| I4 | Reservation accounting, no ledger mismatch | `pa_usage`, global budget lock |
| I5 | Oldest-first fairness | pick `ORDER BY created_at_ms, id` |
| I6 | Backoff on per-job failure | `ClaimBackoff`, `backoffPAJob` |
| I7 | Cancellation on revoke | gate at claim and dispatch |
| I8 | Expiry: `expired` transition, exactly-once notice, reserved to held | `ExpirePAJobs` |

## 7. Alternatives

- A. Keep fixed 2 s polling.
- B. Optimize the PostgreSQL claim: jitter or adaptive backoff on empty
  claims (worker-only); a `PollInterval` env var; a lock-free existence probe
  for a due job before taking the global lock (the full pick stays under the
  lock); running `ExpirePAJobs` only when an expired claimed row exists, or on
  a timer; a partial index for the due-job pick.
- C. `LISTEN/NOTIFY` as a wake-up hint with polling fallback.
- D. External broker (Redis Streams or similar).

Scoring against the register (Y = preserved by construction, C = preserved
only if the stated condition holds, N = not preserved without new design,
all as design assessment, not test result):

| Invariant | A | B | C | D |
|---|---|---|---|---|
| I1 | Y | Y | Y | C: `pa_jobs` remains source of truth; broker must not bypass `idx_pa_jobs_running` |
| I2 | Y | Y | Y | C: fencing stays in `pa_jobs`; redelivery must not mint a second token |
| I3 | Y | Y | Y | C: gate stays at claim in PostgreSQL |
| I4 | Y | C: probe must not skip the budget lock on the picked path | Y | C: broker message must not reserve budget |
| I5 | Y | C: probe/index must keep oldest-first | C: NOTIFY carries no order; pick unchanged | N: broker ordering differs from `created_at_ms` unless rebuilt |
| I6 | Y | Y | Y | C: backoff must move to or mirror `pa_jobs` |
| I7 | Y | Y | Y | C: cancel must reach broker copy |
| I8 | Y | C: see conditions in section 9 | Y | C: expiry still needs `pa_jobs` sweep |

Notes:

- `SKIP LOCKED`: redundant under the global lock, because PA claimers cannot
  contend on rows while one holds the advisory lock. It adds nothing unless
  the global lock is narrowed first, and narrowing touches budget semantics
  (I4). Listed for completeness, not proposed.
- NOTIFY is a hint only. Workers talk HTTP to the server and never connect to
  PostgreSQL, so C needs a dedicated listening connection on the server and a
  long-poll or SSE on the claim route, plus a polling fallback at a longer
  interval. Lost notifications must be harmless.
- Broker cost (D): an outbox from `pa_jobs`, redelivery, deduplication, a new
  stateful service, secrets, and operations/on-call burden. Not justified at
  1-20 slots unless measurements show PostgreSQL saturation.

Rollback per option:

| Option | Rollback |
|---|---|
| A | none needed |
| B | revert the commit; worker-only changes roll back by image tag; env var removal restores 2 s default |
| C | disable listener and long-poll by flag; workers fall back to polling, which stays in place |
| D | stop publishing to the broker; `pa_jobs` remains the source of truth, workers revert to HTTP claim |

## 8. Decision record (skeleton)

Status: AWAITING D3 EVIDENCE. Outcome: none selected.
Baseline hypothesis: `KEEP_POSTGRES_POLLING` (a hypothesis, not a decision).
This is not a Phase 1 launch blocker.

| If this target fails (see the plan) | It points toward |
|---|---|
| advisory-lock wait p99 | `OPTIMIZE_POSTGRES_CLAIM` |
| claim p99 with idle polls dominating | `OPTIMIZE_POSTGRES_CLAIM` (probe, backoff, jitter) |
| DB connections in use p95 | `OPTIMIZE_POSTGRES_CLAIM` (poll rate, pool) |
| time-to-start p95 despite a cheap claim | wake-up hint (C) |
| PostgreSQL saturation after B is exhausted | broker (D) |
| any duplicate-claim, cross-principal or ledger violation | stop; correctness defect, not a scaling choice |
| all targets pass | `KEEP_POSTGRES_POLLING` |

## 9. `ExpirePAJobs` preservation conditions

Any variant that takes `ExpirePAJobs` off the claim path must keep:

1. status: the `claimed` to `expired` transition;
2. notices: exactly once, via `RETURNING`, no double notice with several
   replicas;
3. usage reconciliation: `pa_usage` reserved to held;
4. cleanup latency: expiry observed within 30 s of lease end (an expired
   claimed job blocks its principal via `idx_pa_jobs_running`, so it is
   user-visible);
5. failure and restart: catch-up on start; safe if the sweeper dies or
   several replicas run it.

Without all five the variant is rejected.

## 10. Owner checklists

D3 GO (benchmark): [ ] targets amended and frozen; [ ] compute and total cost
ceilings recorded; [ ] throwaway PostgreSQL (never the shared CNPG cluster)
available; [ ] #1317 recorded as completed; [ ] #1319 and #1324 gates
confirmed; [ ] pin re-verified against current `main`.

D4 decision: [ ] D3 evidence reviewed per target; [ ] one outcome chosen from
`KEEP_POSTGRES_POLLING`, `OPTIMIZE_POSTGRES_CLAIM`, wake-up hint, broker;
[ ] implementation issue opened; [ ] #1430 closed only here.
