# PA usage telemetry

Observational telemetry of the Personal Assistant's model calls (#1446, part
of #1312). It records which model was configured and which one the provider
says answered, the tokens the provider reported, the provider attempts made,
and a list-price cost estimate with its basis. It is not a billing system.
It changes no budget, settlement, fencing, authorization or read-only guard
(ADR 0011, #1092 ledger, #1319 gate): `cost_usd`, `jobs.Settle`,
`paWindowSums`, reservations, the worker's cost-limit and tool-cap checks and
`/turn` admission behave exactly as without it.

## What is recorded

Per provider attempt (a `/turn` plus a provider call), on the worker:

- the configured model (`AGENT_MODEL`) and the returned model class:
  `same`, `different` or `absent`, from the response's top-level `model`
  field (non-streamed, or the first streamed chunk that carries one). It is
  `absent` when there is nothing to compare: the response has no `model`, or
  no model is configured (the returned one is then still logged). The
  configured model is never substituted for a missing one. The returned
  string is sanitized (printable ASCII, at most 128 bytes) and appears only in
  the `returned_model` log field, never as a metric label of the worker;
- the outcome: `ok`, `error`, `timeout`, `cancelled`, `rate_limited`,
  `server_error`, and whether usage was `reported` or `unreported`;
- `prompt_tokens` and `completion_tokens`, and
  `prompt_tokens_details.cached_tokens` and
  `completion_tokens_details.reasoning_tokens` only when the provider sent
  them. An absent or negative field is unknown: no metric sample, no log
  field, NULL in storage. Missing usage is never shown as zero.

Per run:

- coverage: `complete` (every attempt reported usage), `partial` (some did)
  or `missing` (none did). A failed or retried attempt reports no usage, so a
  run with one is never `complete`;
- the estimated cost, computed with the same two-price formula as `cost_usd`
  (cached and reasoning tokens are not priced differently), and its basis.

## Cost bases and price provenance

| Basis | Meaning |
| --- | --- |
| `estimated` | List-price estimate from `MODEL_INPUT_USD_PER_MTOK` / `MODEL_OUTPUT_USD_PER_MTOK`. |
| `subscription` | `MODEL_PRICING_BASIS=subscription`: the same estimate, labelled as covered by a subscription. `cost_usd` is unchanged. |
| `unknown` | No attempt of the run reported usage (coverage `missing`): there is no figure to label. |
| `actual` | Reserved for a measured billed amount. No source for one exists; nothing emits it and the server refuses it. |

`MODEL_PRICE_SOURCE` (default `env`) names where the prices come from, for
example a dated list-price version. It is a label, not a lookup.

## Where it shows up

Worker log line `pa worker: job finished` (also on abandoned runs), next to
`trace_id`: `attempts`, `usage_coverage`, `model`, `returned_model` (only when
present), `input_tokens` / `output_tokens` / `est_cost_usd` (only when
coverage is `complete`), `cached_tokens` / `reasoning_tokens` (only when every
call supplied them), `cost_basis`, `price_source`. A total that is not fully
known is omitted.

Worker metrics (model is the configured model, bounded by
`Registry.UsageModel`; every other label is a closed set):

- `mctl_pa_worker_model_attempts_total{model,returned,outcome,usage}`
- `mctl_pa_worker_tokens_total{model,kind}` (`input|output|cached|reasoning`)
- `mctl_pa_worker_estimated_cost_usd_total{model,basis}`
- `mctl_pa_worker_run_usage_total{coverage,outcome}`

Server, after a settlement committed (a duplicate or stale reply counts
nothing):

- `mctl_pa_run_settled_usd_total{basis}` and `mctl_pa_run_settled_usd{basis}`;
  basis is `reported`, `capped`, `floor` or `reservation` (`jobs.SettleBasis`,
  which mirrors `jobs.Settle`)
- `mctl_pa_run_usage_reports_total{coverage}` (`none` when the reply carried
  no valid report)
- `mctl_pa_run_tokens_total{direction,model}` (`model` is the one the worker
  reported, bounded by a set of `MaxUsageModelLabels` values of its own, apart
  from the managed-runtime usage counters)
- the log line `pa run settled` with `settle_basis` and `usage_coverage`.

Ledger: the success reply may carry an optional `usage` object. It is stored
in the same `UPDATE pa_usage` that settles the reservation, in the nullable
columns `model`, `input_tokens`, `output_tokens`, `usage_coverage`,
`cost_basis`, `price_source`. An absent, malformed or out-of-vocabulary object
is dropped with a `pa usage report dropped` warning and the reply settles as
before. Old rows and runs without a report read empty/NULL.

## Reconciliation

- settled `cost_usd` = `Settle(reported_cost_usd, reserved, turns, minTurn)`;
- `reported_cost_usd` = the worker's `est_cost_usd` when coverage is
  `complete`; it is absent when any call had no usage;
- with `partial` coverage the ledger is a lower bound plus the per-turn
  floor: the failed attempt's spend is not in it (this is the existing
  behaviour, now visible);
- retries count as attempts, never as extra runs; held or abandoned
  reservations carry no worker usage, their worker-side figures are in the
  abandoned log line only.

## Queries

Estimated spend by model and basis over a day:

```promql
sum by (model, basis) (increase(mctl_pa_worker_estimated_cost_usd_total[1d]))
```

Share of runs with incomplete usage:

```promql
sum(increase(mctl_pa_worker_run_usage_total{coverage!="complete"}[1d]))
  / sum(increase(mctl_pa_worker_run_usage_total[1d]))
```

Runs whose provider answered with another model:

```promql
sum by (model) (increase(mctl_pa_worker_model_attempts_total{returned="different"}[1d]))
```

Settled runs with their reported usage (SQL):

```sql
SELECT job_id, model, input_tokens, output_tokens, usage_coverage, cost_basis,
       price_source, reported_cost_usd, cost_usd
  FROM pa_usage
 WHERE status = 'settled' AND usage_coverage <> '';
```

Rollback: revert the change or redeploy the previous image. An older worker
stops sending `usage`, an older server ignores it, and the added columns are
unread by any budget query.
