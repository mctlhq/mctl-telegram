# P4.4 custom record schemas: design draft (#1045)

Draft for the owner, 2026-12-06. Not accepted, not implemented. Facts are from
`origin/main` at `829bafb7`. It includes #1016 (closed as a duplicate of
#1045).

## Today

- The schema allows `records.kind: none | job_lead`
  (`assistants/schemas/assistant.schema.json:118-126`). The runtime accepts
  only `job_lead`; even `none` is `ErrUnsupported`
  (`internal/assistant/assistant.go:513`).
- `save_record` and `get_record` are names only. The description and arguments
  are the recruiter ones (`internal/agentworker/mcpserver.go:302-313`,
  `tooldefs.go:35-43`).
- Storage: `job_leads`, private fields in one blob sealed with the owner's key,
  `status` in clear, any number per conversation, per-job result link in
  `agent_job_lead_results`, `agent_jobs.result_lead_id`.
- Retention: 90 days after the last update (`AGENT_LEAD_RETENTION_DAYS`);
  deleted by `purgeAgentData`; listed on the privacy page.
- Owner display: `/mctl leads` and `/mctl show`. **There is no web view of
  leads**, and no account MCP tool that reads them.
- Eval: fixtures can require saved lead fields (`required_lead`).
- A fork inherits `records` unchanged (`ValidateFork`).
- `POST /leads` checks the job attempt and binding. It has no install-revision
  check (`handleSaveLead`, `UpsertJobLead`).

## Proposal

### Definition

```yaml
records:
  kind: generic
  noun: support request          # used in tool descriptions and /mctl
  fields:
    - name: product
      type: string
      description: Which product the sender writes about.
      required: true
      maxLength: 200
    - name: severity
      type: string
      choices: [low, normal, urgent]
  summary: [product, severity]   # the fields a list line shows
```

`kind: job_lead` is unchanged and takes none of the new keys. `hr-recruiter`
is not edited, so its digests and suites stay.

### Limits

| Item | Proposed limit |
|---|---|
| Fields | 1 to 12 |
| Field name | `^[a-z][a-z0-9_]{0,31}$`; reserved: `record_id`, `lead_id`, `status`, `detail`, `conversation_id`, `job_id`, `attempt` |
| Types | `string`, `number`, `boolean`, `string_list`; `choices` on strings |
| Nesting | none |
| Field description | 200 characters |
| String value | `maxLength` up to 1000, default 200 |
| String list | 20 items of 100 characters |
| One encoded record | 8 KiB |
| Records per conversation | 50 (job leads have no cap today) |
| Platform fields | `status` (clear, free-form, as for leads) and `detail` (2000 characters) |

`required` applies to a new record, not to a partial update.

### Validation

The server is the only authority. It validates every save against the schema of
the definition the job was claimed under: unknown field, wrong type, value
outside `choices` or over a limit refuses the whole save and writes nothing.
Error text names the field and the rule, never the value.

Because `POST /leads` has no revision fence today, a record save must refuse a
job whose `install_revision` is not the profile's current one
(`install_changed`). Otherwise a reinstall between claim and save would
validate against another schema.

### Storage

- New table `assistant_records`: `id`, `user_id`, `conversation_id`, `job_id`,
  `assistant` (catalog base name), `schema_hash`, `status`, `data_encrypted`,
  `created_at`, `updated_at`.
- New table `assistant_record_schemas`: `schema_hash` and the canonical field
  list. It holds catalog author text only (forks cannot change records), so it
  is shared and not purged per account. A record stays readable after its
  definition version is gone.
- New `agent_job_record_results` and `agent_jobs.result_record_id`, mirroring
  the lead pair, so "completed needs a durable result" holds.
- Not in `job_leads`: its columns, cap rules and privacy row are about job
  leads.

### Scope and isolation

A record belongs to `(user_id, assistant base name)`. A fork shares its base's
records. A job of another assistant does not see them, either through
`get_record` or in the conversation context. The owner sees all of them.

### Evolution between versions

No data migration. Each record keeps the schema hash it was written under.

- Reading: a field of the stored record is returned if the current schema has a
  field with the same name and type; other stored values are kept and shown to
  the owner only.
- Updating an older record: allowed when the current schema is compatible
  (only added optional fields, added choices, raised limits). Otherwise the
  model must create a new record.
- A catalog test compares each new version of a base with the previous one and
  requires a minor version bump for any schema change, and an explicit note for
  an incompatible one.

### Tools and routes (includes #1016)

- Canonical tools stay `get_lead` and `save_job_lead`, so tool sets, job tokens
  and `ValidateFork` are unchanged. A generic definition must name them
  `get_record` and `save_record`.
- New routes `POST /records`, `GET /conversations/{id}/records`, added to
  `tools.Endpoints` under the same canonical tools. Each handler also checks the
  record kind: a generic account is refused on `/leads` and a `job_lead`
  account on `/records`. The tool gate alone cannot tell them apart.
- The claim envelope carries the record schema. The worker builds the
  `save_record` input schema and description from it, for both runners.
- Per-alias descriptions in `internal/agent/tools`: neutral text for
  `get_owner_profile`, `get_record`, `save_record`. The text of
  `get_conversation_context` ("any saved job lead") and its `leads` response
  field need a records variant too.
- Field descriptions reach the model as tool schema text. They are catalog
  author text, reviewed with the definition; forks cannot edit them.

### Owner display, retention, deletion

- `/mctl records` and records in `/mctl show`. Values are third-party text:
  one line each, control characters stripped, truncated.
- Web: see decision D7.
- Retention: the same sweeper rule and the same default as leads, counted from
  `updated_at`. `purgeAgentData` deletes records and result links. Privacy page
  row and `agent_purge_test.go` cover them.
- Logging: record values are never logged or audited; new attribute names go
  into the redaction handler.

### Eval

A base with generic records needs its own suite. Add `required_record` to the
fixture schema beside `required_lead`, and let the fake serve the record routes
and enforce the same validation. Saved values count as outputs for the leak
gate.

Care is needed with `HarnessVersion`: under the current store, changing it
strands every passed digest that is not promoted (P1-1 in
`p4-3-fork-promotion-proposal-review.md`). Keep the change additive without a
bump, or settle P1-1 first.

### Compatibility and rollback

- An older server rejects the new `records` keys (`additionalProperties:
  false`). After a rollback, an install that pins a generic definition cannot
  render and its jobs stay queued. Publish no generic version before the server
  that reads it is the rollback floor.
- An older worker ignores the schema in the envelope and would register the
  recruiter arguments. The server refuses those saves. See decision D9.
- Whether mctl-api accepts the new keys at publish time is unknown; it was not
  inspected.

## Slices

| Slice | Content | User-visible |
|---|---|---|
| R1 | Schema, parser, limits, compatibility test; no runtime support | no |
| R2 | Tables, routes, validation, revision fence, retention, purge, redaction | no |
| R3 | Envelope, worker tool schemas, alias descriptions | no |
| R4 | `/mctl`, web if chosen, privacy page, product update, suite support | yes |
| R5 | A first generic assistant with a suite | yes |

## Decisions for the owner

| # | Question | Recommendation |
|---|---|---|
| D1 | Is there a concrete second assistant that needs records now? Without one the limits are guesses. | Name it before R1. |
| D2 | Field types and the limit table above | as listed, no nesting, no dates |
| D3 | Platform `status` and `detail` on every record | yes |
| D4 | Records scoped per assistant base name, or visible to any assistant of the account | per base name |
| D5 | Evolution: stored schema hash and no migration | yes |
| D6 | Separate table, or generalize `job_leads` | separate |
| D7 | Web view. #1045 asks for "consistent with job_leads", which have none | `/mctl` only in P4.4; web as its own issue |
| D8 | Retention: the lead setting, or a separate or per-definition one | one platform setting, same default |
| D9 | Older workers: advertise a capability at claim, or rely on server refusal | capability flag; refuse the claim for a worker without it |
| D10 | May a fork change records (fewer fields, stricter limits)? | no in P4.4 |
| D11 | Is `records.kind: none` to be supported (a definition that saves nothing)? | yes, in R1: refuse record tools for it |
| D12 | Should the owner be able to export or delete single records? | not in P4.4 |
| D13 | Should sensitive values be rejected at save (for example the owner's restricted fields echoed into a record)? | keep today's lead behaviour; record it as a known gap |

## Unknown

- mctl-api validation of `TelegramAssistant` specs.
- Real volumes and sizes of job leads, so the caps are not measured.
- No test was run for this draft.
