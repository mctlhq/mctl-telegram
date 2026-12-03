# Spike: Telegram News / For You feed over MTProto and MCP

Verdict: DEFER (no delivery work is approved by this report; automatic engagement is NO-GO).

Status: Stage GO_RESEARCH only (static analysis). Refs mctlhq/mctl-telegram#1621,
#1220, #1173, #1115. Nothing here authorizes a tool, flag, migration, deploy, gotd/td
bump or Local Bridge protocol change.

## Header: sources, read dates, access limits, unverified hypotheses

Evidence addendum, 2026-12-03. The initial implementer lacked external access; the following primary-source files were subsequently read at the stated revisions. No client was installed, built or run and no account or MTProto request was used.

| Source | Layer / result | Pinned reference |
|---|---|---|
| MCTL dependency | gotd/td v0.163.0 | `go.mod` in MCTL at the reviewed PR base |
| gotd/td v0.163.0 | 232; no candidate feed RPCs or `for_news` | [TL schema](https://github.com/gotd/td/blob/v0.163.0/_schema/telegram.tl), [generated registry](https://github.com/gotd/td/blob/v0.163.0/tg/tl_registry_gen.go) |
| gotd/td v0.167.0, latest stable on read date | 234; still no candidate feed RPCs or `for_news` | [release](https://github.com/gotd/td/releases/tag/v0.167.0), [schema](https://github.com/gotd/td/blob/744a973e20de184445364f43fe3976bb93249550/_schema/telegram.tl) |
| Telegram Android | 235; all ten constructor IDs confirmed in official client serialization code | [TL_feed.java](https://github.com/TelegramMessenger/Telegram-Android/blob/378037ad3c81fe838d8e16fbf3af0b4b58e9f0df/TMessagesProj/src/main/java/org/telegram/tgnet/tl/TL_feed.java), lines 274–410; [TLRPC.java](https://github.com/TelegramMessenger/Telegram-Android/blob/378037ad3c81fe838d8e16fbf3af0b4b58e9f0df/TMessagesProj/src/main/java/org/telegram/tgnet/TLRPC.java), lines 76, 58290–58330, 72305–72405 |
| Telegram Desktop dev | 234; old join signature, no feed methods in this snapshot | [api.tl](https://github.com/telegramdesktop/tdesktop/blob/41e6b6d632b206daf50cb6708b45b8728df8dc49/Telegram/SourceFiles/mtproto/scheme/api.tl) |
| Telegram iOS/macOS | UNKNOWN; attempted iOS generated-file fetch returned 404; matching schema pin not established | No negative inference |
| TGScheme preview | 235; secondary schema agrees with Android constructor IDs | [24 Nov preview](https://telegra.ph/Feeds-Bot-Widgets-AI-Settings-and-More-11-24), [pinned TL extraction](https://github.com/TGScheme/Schema/blob/48436766c9cee4d62561ef26b854593cd58ae9dc/main_api.tl) |
| Official public schema | Page identified Layer 225 on read date; search for `feed.getFeed` returned no match | https://core.telegram.org/schema |
| Telegram policies | Read 2026-12-03; see compliance section | https://core.telegram.org/api/terms ; https://telegram.org/tos/content-licensing ; https://core.telegram.org/api/sponsored-messages |

This establishes client-side availability, NOT server-side entitlement, rollout status, side effects, or authorization for third-party clients. Earliest official client commit and first feed-capable gotd release are not established. No GO_PROBE is granted.

## RPC availability matrix

IDs are confirmed in the pinned official Android implementation. Parameter/result names below are from the pinned secondary TL extraction; the complete wire layout and server behavior must be verified before delivery. All rows: Layer 235, client constructor **VERIFIED**, runtime **UNKNOWN**. Read/write classification is provisional; no read method is cleared for a probe.

| RPC | ID (hex) | Parameters (abridged) → result | Intended class |
|---|---|---|---|
| feed.getFeed | 7e76d7d3 | filter_id, optional positions/offset_to_max_read, add_offset, limit, hash → feed.FeedMessages | read candidate |
| feed.getForYou | 33b8e5eb | optional query, limit → feed.ForYouFeed | read candidate |
| feed.getInterestCategories | ba7a1dba | hash → feed.InterestCategories | read candidate |
| feed.setInterestCategories | 9f2958dc | category_ids → Bool | write |
| feed.readFeed | b436c1ff | filter_id, max_position → Updates | read-state write |
| feed.likePost | 1b4b627e | peer, msg_id → Bool | feedback write |
| feed.dislikePost | 4d70175c | peer, msg_id → Bool | feedback write |
| messages.reportFeedEvents | e4a2d5d0 | events → Bool | telemetry write |
| channels.editChannelNews | d704f985 | channel, news → Updates | subscription-setting write |
| channels.joinChannel | 416cb50c | flags, optional for_news, channel → messages.ChatInviteJoinResult | subscription write |

The schema includes feed positions keyed by date/peer/id, max/min/read positions and a not-modified response; For You returns items (including grouped messages and interest-category markers), chats/users and an optional recommendation ID. A separate read update and feedback event structure exist. None establishes absence of implicit changes to read state, ranking signals, view stats or advertising events when fetching. For every read candidate those four side-effect classifications are UNKNOWN. Separate writes are excluded from the probe; no event synthesis. News-only dialog visibility, cursor semantics, eligibility and actual error codes remain UNKNOWN.

## gotd/td compatibility (task 3)

The schema and generated registry confirm v0.163.0 is Layer 232; v0.167.0 is Layer 234. Neither checked release exposes the listed feed methods or news flag. Upgrading to the current stable release alone does not enable this feature. Keep the production dependency unchanged.

Schema diff at the inspected pins: `channels.joinChannel` is 7f6a1e22 with only a channel argument in both gotd versions, versus 416cb50c with flags and optional for_news in the Layer 235 extraction. `messages.getSponsoredMessages` (3d6ce850) and `sponsoredMessage` (7dbf8673) have identical definitions in the two checked gotd schemas and the preview; this does not prove runtime compatibility or the feed's ad contract. Layer 235 includes `updateReadFeed` and feed-specific result constructors. A future generated dependency upgrade must diff all affected dialog/update handling (`internal/telegram/dialogs_snapshot.go`, `updatestate.go`), error mapping (`callerror.go`), and sponsored handling (`sponsored.go`). Unsupported layer or entitlement is not an empty result.

Local Bridge carries its own generated client. Negotiate the actual supported capability per daemon; refuse older builds explicitly. Do not hand-encode unsupported methods or impersonate another client. No evidence of a feed-capable gotd build was obtained.

## Live probe (task 4, task 5)

NOT AUTHORIZED. Issue #1621 carries no separate owner GO naming a test account, its owner,
a method allow-list and an RPC call cap. No request was made, no session used, no content
stored. Task 5 (dialogs/updates interaction, Added vs For You, source discovery, fetch vs
feedback) is recorded as blocked on the GO_PROBE and on a feed-capable build; the owner of the
unblock is the issue owner. No scraping, eligibility spoofing or production session substitutes.

## Terms and compliance review (task 6)

Primary policies read 2026-12-03:

- [API Terms §§1.4, 1.5, 3.3](https://core.telegram.org/api/terms): user actions require knowledge and consent; basic Telegram behavior must remain intact; AI use is constrained by the content terms; official channel sponsorship must be supported without interference.
- [Content Licensing Terms](https://telegram.org/tos/content-licensing), including Large Language Models and AI: legitimate client access is limited to what is necessary for the service. AI-related data use is broadly restricted; exceptions may be granted on explicit, informed, affirmative, ongoing consent from all relevant users for the particular content and context. Account-owner consent alone is not evidence of an exception, especially for recommended public-channel posts.
- [Sponsored messages](https://core.telegram.org/api/sponsored-messages): channel/bot opening has documented ad retrieval and caching requirements. The feed-specific ad and impression contract has not been established. Do not fabricate views or feedback; preserve required UI/ad behavior and fail closed when support is incomplete.

| Use | Product gate (conservative interpretation, not legal advice) |
|---|---|
| User-directed feed viewing without AI processing | CONDITIONAL on legitimate client use, entitlement, sponsored handling and other API terms; no clearance yet |
| AI summarisation / thematic monitoring using Telegram content | HOLD / NO-GO for deployment until an applicable documented exception or explicit clearance and necessary consents exist; inference is not presumed exempt |
| Cross-account aggregation / bulk collection / training | NO-GO under current scope; no harvesting |
| Real RPC probe | NOT AUTHORIZED; separate owner GO plus compliance clearance and known side effects required |

Use synthetic data only for AI design examples; do not route real feed posts to a model. Honor protected content, per-account isolation, minimal retention, documented sponsorship and the existing broadcast-content kill switch. A successful RPC is not compliance clearance.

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
| `telegram_feed_for_you_read` | `telegram:feed:read` | same | optional query, limit; opaque pagination only if verified; separate from Added |
| `telegram_feed_interests_list` | `telegram:feed:read` | same | categories |
| `telegram_feed_interests_set` | `telegram:feed:manage` | `FEED_MANAGE_ENABLED` default off | write: goes through the existing confirm/send-gate pattern |
| `telegram_feed_sources_list` | `telegram:feed:read` | `FEED_READ_ENABLED` default off | DEFER: source-list RPC semantics unknown |
| `telegram_feed_sources_change` | `telegram:feed:manage` | `FEED_MANAGE_ENABLED` default off | DEFER: prepare/confirm with separate binding; never implicit join or write |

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
| P1 Added feed read | DEFER | feed-capable generated client, compliance clearance, GO_PROBE | 3-5 days after gates | clearance plus verified side effects |
| P1 For You and query | DEFER | same, plus ranking-signal evidence | 3-5 days after gates | ranking side effects known |
| P1 digest | DEFER | Added feed read, clearance | 3 days | model-use clearance |
| P2 sources and interests | DEFER | `feed.*` write evidence, confirm pattern | 3 days | write semantics verified |
| P1 thematic monitoring | DEFER | reads, clearance, quotas | 4 days | clearance |
| Automatic engagement (like/dislike/read/report) | NO-GO | none | n/a | none |

Estimates are rough and exclude the gotd/td bump, whose own cost is `UNKNOWN`.

## Remaining work and review

- Android/Desktop pins and preview constructor IDs verified; obtain matching iOS/macOS pin and a feed-capable gotd release when available.
- Resolve server-side side effects and feed ad handling from authoritative evidence; obtain documented policy clearance before considering any separately authorized GO_PROBE. No live requests in this stage.
- Independent review of the exact head SHA of the docs PR, recorded in the PR (task 9,
  T5). Not done here.
