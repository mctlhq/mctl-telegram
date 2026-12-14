# Decisions for the owner (explicit GO / NO-GO)

Nothing below has been done. "Recommendation" is advice; every item needs the owner's own word.

| # | Decision | Recommendation | Why |
| --- | --- | --- | --- |
| D1 | Open a mctl-gitops PR that applies `proposal-update.md` to the DevLoop proposal files (supersedes the pending grant) | **GO** (review only, no approval implied) | Proposal is stale on scope (outlines vs three full drafts, destination, measurement binding) |
| D2 | Approve the DevLoop proposal / start the implementer | **NO-GO now** | Only after D1 merges and you approve the **new** content digest; #435 template precondition (D7) is also open |
| D3 | Supply three manual baseline briefs/drafts, or accept `INCONCLUSIVE (baseline not supplied)` | **Decide**; suggest accepting INCONCLUSIVE for the pilot | Acceptance item 2 cannot be scored without them |
| D4 | Confirm ceilings: USD 10 and 90 reviewer minutes per article | **GO to confirm** as ceilings only | They are proposal defaults, not spend authorization; no API execution is requested |
| D5 | Canonical destination: enrich tg.mctl.ai `/docs` (A), `/platforms` (B), `/security` + Local Bridge docs (C) through a separate mctl-telegram PR | **GO** | Audit found no blog path anywhere; avoids a competing page |
| D6 | Publish any of the three drafts | **NO-GO** | Round-2 review must pass, host menus and consent screen must be re-verified live, and approval must bind the exact final SHA/digest |
| D7 | Fix #435 against `spike.yml` (title prefix, `Source:` line, labels) | **GO** (owner edit; no new issue) | Proposal precondition; avoids a duplicate issue |
| D8 | #433: adopt the meaningful-action allowlist and cohort rules in `measurement-plan.md` | **GO to review in #433** | Current code cannot measure 24h/7d activation |
| D9 | GSC and aggregate Umami access for baselines | **Defer** until D6 is GO | Nothing to measure before publication; UNKNOWN until then |
| D10 | Reconcile the Grok row (Chat vs Bot) in the compatibility matrix and README under #784/#650 | **GO** (separate small docs PR, not this one) | README says Grok "works"; #650 shows Grok Bot without a card |
| D11 | CE6 channel adaptation, third-party tools (Outrank, AirOps, LurkAPI, SerpWrap, Tavily), paid runs | **NO-GO** | Out of scope of this pilot; no demand or cost gap shown |
| D12 | Grant the lab App write access to mctlhq/.github, or keep spike artifacts in property repos | **Decide** | The App has no push access there; this PR therefore lives in mctl-telegram |

Verdict vocabulary for the later outcome stays KEEP / ITERATE / STOP / INCONCLUSIVE; today's state is **INCONCLUSIVE** by construction.

## Owner answers recorded 2026-12-14 (card "GO D1,D4,D5,D7,D8,D10")

| # | Status |
| --- | --- |
| D1 | GO given. **Not done:** lab rules forbid changing mctl-gitops and the lab App has no access there. `proposal-update.md` is the ready text; a gitops PR must be opened by the owner or a session with that scope. No approval or digest is implied. |
| D4 | Recorded: USD 10 and 90 reviewer minutes per article are **ceilings only**, not spend authorization. |
| D5 | Recorded: placement is the existing tg.mctl.ai pages (`/docs`, `/platforms`, `/security`, Local Bridge docs). No page was edited; publication stays NO-GO (D6). |
| D7 | Done in #435: title prefix `spike: ` and the `Source:`/`Question:`/`Outcomes:`/`Lifecycle:`/`Related:`/`Why mctl:` lines. Labels were **not** added: `agents:intake` would start DevLoop intake, which is not authorized. |
| D8 | Done as a comment in #433 (no new issue): https://github.com/mctlhq/.github/issues/433#issuecomment-7683957936 |
| D10 | Done as a separate docs PR: mctlhq/mctl-telegram#1727 |
| D2, D6 | Remain NO-GO. |
