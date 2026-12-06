# Connect audience counters

Status: Implemented, including the report described under "Reading"
(`get_connect_audience_report`). The disclosure is the "Audience statistics" section of
`internal/web/privacy.html`.

## Problem

The service stores neither a country nor a language for a connection. The
only available estimates come from website analytics, which measure visitors
to public pages rather than people who connect, and from network edge
statistics, which have a short retention window on the current plan.

## Goals

- Monthly counts of completed browser sign-ins by country.
- Monthly counts of completed browser sign-ins by preferred browser language.
- History longer than the edge statistics keep.

## Non-goals

- Anything per account, including filling `users.telegram_language_code`.
- Joint country and language figures.
- Anything derived from messages, dialogs, or other Telegram data.
- The language people write or speak in. It is deliberately not measured.

## Storage

One table, in both the SQLite and the Postgres schema:

```sql
CREATE TABLE IF NOT EXISTS connect_audience_monthly (
    month     TEXT   NOT NULL,  -- 'YYYY-MM', UTC
    dimension TEXT   NOT NULL CHECK (dimension IN ('country', 'language')),
    value     TEXT   NOT NULL,
    count     BIGINT NOT NULL,
    PRIMARY KEY (month, dimension, value)
);
```

There is no `user_id`, client id, row timestamp, or sequence. A sign-in
upserts two independent rows, one per dimension, in one transaction.

A database table is used instead of Prometheus labels. A time series records
when each increment happened, which at low volume ties a country or language
to one sign-in, and metric labels are an egress path into shared,
long-retained storage (see AGENTS.md).

## Values

Both values come from request headers and are untrusted input. They are
reduced to a bounded set before they reach the database.

| Dimension | Source | Stored value |
|---|---|---|
| country | `CF-IPCountry` | A two-letter ISO 3166-1 code from a fixed list; `other` for any other non-empty value, including `T1`; `unknown` when the header is absent or `XX` |
| language | `Accept-Language` | The primary subtag of the highest-weighted tag, if it is in a fixed ISO 639-1 list; `other` for any other parseable tag; `unknown` when the header is absent, `*`, or unparseable |

Tags with `q=0` are ignored. Header parsing is length-limited.

`CF-IPCountry` requires IP geolocation to be enabled on the zone. A client
that reaches the origin without passing through Cloudflare can choose the
value, so the figures are statistics and never an input to authorization or
rate limiting.

## Counting point

`mintAuthCode` in `internal/oauth/server.go`, after the authorization code is
persisted. It is shared by the callback path, the `enable_access` path, and
the sign-in that receives a code without an MTProto session, and the request
it holds comes from the person's browser. The token endpoint is not used: its
caller is usually the MCP client's server.

Not counted:

- demo sign-in (`internal/oauth/demo_login.go`);
- a request carrying `Sec-GPC: 1`;
- a refused or failed sign-in.

The unit is a completed sign-in, not a person. Reconnecting counts again, and
reports must say so.

## Failure behaviour

Counting is best effort and never fails or delays a sign-in beyond a short
timeout. A failed write is logged without header values and increments
`mctl_telegram_connect_audience_write_errors_total` (no labels). A month with
write errors is incomplete, not low.

## Retention

The current month and the 24 before it are kept. A daily sweeper deletes older
rows.
Account deletion does not touch the table because nothing links a row to an
account.

## Reading

An admin-only report, next to the acquisition report, returns rows for a
range of months. Values with a count below 5 are merged into one
`suppressed` entry per month and dimension. A failed query returns an error,
never an empty report. A month before the first deployment of the counters is
reported as not collected, not as zero.

## Residual risk

The operator can compare daily database backups (kept 14 days) with audit
log times and, at low volume, infer which sign-in changed a count.
Suppression protects the report, not the table. Buffering increments in
memory and flushing them in batches would weaken the link but loses counts on
every restart; it is not proposed. The privacy page states this risk.

## Tests required with the implementation

- Each dimension: valid, `other`, `unknown`, oversized, and hostile header
  values.
- One upsert per dimension for a completed sign-in on each of the three
  paths; none for demo, `Sec-GPC: 1`, or a refused sign-in.
- A failing store leaves the sign-in successful and increments the error
  metric.
- Retention deletes only rows past the window.
- The report suppresses small counts and distinguishes failure, not
  collected, and zero.

Each test must be shown to fail with the behaviour removed.

## Decisions

- Accounts listed in `CANARY_TELEGRAM_IDS` and the demo reviewer account are
  not counted, whichever path their sign-in takes.
- The browser's own `/telegram/connect` flow counts together with external MCP
  clients.
- `connect_audience_epoch` records when collection began.
