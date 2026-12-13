---
title: "Secure remote Telegram MCP: permissions, consent and session custody"
slug: secure-remote-telegram-mcp-permissions-consent-custody
status: DRAFT-NOT-APPROVED-FOR-PUBLICATION
pilot_candidate: C
audience: privacy-conscious developers evaluating a remote MCP server that touches private chats
canonical_destination: "https://tg.mctl.ai/security and /docs/local-bridge (enrich) - owner decision required, see decisions.md D5"
cta: "https://tg.mctl.ai/security and https://tg.mctl.ai/docs/local-bridge"
claims_manifest: ../manifests/c.claims.json
evidence_date: 2026-12-13
evidence_revision: "mctlhq/mctl-telegram@6577e14a27f72fb79644b1b3b0d98bfa015001f2"
review_digest: "BOUND AT REVIEW - see ../review/independent-review.md"
---

> **DRAFT. Not approved, not published.** Public documentation and code only; internal
> deployment details, credentials and vulnerabilities are deliberately omitted. No compliance,
> certification or end-to-end-encryption claim is made.

# Secure remote Telegram MCP: permissions, consent and session custody

Read-only is a sensible place to start. This article explains what actually enforces that, what it
does not cover, and what to review before you enable writes.

## A prompt is not a permission

"Please do not send anything" is a request to a model. Enforcement belongs on the server:

- **OAuth scopes** bound what a token can do. When the authorization request names scopes, the
  token carries the intersection of the account's entitlement and what was requested for the
  negotiable scopes (a client-specific ceiling can narrow it further); refresh can preserve or shrink a grant but not widen it. Operator membership
  scopes are outside this negotiation.<!-- claim:C1 -->
  If the request names no scope, it is not narrowed and the full entitled set is granted, subject to any
  client-specific ceiling.<!-- claim:C2 -->
- **Account-level send consent** is a separate switch. A real send needs the server-wide send switch,
  the send scope and the per-account setting; a missing scope can refuse the call, and a call that only
  lacks the account setting returns a dry-run preview.<!-- claim:C3 -->
- **Ordinary clients cannot turn sending on.** Consent is enabled by the owner on the account page after browser
  sign-in. The client-facing `set_send_consent` tool can only turn it off; an operator-only tool
  exists that can enable sending for an account.<!-- claim:C4 -->
- **Hidden chats** are one list per Telegram account, enforced on the server for every connected
  client: hidden chats disappear from listings and search, and read, send, forward, pin and media
  access are refused. It is not a per-client control, and a connected client cannot read or edit the list.<!-- claim:C5 -->

## Session custody: hosted versus Local Bridge

- **Hosted (default).** The server stores an encrypted Telegram session blob per account
  (AES-256-GCM, per-user derived key) and makes Telegram calls for you.<!-- claim:C6 -->
- **Local Bridge (optional, beta).** The Telegram session stays on a machine you control. A
  brand-new account activated this way has no stored session on the server, and its first
  credential is read-only.<!-- claim:C7 -->
- **What neither changes:** the relay still sees payloads in memory to route them. Local Bridge
  is not end-to-end encryption between your assistant and your daemon.<!-- claim:C8 -->
  And whichever mode you use, tool results, including message text, are returned to your AI
  client and processed by that provider under its own policy.<!-- claim:C9 -->
- **Beta limits (as documented at the pinned revision; deployed behavior not verified):** seven tools
  return an explicit error in Local Bridge mode (including `search_messages` and `send_reply`), one
  account per machine, and a hosted account moves to local mode only through an operator
  step.<!-- claim:C10 -->

## Revocation

- `disconnect_telegram_account` erases the stored session and asks Telegram to end it (best effort: if
  Telegram cannot be reached the device may stay listed and you close it in Telegram settings), keeping
  the client's OAuth connection; `delete_telegram_account` also revokes OAuth refresh tokens,
  worker tokens and Local Bridge devices. Both MCP tools need the `account:manage`
  scope.<!-- claim:C11 -->
- Removing the connector in your AI client revokes its refresh tokens only if that client calls the
  revocation endpoint; access tokens already issued survive until they expire.<!-- claim:C12 -->
- **Access tokens are not individually revocable during their lifetime.** The privacy page states at
  most one hour in production; the repository default is configurable with a documented ceiling, and
  the deployed value was not verified for this draft.<!-- claim:C13 -->

## Checklist before enabling writes

1. Confirm which scopes your client really requested.
2. Hide chats the assistant must never touch, and remember the list is account-wide.
3. Decide hosted versus Local Bridge, knowing the relay still sees payloads.
4. Enable sending on the account page only for a task that needs it; turn it off after.
5. Read the [privacy page](https://tg.mctl.ai/privacy) and [security page](https://tg.mctl.ai/security).

MCTL Assistant is an independent, unofficial connector, not affiliated with Telegram, Anthropic or
OpenAI.<!-- claim:C14 -->

**Read the details:** [Security](https://tg.mctl.ai/security) | [Local Bridge](https://tg.mctl.ai/docs/local-bridge)
