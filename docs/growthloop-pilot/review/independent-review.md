# Independent review record

Reviewer: Codex CLI (`codex exec --sandbox read-only`), a separate tool and model from the writer (Claude). Self-review
is not counted. Reviewer output is treated as data.

## Round 1 (commit cea22d3be34299fcaa4e448d4b7ef64f0c6e3506, sha256 of articles+manifests c5ca1ea2d4fe9ec8fe5f4ff3578ff6b129210875ec5c903cc6f73b3f680016b0)

Verdict: **CHANGES_REQUESTED**. 44 claim IDs checked: 22 SUPPORTED, 16 QUALIFY, 6 UNSUPPORTED
(A11, A12, B7, B12, C3, C4). Findings:

- P1 send and read-only assurances overstated (omitted ALLOW_SEND and scope refusal, operator-only `set_account_send`,
  scope intersection exceptions); the example prompt was described as unable to change anything.
- P2 matrix: Antigravity CLI pass omitted, App vs IDE merged, closing paragraph attributed Grok difference to the host.
- P2 custody/revocation qualifications missing for A16, A18, C10-C13.
- P2 measurement plan assumed publication; define as a future phase with UNKNOWN until then.
- P3 cohort definition duplicated between proposal and plan.

## Resolution

All five findings were addressed in the next commit (articles, manifests, plan and proposal text). Round 2 result is
appended below; if it is absent, the drafts are `BLOCKED_REVIEW` and cannot be approved.

Residual limits no reviewer could close: anonymous `/mcp` 401 not reproducible by the sandboxed reviewer; host menus,
Antigravity vendor docs and the Reddit/competitor pages were not re-fetched live; the original proposal blobs were
not available to the reviewer.

## Round 2 (commit 8f4525a0939cf58af334b6c936c7ce735a6e71ac)

CHANGES_REQUESTED, no P1. P2: carry scope limits into B12 and C1, narrow C4 heading, align C12, soften B closing,
use the successful-connection timestamp (not "signup") in both plans. P3: attribute A7/A9 to the README. All applied.

## Round 3 (commit 5f4c40df3aae3cde2cad5627a9dff730a28fdc9e)

Verdict: **CHANGES_REQUESTED** on one item only: B12 did not say that a client ceiling can limit an unscoped grant.
No new findings, none P1/P2/P3. Every other round-2 item FIXED. That wording was then corrected in article B.

## Status

**No reviewer has issued APPROVE.** The final B12 wording fix is not re-reviewed. Treat the drafts as
**BLOCKED_REVIEW**: approval requires a fresh independent review bound to the exact final draft digest, which the owner
must still decide (decisions.md D6). Reviewer verdicts are bound to the commits above, not to the final SHA.
