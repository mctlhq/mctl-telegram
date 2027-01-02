---
title: "Telegram MCP across ChatGPT, Claude and Grok: tools are not UI compatibility"
slug: telegram-mcp-chatgpt-claude-grok-tools-vs-ui
status: DRAFT-NOT-APPROVED-FOR-PUBLICATION
pilot_candidate: B
audience: developers choosing an AI host for an MCP server
canonical_destination: "https://tg.mctl.ai/platforms (enrich) - owner decision required, see decisions.md D5"
cta: "https://tg.mctl.ai/platforms"
claims_manifest: ../manifests/b.claims.json
evidence_date: 2026-12-13
evidence_revision: "mctlhq/mctl-telegram@6577e14a27f72fb79644b1b3b0d98bfa015001f2; compatibility.md blob bef9a84ad9a2fb558391872c04fbf79a26941016"
review_digest: "BOUND AT REVIEW - see ../review/independent-review.md"
---

> **DRAFT. Not approved, not published.** No new live host test was run for this draft. Every
> cell below is a dated record from the project's own public issue tracker or compatibility
> matrix. Cells without a record say `NOT_TESTED`.

# Telegram MCP across ChatGPT, Claude and Grok: tools are not UI compatibility

A successful MCP connection does not prove an interactive MCP App renders. When you pick a host,
compare these separately: sign-in, token issuance, one permitted read, scope behavior, UI
rendering, and the text fallback.

## The matrix

All rows target the hosted endpoint `https://tg.mctl.ai/mcp` and the `telegram_dashboard` app
("Telegram Workspace"). "Owner observation" means the project owner reported it, usually with a
screenshot; none of these are independent conformance tests.<!-- claim:B1 -->

| Host | Sign-in, token, tool call | Native app UI | Fallback | Date, source |
| --- | --- | --- | --- | --- |
| Claude (hosted connector) | observed OK<!-- claim:B2 --> | render observed, Expand and Refresh shown<!-- claim:B3 --> | NOT_TESTED | 2026-11-22 and 2026-11-26, owner |
| ChatGPT | observed OK<!-- claim:B2 --> | render observed, Expand and Refresh shown<!-- claim:B3 --> | NOT_TESTED | 2026-11-22 and 2026-11-26, owner |
| Cursor Desktop | one read-only call observed OK<!-- claim:B4 --> | render observed, Refresh only, no Expand visible<!-- claim:B3 --> | NOT_TESTED | 2026-11-24 and 2026-11-26, owner |
| Grok Chat (web) | observed OK<!-- claim:B2 --> | render observed after a reported fix; interaction and exact build unverified<!-- claim:B5 --> | NOT_TESTED | 2026-11-22 and 2026-11-26, owner |
| Grok Bot (web, Android, macOS) | tool call reported OK on Android<!-- claim:B6 --> | no card shown; text summary only<!-- claim:B6 --> | text summary | 2026-11-26, owner |
| Antigravity CLI | tool call reported PASS by the owner<!-- claim:B7 --> | no card; text fallback, resources listed | text | 2026-11-26, owner |
| Antigravity App (v2.34.0+ per vendor docs) | NOT_TESTED | NOT_TESTED; an earlier GUI render reported as "IDE 2.35.2" is not attributed to a surface until confirmed<!-- claim:B7 --> | NOT_TESTED | 2026-11-26 |
| Antigravity IDE | NOT_TESTED | vendor-documented as plain-text tools without an iframe mount; not independently tested<!-- claim:B7 --> | NOT_TESTED | 2026-11-26 |
| VS Code, Gemini, Windsurf, Notion, Rayrun, MCP Inspector | no successful hosted run recorded; allowlisted, refused at registration, or in-process probe only<!-- claim:B8 --> | NOT_TESTED | NOT_TESTED | - |

Grok Chat and Grok Bot are different surfaces. The project's own comparison with a synthetic
fixture (no Telegram data) mounted in Grok Chat web in two runs and did not mount in one Grok Bot
web run.<!-- claim:B9 --> The root cause is recorded as inconclusive, so this draft does not attribute
the difference to either vendor or to a specific cause.<!-- claim:B10 -->

## How to test a host yourself

1. **Sign-in:** does the OAuth flow complete, including the Telegram confirmation, within the
   host's time window?
2. **Token issuance:** does the client receive a token and keep it past the first refresh?
   (The compatibility matrix lists refresh past the first token lifetime as not covered for
   several hosts.)<!-- claim:B11 -->
3. **One permitted read:** call a read-only tool such as `get_unread_messages` against a test
   account and check the result in Telegram.
4. **Scope behavior:** request only read scopes and check what the token actually carries. A request that
   names scopes is intersected with the account's entitlement for the negotiable scopes (operator
   membership scopes and client ceilings sit outside this rule), while a request that names none is
   not narrowed by the request (a client ceiling can still limit the grant).<!-- claim:B12 -->
5. **UI rendering:** call `telegram_dashboard`; record whether a card mounts, whether Refresh works.
6. **Fallback:** confirm a useful text answer when no card mounts.

Record host name, exact version, date and result in each cell, and leave `NOT_TESTED` where you
did not run it.

## Why the distinction matters

A host may complete sign-in and a tool call yet show no card at step 5. The Grok Bot records above are
an example of a text-only result with a tool call reported OK on one surface; they do not show that
steps 1 to 4 were all verified there, and the cause is not established. It should change
how you read an advertised "supports MCP".

**Compare hosts:** [tg.mctl.ai/platforms](https://tg.mctl.ai/platforms)
