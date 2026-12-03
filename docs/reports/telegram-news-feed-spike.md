# Spike: Telegram News / For You feed over MTProto and MCP

Verdict: DEFER (no delivery work is approved by this report; automatic engagement is NO-GO).

Status: Stage GO_RESEARCH only (static analysis). Refs mctlhq/mctl-telegram#1621,
#1220, #1173, #1115. Nothing here authorizes a tool, flag, migration, deploy, gotd/td
bump or Local Bridge protocol change.

## Header: sources, read dates, access limits, unverified hypotheses

| Source | Version / read date | Pinned reference |
|---|---|---|
| This repository `go.mod` | `github.com/gotd/td v0.163.0`, read 2026-12-03 | `go.mod` line `github.com/gotd/td v0.163.0` |
| gotd/td generated `tg` at v0.163.0 | read 2026-12-03 from the repository's pinned dependency version only | `feed.*` and `for_news`: `UNKNOWN` (the module cache was not available in the research environment, so the generated package was not inspected; `git grep -i "for_news\|ForNews"` over this repository finds no use) |
| Layer 235 preview (Android 13.3.2 build 7356, 2026-11-24) | secondary, quoted in issue #1621 | `UNVERIFIED` (not re-read here) |
| tdesktop `api.tl`, Telegram-iOS/macOS, Android `TLRPC` | not read | `UNKNOWN` (no commit pinned) |
| core.telegram.org/schema | not read on the read date | `UNKNOWN`; issue #1621 states `feed.*` is absent |
| first gotd/td release with `feed.*` / `for_news` | not determined | `UNKNOWN` |

Access limits hit: the research run had no verified read of any upstream schema, no
network-derived evidence and no feed-capable client build. No MTProto request was made.

Unverified hypotheses (all of them): that the ten candidate methods exist as listed; their
constructor IDs and signatures; that `feed.getFeed`, `feed.getForYou` and
`feed.getInterestCategories` are free of side effects; that a bump of gotd/td is the only
way to reach them; that hosted and Local Bridge accounts get the same entitlement.

Source pinning (task 1) is therefore incomplete: every external row is an explicit
`UNKNOWN`. The first follow-up is to pin the three official client schemas by commit URL.

## RPC availability matrix

Every row: constructor ID `UNKNOWN`, signature `UNVERIFIED` (taken only from the preview
named in the issue), layer 235 `UNVERIFIED`. No method is treated as read-only on its name.

| Method | Class (by name only) | Read state | Ranking signals | View stats | Ad events | Status |
|---|---|---|---|---|---|---|
| `feed.getFeed` | read | UNKNOWN | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.getForYou` | read | UNKNOWN | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.getInterestCategories` | read | UNKNOWN | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.setInterestCategories` | write | changes interests (by name) | yes (by name) | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.readFeed` | write | marks read (by name) | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.likePost` | write | UNKNOWN | yes (by name) | UNKNOWN | UNKNOWN | UNVERIFIED |
| `feed.dislikePost` | write | UNKNOWN | yes (by name) | UNKNOWN | UNKNOWN | UNVERIFIED |
| `messages.reportFeedEvents` | write | UNKNOWN | yes (by name) | yes (by name) | UNKNOWN | UNVERIFIED |
| `channels.editChannelNews` | write | n/a | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |
| `channels.joinChannel` + `for_news` | write | subscribes | UNKNOWN | UNKNOWN | UNKNOWN | UNVERIFIED |

Because every side effect is `UNKNOWN`, no method is eligible for the GO_PROBE allow-list yet.

## gotd/td compatibility (task 3)

Static facts from this repository:

- `go.mod` pins gotd/td v0.163.0; whether its `tg` carries `feed.*` or a `for_news` flag on
  `ChannelsJoinChannelRequest` is `UNKNOWN`. Today no code in the repository references them.
- `internal/telegram/sponsored.go` uses `tg.MessagesGetSponsoredMessagesRequest` through a
  narrow `sponsoredFetcher` interface and maps results to `SponsoredMessage` with the
  `Sponsored`/`Recommended` labels. A layer bump that changes that request or the
  `SponsoredMessage` shape breaks compilation there; the interface makes the break local.
  Feed items could also be sponsored: the draft contract below treats them as the same
  advertising obligation, not as content.
- `internal/telegram/callerror.go` classifies deployment faults (its comment already names a
  gotd/td layer bump as one cause) versus caller refusals. A new "method unsupported at this
  layer" error must be classified as a caller-visible `unsupported`, not a deployment fault.
- `internal/telegram/dialogs_snapshot.go` and `updatestate.go` consume dialog and update
  constructors. New dialog or update constructors introduced by news subscriptions would need
  an explicit decision (include, hide or ignore); an unknown constructor must not be dropped
  silently. Whether news-only subscriptions appear in dialogs is `UNKNOWN` (task 5, blocked).
- Local Bridge: daemons (`cmd/local`) import gotd/td themselves and carry their own build.
  Skew rule: the hosted server must treat a daemon below the feed-capable version as
  "layer unsupported" for feed tools, report it as such, and never fall back to an empty feed.
  A skew surfaces to the caller as a distinct unsupported error naming the daemon version.

## Live probe (task 4, task 5)

NOT AUTHORIZED. Issue #1621 carries no separate owner GO naming a test account, its owner,
a method allow-list and an RPC call cap. No request was made, no session used, no content
stored. Task 5 (dialogs/updates interaction, Added vs For You, source discovery, fetch vs
feedback) is recorded as blocked on the GO_PROBE and on a feed-capable build; the owner of the
unblock is the issue owner. No scraping, eligibility spoofing or production session substitutes.

## Terms and compliance review (task 6)

Policies to cite and apply: https://core.telegram.org/api/terms,
https://telegram.org/tos/content-licensing and
https://core.telegram.org/api/sponsored-messages. They were not re-read for this report, so
every mapping below is a position to confirm, not a finding.

| Use | Position |
|---|---|
| User-directed reading of the user's own feed | conditional (consent, kill switch) |
| AI summarisation of feed posts | conditional; not permitted until clearance, the same question `BROADCAST_CONTENT_ENABLED` answers for channel reads |
| Aggregation across users | not permitted |
| Monitoring / thematic watching | conditional; per-account, user-directed only |

Requirements: explicit user consent per account; sponsored items labelled and reported
consistently with `internal/telegram/sponsored.go`; protected-content flags respected;
no retention or export of feed bodies beyond the request; no second, weaker path than
`BROADCAST_CONTENT_ENABLED`. No live content goes to models before clearance.
Design examples use only the synthetic personas Alice, Bob, Carol and Dana.

## Draft MCP contracts (task 7), design only

No change to `internal/mcp` or `docs/tool-descriptors.json`.

Delivery form, all conditional on compliance clearance:

- Digest: scheduled task / PA workflow that calls the read tool for one account (reason: it is
  periodic, per-user and needs consent and cost control; an MCP tool alone has no schedule).
- Thematic monitoring: PA workflow over the read tool (same reason, plus quotas).
- Low-level reads: MCP tools. Low-level feed reads and manage tools stay separate from these.

Draft tools (names provisional):

| Tool | Scope | Flag | Notes |
|---|---|---|---|
| `telegram_feed_added_read` | `telegram:feed:read` | `FEED_READ_ENABLED` default off | input `{limit, cursor}`; output items with `source`, `label`, wrapped text |
| `telegram_feed_for_you_read` | `telegram:feed:read` | same | same shape; separate from Added |
| `telegram_feed_interests_list` | `telegram:feed:read` | same | categories |
| `telegram_feed_interests_set` | `telegram:feed:manage` | `FEED_MANAGE_ENABLED` default off | write: goes through the existing confirm/send-gate pattern |

Rules: post text wrapped with `WrapUntrustedContent` (`internal/mcp/format.go`); sponsored
items returned separately with their label; per-account isolation; per-account quotas;
reads never mix with writes under one scope.

Error classes, never mapped to an empty result: `feature_disabled`, `layer_unsupported`
(including Local Bridge skew), `not_entitled`, `rate_limited` (FLOOD_WAIT), and `empty`
(an answered, genuinely empty feed).

Test plan: fakes for the feed client (as `sponsoredFetcher` does), table tests per error
class, a test that every RPC error maps to a non-empty outcome, a wrap test, a scope test, and
a snapshot check once a tool exists.

## Backlog verdicts and phasing (task 8)

| Item | Verdict | Dependencies | Estimate | Gate that changes it |
|---|---|---|---|---|
| P1 Added feed read | DEFER | pinned schema, gotd/td bump, compliance clearance, GO_PROBE | 3-5 days after gates | clearance plus verified side effects |
| P1 For You and query | DEFER | same, plus ranking-signal evidence | 3-5 days after gates | ranking side effects known |
| P1 digest | DEFER | Added feed read, clearance | 3 days | model-use clearance |
| P2 sources and interests | DEFER | `feed.*` write evidence, confirm pattern | 3 days | write semantics verified |
| P1 thematic monitoring | DEFER | reads, clearance, quotas | 4 days | clearance |
| Automatic engagement (like/dislike/read/report) | NO-GO | none | n/a | none |

Estimates are rough and exclude the gotd/td bump, whose own cost is `UNKNOWN`.

## Remaining work and review

- Pin the official client schemas and the first gotd/td release (task 1), fill the matrix.
- Owner decision on a GO_PROBE.
- Independent review of the exact head SHA of the docs PR, recorded in the PR (task 9,
  T5). Not done here.
