# Review-only proposal update for the DevLoop proposal of #435

Target: `platform-gitops/agents-state/.github/proposals/issue-435-spike-growth-p1-mctl-content-engine-gove/`
in mctl-gitops, status blob `22510db15452693dc8c35ad7f4c440936f9261be` (`proposed`),
requirements blob `7f653f76a4b14ebf704868bfa1736f42b3a1cc74`, design `4ba7d91be6a0c3a0e2fed34ae08907604d1d2695`,
tasks `58eabd6a4a4b32ce134fd267ff93f72862092e8e`.

**This file changes nothing in gitops.** It is text for a later mctl-gitops PR that the owner may choose
to open. Per the approval comment, an edit to the three files supersedes the pending grant, and approval
must then be given for the **new** content digest. The old proposal is not accepted, approved or dispatched.

## Preserved unchanged

D0-D3 and all exact-scope/digest gates; research-only authority; `requires_human_approval: true`;
reviewer is not the writer; approval bound to the exact head SHA and content digest; rejected or changed
content cannot publish; no new service, CMS, agent runtime, scheduler or analytics plane; OD-14 stays unbound
and `required: false`; no graph apply; no `agents:intake`; CE6 external posting out of scope; thresholds
(100% material claims supported or qualified, 0 secret/PII findings, 0 duplicate intents, 90 reviewer
minutes and USD 10 per article as proposed defaults, not spending authorization).

## Deltas against requirements.md / design.md / tasks.md

| # | Current proposal text | Update | Evidence |
| --- | --- | --- | --- |
| 1 | Open question: canonical destination undecided; "source not checked out" | Observed: tg.mctl.ai pages are Go-embedded in mctl-telegram `internal/web`; mctl-web has no blog. Working assumption confirmed: enrich canonical pages in the property repo, no central blog | evidence-audit.md |
| 2 | Candidates are "brief, sources, claims and a draft outline" | Pilot is exactly three **full** English Markdown drafts (front matter, dated claim-source manifest, synthetic examples, CTA), product tg.mctl.ai only, English-first | #435 2026-12-13 |
| 3 | Reference model `content_check.py` with seven checks | Keep scope; the pilot already ships a smaller stdlib `check_claims.py` (anchor/manifest/qualification/secret/draft-status). Reuse it as seed; do not build a second validator | this PR |
| 4 | Host cells not observed = `UNKNOWN (not observed)` | Use `NOT_TESTED`; add a column that separates tool invocation, rendering and fallback. Grok Chat and Grok Bot are separate rows | article B, #650 |
| 5 | CE5: first permitted MCP action "where observable" | (publication gate in this row applies to pilot reporting) Bind to the single #433 definition (do not restate it here; cohort exclusions and the successful-connection timestamp origin are #433's): UTC cohort; first meaningful permitted action within 24h and 7d of the successful-connection timestamp; mature denominators; not D7 retention. Current `acquisition.go`/`public_stats.go` do not meet this (evidence-audit gap 4) | #433 |
| 6 | Measurement via GSC and Umami | Add small-cohort suppression, UNKNOWN (not zero) for missing article-to-account attribution, no cookie/fingerprint/identity join, no causal claim from pre/post | measurement-plan.md |
| 7 | Backlog: mctl-telegram#1517 | Keep as backlog only; any future publication only after verified shipped capabilities and separate approval; link #1152 as account-wide, not per-client | #435 |
| 8 | Weekly digest not in proposal | Add #434 manual read-only weekly digest as the decision surface before any dashboard | measurement-plan.md |
| 9 | Reuse list | Add #406 manual versioned templates (no new registry), #427 receives qualified learnings only, #315 supplies human-reviewed briefs | amendments |
| 10 | Precondition: #435 conforms to `spike.yml` | Still open; owner action, no new issue created | audit gap 9 |
| 11 | Delivery repo: mctlhq/.github only | Drafts live in the property repo as a draft PR; the .github spike report/manifest diff stays review-only | audit gap 10 |
| 12 | Baseline comparison | Still `INCONCLUSIVE (baseline not supplied)` until the owner supplies three manual baselines | #435 |

## Requirement text to add (EARS)

- WHEN the three drafts are delivered THE SYSTEM SHALL bind each reviewer finding and verdict to the exact
  draft SHA and content digest, and SHALL report `BLOCKED_REVIEW` if an independent reviewer is unavailable;
  self-review is never counted.
- WHEN a draft cites a host, plan or version THE SYSTEM SHALL record host, exact version, date and result,
  or `NOT_TESTED`.
- IF measurement data lack attribution, privacy-safe denominators, cost or reviewer time THEN THE SYSTEM
  SHALL report `UNKNOWN`, not zero, and SHALL return `INCONCLUSIVE`.
- IF a draft is changed after approval THEN approval is void and the exact-revision review restarts.

Publication-dependent measurement (rows 5, 6, 8) is a later phase gated by separate exact-revision approval;
before that, those figures are `UNKNOWN`.

## Negative checks to keep (T3-T5 of tasks.md) plus

duplicate canonical intent against `/docs`, `/platforms`, `/security`; a draft claiming "end-to-end
encrypted", "compliant", "official partner", ranking or growth guarantees must fail; per-client hidden-chat
claims must fail; prompt-injection text in a retrieved source must be flagged as data.
