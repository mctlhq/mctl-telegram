---
title: "Connect Telegram to ChatGPT or Claude: start read-only"
slug: connect-telegram-to-chatgpt-or-claude-read-only
status: DRAFT-NOT-APPROVED-FOR-PUBLICATION
pilot_candidate: A
audience: founders and developers who live in Telegram and want an AI assistant to read it
canonical_destination: "https://tg.mctl.ai/docs (enrich) - owner decision required, see decisions.md D5"
cta: "https://tg.mctl.ai/ (existing canonical onboarding)"
intent_query_hypotheses: ["connect telegram to claude mcp", "telegram mcp server chatgpt", "read telegram messages with ai assistant"]
claims_manifest: ../manifests/a.claims.json
evidence_date: 2026-12-13
evidence_revision: "mctlhq/mctl-telegram@6577e14a27f72fb79644b1b3b0d98bfa015001f2"
review_digest: "BOUND AT REVIEW - see ../review/independent-review.md"
---

> **DRAFT. Not approved, not published.** Every `<!-- claim:ID -->` anchor maps to an entry in
> `../manifests/a.claims.json`. Host menu names were **not** re-verified live for this draft.
> All examples are synthetic.

# Connect Telegram to ChatGPT or Claude: start read-only

Telegram chats are where many decisions are made and many questions go unanswered. This guide
connects your own Telegram account to an AI assistant through a remote
[MCP](https://modelcontextprotocol.io/) server, and keeps the first session read-only.

MCTL Assistant is an independent, unofficial third-party connector. It is not affiliated with,
endorsed by, or operated by Telegram, Anthropic or OpenAI.<!-- claim:A1 -->

## What you are connecting

The hosted endpoint is `https://tg.mctl.ai/mcp`.<!-- claim:A2 --> It requires OAuth: an unauthenticated
request was refused (HTTP 401) when probed on 2026-12-13, and the server publishes standard OAuth
discovery metadata with PKCE (S256).<!-- claim:A3 -->
You sign in with Telegram when the browser opens.<!-- claim:A4 -->

## Step 1 - Add the connector

The repository README documents these paths. Menu names change between client releases, so treat
them as a starting point and check your client's current UI.<!-- claim:A5 -->

- **Claude:** Customize -> Connectors -> Add custom connector, name it `MCTL Assistant`, URL
  `https://tg.mctl.ai/mcp`.<!-- claim:A6 -->
- **ChatGPT (web):** Plugins -> Personal -> Add -> custom MCP server, Server URL
  `https://tg.mctl.ai/mcp`, authentication OAuth. MCTL is not in the public plugin directory;
  adding it as your own plugin is the documented path, per the README snapshot; plan or workspace eligibility was not verified.<!-- claim:A7 -->

Per-host status and dates live in the [compatibility matrix](https://github.com/mctlhq/mctl-telegram/blob/main/docs/platforms/compatibility.md).
That matrix records Claude and ChatGPT sign-in, token issuance and tool calls as observed by the
project owner on 2026-11-22; that is a dated owner observation, not a guarantee for your client
version today.<!-- claim:A8 -->

## Step 2 - Choose read-only

According to the README, the first connection asks which permissions to grant and "Read only" is the default.<!-- claim:A9 -->
For an account created through the sign-in flow, sending is opt-in: the send choice starts
unchecked.<!-- claim:A10 -->

Server-side settings matter more than any instruction you type to the assistant:

1. A real send needs all of: the server-wide send switch, the `telegram:messages:send` scope on the
   token, and the per-account send setting. A missing scope can cause the call to be refused outright;
   if only the account setting is off, the send tool returns a dry-run preview and nothing is
   sent.<!-- claim:A11 -->
2. You can turn sending on later from the account page after browser sign-in. The
   `set_send_consent` tool available to clients can only turn it off; the tool that enables sending for
   an account is restricted to operators.<!-- claim:A12 -->

OAuth scopes are separate from the account setting. If your client names no scope, the request is not
narrowed and the token can carry the full set the account is entitled to (a client-specific ceiling may
still apply), so prefer clients that let you request only
`telegram:dialogs:read telegram:messages:read`.<!-- claim:A13 -->

## Step 3 - Try a synthetic read

Start with a prompt that asks only for a read (the prompt enforces nothing; the settings above do):

```text
Summarize unread messages in my project chat. Separate decisions from open questions,
cite the message each point comes from, and do not send, edit or delete anything.
```

Read tools such as `list_dialogs`, `get_unread_messages` and `get_messages` are annotated
read-only in the tool descriptors.<!-- claim:A14 --> Then **check the result in Telegram itself**:
open the chat and confirm each cited message exists and says what the summary claims.

## What to know before you rely on it

- Your prompts, tool arguments and tool results, including message text, pass through your AI
  client and are processed by that provider under its own policy.<!-- claim:A15 -->
- For ordinary calls the server fetches messages for the request and does not copy message bodies
  into its audit log. For a hosted account it stores an encrypted session blob, your Telegram user ID
  and display details, and audit metadata. Optional features such as the Communication Agent store
  encrypted message content and are not covered here.<!-- claim:A16 -->
- You can hide specific chats from every connected assistant on the account page; this is one
  list per Telegram account, not per client.<!-- claim:A17 -->
- You can disconnect the Telegram session or delete your MCTL account record. The MCP tools for
  this need the `account:manage` scope, and the account page offers the same actions. See the
  [privacy page](https://tg.mctl.ai/privacy).<!-- claim:A18 -->

## Next

Sending is a separate, deliberate step. Read [Secure remote Telegram MCP](c-secure-remote-telegram-mcp.md)
before enabling it, and see [Telegram MCP across ChatGPT, Claude and Grok](b-mcp-tools-vs-ui-compatibility.md)
if you are choosing a host.

**Try it:** [tg.mctl.ai](https://tg.mctl.ai/)
