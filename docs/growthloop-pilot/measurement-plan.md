# Privacy-safe activation measurement plan (proposal, nothing executed)

Owner of definitions: #433. Consumer of aggregates: #434. No query, export, tracking change or
production access is authorized or was performed. All numbers below are rules, not results.

## Phase boundary

Everything below that depends on publication (28-day post windows, per-article landing/CTA, the weekly digest, the
verdict) is a **future phase that needs separate owner approval of exact content revisions and publication**.
Until then every publication-dependent figure is `UNKNOWN`. This plan authorizes nothing and measured nothing.

## Principles

- Aggregates only. No account IDs, message content, raw prompts, session replay, fingerprinting or identity joins.
- Do not restore the `mctl_acq` cookie. Article-to-account attribution is not available; if it stays unavailable,
  acquisition and activation are reported separately and the link is `UNKNOWN`, never zero.
- No causal claim from a simple pre/post comparison; no growth guarantee.

## Metric dictionary (v0, for #433 review)

| Metric | Definition | Source | Status today |
| --- | --- | --- | --- |
| Qualified non-brand impressions/clicks | GSC queries excluding brand terms, per canonical URL, 28 complete days | GSC | UNKNOWN until access approved |
| Landing views, CTA clicks | Umami aggregate per canonical URL and CTA event | stats.mctl.ai (public pages load Umami per privacy page) | UNKNOWN until aggregate approved |
| Eligible cohort | #433 definition governs: new, successfully connected, non-test, non-canary accounts in a UTC period, excluding internal/admin and duplicates; the successful-connection timestamp is the origin for the 24h and 7d windows | #433 | not defined in code |
| Activation 24h | Share of mature eligible accounts with a first meaningful permitted action in `[connected_at, connected_at+24h)` | #433 | **not computable from current code** |
| Activation 7d | Same, `connected_at+7d`. Never labelled D7 retention | #433 | not computable |
| Self-reported source | Optional "How did you hear about us?" answers, aggregate | connect screen | exists, optional, sparse |
| Cost, reviewer minutes | Actual model, editor, reviewer cost and time per article | pilot log | UNKNOWN |

"Mature" means the whole 24h or 7d window has elapsed for that account. Immature accounts are excluded from the
denominator and reported separately.

## Proposed meaningful-action allowlist (decision D8)

Count a first **successful** call of: `get_unread_messages`, `get_messages`, `search_messages`,
`get_message_context`, `list_pinned_messages`. Exclude onboarding and connect rows, failed calls, bridge
keepalives, `pa:*` duplicates, dry-run previews, self-inspection (`get_my_*`), listing-only
(`list_dialogs`, `list_folders`, `list_topics`), assistant/dashboard/operator tools. `list_dialogs` is excluded
only because it proves connectivity, not use; the owner may decide otherwise. This differs from today's
`publicToolFilter`, which accepts any `status='ok'` call outside four name patterns.

## Windows and review

28 complete days before and after the first approved publication of each article revision; reassess at 6-8 weeks.
Verdict vocabulary: KEEP, ITERATE, STOP, INCONCLUSIVE. INCONCLUSIVE is the default when a denominator, attribution,
cost or reviewer time is missing, or a cohort is below the suppression threshold.

**Small-cohort suppression (proposed):** report counts below 10 as "<10"; do not report percentages for a
denominator below 30.

## Synthetic cohort tests #433 should pass before any real query

| Case | Expectation |
| --- | --- |
| Connected, `get_unread_messages` ok at +2h | activated 24h and 7d |
| Connected, ok call at +30h | not 24h, activated 7d |
| Connected, only `connect:success` and keepalive rows | not activated |
| Connected, only a failed `get_messages` | not activated |
| Connected, only `get_my_identity` | not activated (self-inspection) |
| Connected 3 days ago | excluded from the 7d denominator (immature) |
| Canary or test account with ok calls | excluded |
| Two accounts on one day, one activated | 1/2, suppressed under threshold |
| Dry-run `send_message` preview | not activated |

## Weekly decision digest (#434, manual, read-only)

One text/table report: date range; three article revisions with approval status and publication date; GSC and
Umami landing/CTA where observed; mature 24h/7d activation per #433; article-level attribution `UNKNOWN`; actual
model, editor and reviewer cost and time; data freshness and sample size; verdict; next hypothesis. No dashboard,
schedule or write credential.
