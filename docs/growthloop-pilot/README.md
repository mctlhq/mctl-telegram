# GrowthLoop: Telegram MCP editorial pilot (review-only)

Source of work: mctlhq/.github#435 (amendment 2026-12-13), coordinated by #349; inputs from #315, #433, #434, #427, #406.
Product: tg.mctl.ai only, English-first, exactly the three existing CE4 candidates.

**Status: DRAFT, review-only. Nothing here is published, deployed or approved.** These files are plain
Markdown under `docs/` and are not embedded in any served page.

## Hard limits kept

D0-D3 and every existing hold and exact-digest approval are preserved. No runtime change, no paid execution
or API credit, no merge, deployment, publication, external posting, DevLoop approve/start-implementer, no
duplicate issue, nothing in mctl-gitops. The existing proposal stays `proposed`.

## Contents

| File | Purpose |
| --- | --- |
| `evidence-audit.md` | Pins, findings, and the gaps recorded as UNKNOWN |
| `proposal-update.md` | Review-only reconciliation text for the DevLoop proposal (not applied) |
| `articles/a-...`, `b-...`, `c-...` | Three English Markdown drafts with front matter, synthetic examples, CTA |
| `manifests/*.claims.json` | Dated claim-source manifests, 44 claims, each `supported` or `qualified` |
| `check_claims.py` | Offline check: anchors vs manifests, qualification text, draft status, secret-shaped strings |
| `measurement-plan.md` | Privacy-safe activation measurement plan (rules only, nothing measured) |
| `review/independent-review.md` | Independent review record (Codex, not the writer) |
| `decisions.md` | Explicit GO / NO-GO items for the owner |

Run the check: `python3 -I docs/growthloop-pilot/check_claims.py` (from the repository root).

## Not done, by design

No human baselines exist, so the baseline comparison is `INCONCLUSIVE (baseline not supplied)`. Cost per article and
reviewer minutes are UNKNOWN. No host menu or consent screen was exercised live; those claims are qualified.
