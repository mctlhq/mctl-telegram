# PA queue benchmark plan

Status: NOT RUN. Requires owner GO (D3). Refs #1430.
Companion report: `docs/reports/pa-job-queue-scaling-spike.md` (pin
`13fd2333a041c3a0a2634db29879bfa116250bf6`).

Targets in section 6 are frozen at GO. The owner may amend them before GO.
This plan is not a Phase 1 launch blocker.

## 1. Isolation

- A throwaway PostgreSQL, never the shared CNPG cluster, never the preview
  database.
- A stub OpenAI-compatible model returning a fixed reply after a configured
  latency. No real model, no connectors, no Telegram traffic.
- An in-process or loopback `mctl-telegram` server and the real `PAWorker`.
- Nothing touches the preview services. #1319 and #1324 still gate anything
  that would; #1317 is completed.

## 2. Fixtures

Synthetic principals only: Alice, Bob, Carol, Dana, plus generated synthetic
ids for 20, 100 and 1,000 principals. Before choosing any numeric id run
`git grep <id>`. No real Telegram id, name or handle. Fixtures are built with
the store APIs (`EnqueuePAJob`, `PAConversationOpen`). The harness belongs
beside the `TEST_DATABASE_URL`-gated tests (`internal/db/pa_concurrency_pg_test.go`,
`managed_runtime_pg_test.go`); writing it is a separate implementation issue.

## 3. Experiment model

- `R` replicas, `C` = `AGENT_WORKER_CONCURRENCY`, `S = R x C` claim slots.
  Run each S as replicas and as concurrency where both exist: 5 = 5x1 and
  1x5; 10 = 10x1 and 2x5; 20 = 20x1 and 4x5; 1 = 1x1.
- Enrolled principals `N` in {20, 100, 1,000}; active principals `A` are
  those with a queued or claimed job in the window, set by the arrival
  process, never equated with `N`.
- Arrival `lambda`: idle (0); steady Poisson with utilisation
  `lambda x mean duration / S` of 0.3, 0.7, 0.9; synchronized burst (`A`
  principals enqueue at t0).
- Job duration profiles (stub latency): fixed 2 s, 10 s, 30 s, plus one
  lognormal profile.
- Warm-up: discard the first 2 minutes. At least 5 repetitions per cell,
  interleaved across cells.
- Minimum samples: p95 needs at least 200, p99 at least 1,000; below that
  the value is reported as `insufficient`. Each value carries its spread
  across repetitions.
- Workload profiles: (1) PA-only; (2) PA plus a synthetic competing
  managed-budget workload at a fixed rate driving the managed agent claim,
  managed turn claim and PA writes paths, so cross-path lock wait is
  measured.

Scenario matrix (every cell states `R`, `C`, `lambda`, duration profile,
workload profile and its minimum sample count):

| Dimension | Values |
|---|---|
| Slots S (R x C) | 1, 5, 10, 20; C in {1, 2} where R x C allows |
| N | 20, 100, 1,000 |
| Load | idle, steady (0.3/0.7/0.9), burst |
| Duration | 2 s, 10 s, 30 s, lognormal |
| Workload | PA-only, PA + competing |
| Faults | worker kill mid-run (lease expiry), simultaneous claims, DB outage and restart, revocation during claim |

Cells whose sample count cannot reach the percentile minimum report
`insufficient` for that percentile.

## 4. Resource limits and budget

Identical for every cohort: worker 500m CPU / 256Mi; server 1 CPU / 512Mi;
isolated PostgreSQL 2 CPU / 2Gi; `DB_MAX_OPEN_CONNS` at the code default of
10. Budget: at most 4 h wall-clock for the whole matrix; compute ceiling set
by the owner at GO (default: the stated limits for the stated time, nothing
else running); $0 model spend via the stub; total cost ceiling recorded at
GO. A cell that would exceed the budget is dropped and reported as not run.

## 5. Measurement contract

Intervals (kept separate):

| Interval | Definition | Source |
|---|---|---|
| created-to-claim | `pa_jobs.created_at_ms` to claim commit | exists: `mctl_pa_run_phase_seconds{phase="queue"}`, verified at the pin to be claim time minus job creation (`runTimer.claimed`, `internal/pa/timing.go`); includes backoff and holds |
| runnable-to-claim | latest of `created_at_ms`, `retry_at_ms`, `held_until_ms` to claim commit | new (harness) |
| claim-to-worker-start | claim response to worker starting `Run` | new (harness) |

Rules: units are seconds unless stated; labels are bounded (`outcome`,
`profile`, `component`); no principal, job or conversation id is a label. A
missing sample is unknown, not zero; panels show it as no data.

Fairness (aggregate, harness-computed, not exported per principal): p95 and
max of per-principal runnable-to-claim divided by the median; count of
principals waiting longer than the target.

| Metric | Unit | Source | Marker |
|---|---|---|---|
| claims/s, empty and non-empty | 1/s | claim counter | new |
| HTTP QPS (claim route) | 1/s | server HTTP metrics | exists (verify at GO) |
| DB QPS | 1/s | `pg_stat_statements` or harness | new |
| tx duration p50/p95/p99 | s | harness | new |
| advisory-lock wait p50/p95/p99 | s | `pg_stat_activity` wait events / harness | new |
| claim response p50/p95/p99 | s | harness | new |
| runnable queue depth, oldest age | jobs, s | `pa_jobs` sampling | new |
| time-to-start | s | created-to-claim | exists (`phase="queue"`) |
| throughput | jobs/s | harness | new |
| `DBStats` WaitCount, WaitDuration, InUse | count, s, conns | `sql.DB.Stats()` | new |
| WAL bytes | bytes | `pg_stat_wal` | new |
| expired, duplicate, failed claims | count | `pa_jobs`, `mctl_pa_job_failures_total` | failures exist; others new |
| usage-ledger reconciliation | mismatches | `pa_usage` vs `pa_jobs` | new |
| process resources (server, worker, PostgreSQL) | CPU s, throttled periods and time, GC pause and cycles, heap, RSS, backend CPU | cgroup, Go runtime, PostgreSQL stats; aligned with mctlhq/mctl-agents#1131 | new |

Coordination: stage latency spans and `job_id` + `attempt` correlation come
from #1445; provider usage and cost from #1446. This plan references them and
defines only queue and claim metrics (consumed by #3004 queue panels). No
metric here duplicates one from #1445 or #1446; re-check both at GO.

Dashboard: one panel per metric above, p50/p95/p99 lines per cohort, no-data
shown as gaps, resource panels per component, fairness table per cell.

## 6. Pre-registered targets (frozen at GO)

| Target | 20-person pilot | 100-person pilot |
|---|---|---|
| claim p99 | < 250 ms | < 500 ms |
| time-to-start p95 (excluding model) | < 3 s | < 5 s |
| advisory-lock wait p99 | < 50 ms | < 50 ms |
| DB connections in use p95 | < 50% of pool | < 50% of pool |
| fairness (p95 principal / median) | n/a | < 3 |
| duplicate claims | 0 | 0 |
| cross-principal violations | 0 | 0 |
| ledger mismatches | 0 | 0 |

## 7. EXPLAIN queries (run on synthetic data at N = 20/100/1,000)

```sql
-- expiry sweep
EXPLAIN (ANALYZE, BUFFERS)
UPDATE pa_jobs SET status='expired'
WHERE status='claimed' AND lease_until_ms <= (extract(epoch from now())*1000)::bigint
RETURNING id;

-- reserved-ledger release
EXPLAIN (ANALYZE, BUFFERS)
UPDATE pa_usage SET status='held'
WHERE status='reserved'
  AND job_id IN (SELECT id FROM pa_jobs WHERE status <> 'claimed');

-- due-job pick (copy the exact text from claimOnce at the pinned SHA)
EXPLAIN (ANALYZE, BUFFERS)
SELECT j.id, j.principal, j.claim_failures FROM pa_jobs j
WHERE j.status IN ('pending','held')
  AND j.retry_at_ms <= (extract(epoch from now())*1000)::bigint
  AND j.held_until_ms <= (extract(epoch from now())*1000)::bigint
  AND NOT EXISTS (SELECT 1 FROM pa_jobs c WHERE c.principal=j.principal AND c.status='claimed')
ORDER BY j.created_at_ms, j.id LIMIT 1;
```

Run each with an empty queue and a populated queue, and with the `pa_usage`
ledger at several sizes (H2). The pick text above omits the
held-and-conversation-gone clause; copy the full statement from the pin.

## 8. Procedure

1. Owner GO recorded with ceilings; targets frozen; pin re-verified.
2. Provision the throwaway PostgreSQL and stub; apply the schema.
3. Run cells interleaved, 2 min warm-up, 5+ repetitions; collect metrics.
4. Run fault scenarios; check I1-I8 from the report after each.
5. Tear down; publish results as D3 evidence; the owner makes D4.

Not run; requires GO.
