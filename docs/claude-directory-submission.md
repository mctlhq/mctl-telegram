# Claude Connector Directory: submission packet

Answers for the submission portal at <https://claude.ai/directory/manage>
(Submit new → MCP connector), checked against the live server and the code on
2026-12-11. It replaces `docs/archive/claude-connector-submission.md`, which
described the retired form flow and a 14-tool surface.

Sources:
- Submission steps: <https://claude.com/docs/connectors/building/submission>
- Review criteria: <https://claude.com/docs/connectors/building/review-criteria>

**No credentials go in this file or in the portal.** The current docs say so
explicitly. If the listing is escalated to Verified review, a reviewer asks
for test access by email (see [Test access](#8-test--launch)).

## How review works now

- Every submission is scanned automatically and, by default, published as a
  **Community** connector. No form, no mandatory human review.
- Anthropic may escalate a listing to **Verified** review. Reviewers then run
  each tool and ask for test access by email. The same criteria apply to both
  labels.
- Verified is required for MCP App embedded sites and entry points. This
  server ships MCP App UI resources (see [Tools](#2-tools)), so expect the
  Verified path or ask `mcp-review@anthropic.com` how the App parts are
  handled for a Community listing.

## Before you open the portal

| Item | Value | Status |
|---|---|---|
| Server URL | `https://tg.mctl.ai/mcp` | 401 + `WWW-Authenticate` with `resource_metadata` when unauthenticated |
| OAuth metadata | `/.well-known/oauth-authorization-server`, `/.well-known/oauth-protected-resource/mcp` | S256 PKCE, dynamic client registration, revocation |
| Documentation | `https://tg.mctl.ai/docs` | 200 |
| Privacy policy | `https://tg.mctl.ai/privacy` | 200; covers collection, use, storage, sharing, retention, contact |
| Terms | `https://tg.mctl.ai/terms` | 200 |
| Security | `https://tg.mctl.ai/security` | 200 |
| Icon | `https://tg.mctl.ai/favicon.svg` | 200 |
| Carousel screenshots | needed because the server has MCP App UI | **to prepare** |

## Which account to connect for the tool sync

The portal's Tools step syncs from whichever account is connected, so the
account decides what the listing shows.

- **Use a normal client-tier account, not an admin.** An admin token holds
  `admin:users` and possibly `admin:broadcast`, and the listing would then
  publish the 17 operator and broadcast tools
  (`internal/mcp/toolscopes.go`).
- A client-tier account gets `telegram:dialogs:read`, `telegram:messages:read`,
  `telegram:messages:send`, `telegram:messages:pin` and `account:manage`
  (`internal/oauth/server.go`, `ResolveScopes`). That shows every user tool.
- The per-account `send_enabled` flag does not hide tools; it only gates real
  delivery. A new account defaults to read-only sending (commit 953447db), and
  that is fine for the sync.
- Connect without a tool profile. `draft_reply` and `send_reply` exist only
  in the `core-reply` profile.
- Production runs the MCP Apps surface in workspace-only mode
  (`AppsWorkspaceOnly`, `legacyAppsEnabled()` in `internal/mcp/server.go`), so
  the six legacy App tools (`prepare_send_message`, `prepare_dashboard_action`
  and the four `*_dashboard_template` tools) are not registered there. The
  listing therefore shows **37 tools** (38 until `prepare_pin_message` was
  retired after the first review). Verified on 2026-12-11 with the
  connector signed in as the non-admin demo identity (then 38 tools), no operator
  tools, `get_my_send_status` reports the send scope with `send_enabled=false`.

## 1. Connection

- Server URL: `https://tg.mctl.ai/mcp`
- One URL for all users. Do not pick "Users connect to different URLs".

## 2. Tools

62 tools exist in the code; 45 are user tools and 17 are operator tools hidden
from non-admins. Production lists 37 of the user tools (see
[Which account to connect](#which-account-to-connect-for-the-tool-sync)); the
tables below cover every user tool and mark the ones production does not
register. Every tool has a `title` and explicit `readOnlyHint`,
`destructiveHint`, `idempotentHint` and `openWorldHint`, enforced by
`internal/mcp/annotations_test.go` and `internal/mcp/toolclasses_test.go`.
The longest name is 31 characters. The generated source of truth is
`docs/tool-descriptors.json`.

**Read-only (20)**

| Tool | Title |
|---|---|
| `draft_reply` | Draft Telegram Reply (core-reply profile only) |
| `get_dashboard_template` | Get a dashboard template (not on production) |
| `get_media` | Download media from a Telegram message |
| `get_message_context` | Get Message Context |
| `get_message_reactions` | Get Message Reaction Counts |
| `get_messages` | Get Messages |
| `get_my_audit_log` | Read your own audit log |
| `get_my_identity` | Read your Telegram identity |
| `get_my_notification_preferences` | Read your notification preferences |
| `get_my_send_status` | Check whether your account can send |
| `get_unread_messages` | Get Unread Messages |
| `list_assistants` | List assistants you can install |
| `list_dashboard_templates` | List dashboard templates (not on production) |
| `list_dialogs` | List Telegram Dialogs |
| `list_folders` | List Telegram Chat Folders |
| `list_pinned_messages` | List Pinned Messages |
| `list_topics` | List Forum Topics |
| `prepare_get_media` | Read media details |
| `search_messages` | Search Telegram Messages |
| `telegram_dashboard` | Telegram Workspace |

**Write, not destructive (6)**

| Tool | Title |
|---|---|
| `fork_assistant` | Fork a catalog assistant privately |
| `prepare_dashboard_action` | Prepare a dashboard action (not on production) |
| `prepare_send_message` | Prepare a message to send (not on production) |
| `save_dashboard_template` | Save a dashboard template (not on production) |
| `update_fork` | Change your private assistant fork |

**Destructive (20)**

| Tool | Title |
|---|---|
| `delete_dashboard_template` | Delete a dashboard template (not on production) |
| `delete_fork` | Delete your private assistant fork |
| `delete_messages` | Delete Telegram Messages |
| `delete_telegram_account` | Delete Telegram account (hard delete) |
| `disconnect_telegram_account` | Disconnect Telegram account |
| `edit_message` | Edit Telegram Message |
| `forward_messages` | Forward Telegram Messages |
| `install_assistant` | Install an assistant on your account |
| `mark_read` | Mark Telegram Chat Read |
| `pin_message` | Pin / Unpin Telegram Message |
| `revoke_local_bridge_device` | Revoke one of your own Local Bridge devices |
| `save_draft` | Save Telegram Draft |
| `send_media` | Send Telegram Media |
| `send_message` | Send Telegram Message |
| `send_reply` | Send Drafted Telegram Reply (core-reply profile only) |
| `set_dialog_state` | Set Telegram Chat Archive or Mute State |
| `set_my_notification_preferences` | Change your notification preferences |
| `set_reaction` | Set Telegram Reaction |
| `set_send_consent` | Turn off sending for your own account |
| `update_install` | Change your assistant install |

**Annotation points a reviewer may question.** The criteria ask for
`destructiveHint: true` on "tools that modify or delete data".

- The six "write, not destructive" tools change this server's own state
  (a confirmation record, a template, a private fork) and never touch the
  Telegram account. They are classified `tierWrite` on purpose in
  `internal/mcp/toolclasses.go`. Only `fork_assistant` and `update_fork` are
  in the production listing. Keep the classification and be ready to
  explain it, or mark them destructive before submitting.
- `draft_reply` is read-only but issues a confirmation id that `send_reply`
  consumes. It is outside the default listing (core-reply profile only).

**MCP App UI.** In the code, 18 tools carry a `ui://mctl-telegram/...`
resource. In production's workspace-only mode Claude shows one interactive
tool, `telegram_dashboard` (the Telegram Workspace app). Prepare carousel
screenshots of that app before submitting.

**Operator tools (hidden, not in the listing).** `list_telegram_identities`,
`get_user_audit_log`, `get_acquisition_report`, `get_connect_audience_report`,
`get_pa_principal_status`, `set_telegram_access`, `set_pa_principal_disabled`,
`set_account_send`, `set_account_mode`, `provision_local_account`,
`revoke_telegram_session`, `revoke_worker_token`, `mint_worker_token`,
`prepare_broadcast`, `list_broadcasts`, `get_broadcast`, `cancel_broadcast`.
They need `admin:users`, `admin:users:read` or `admin:broadcast`, and
`mcpserver.WithToolFilter` removes them from `tools/list` and refuses them on
`tools/call` for everyone else.

## 3. Listing

| Field | Value |
|---|---|
| Server name (≤100) | MCTL Assistant for Telegram |
| One-liner (≤200) | Read, search and answer your own Telegram chats from Claude. Sending stays off until you turn it on. |
| Categories (1–5) | Communication, Productivity |
| Documentation URL | `https://tg.mctl.ai/docs` |
| Privacy policy URL | `https://tg.mctl.ai/privacy` |
| Support contact | `support@mctl.ai` |
| Icon | `https://tg.mctl.ai/favicon.svg` |
| URL slug (permanent) | `mctl-telegram` |

**Description (≤2,000 characters)**

> MCTL Assistant connects Claude to your own Telegram account after you sign
> in with Telegram. Claude can list and search your chats, read unread and
> recent messages, summarize conversations, open media, and draft replies.
>
> Writing is opt-in. A new account is read-only: Claude can prepare a message
> but nothing is delivered until you enable sending on the manage page. Real
> sends, edits, deletions, forwards and pins each need the matching OAuth
> scope, your per-account send consent, and the server-wide send switch.
>
> You stay in control. Chats you hide on the manage page are invisible to
> every connected client. Every tool call is written to an audit log you can
> read and verify through its hash chain. You can disconnect or permanently
> delete your account at any time, from Claude or from the web.
>
> Ordinary tool calls fetch messages for that request and do not store them.
> Your Telegram session is stored encrypted with AES-256-GCM.
>
> MCTL Assistant is an independent, unofficial third-party client of the
> Telegram API. It is not affiliated with Telegram, Anthropic or OpenAI.
> The source code is public at github.com/mctlhq/mctl-telegram.

## 4. Use cases

- **Primary use cases:** triage unread messages; summarize a long chat or
  group; find a message by keyword; draft replies in your own voice; with
  sending enabled, reply, react, pin or archive from Claude.
- **What users need before connecting:** a Telegram account they can sign in
  to (phone code and, if set, 2FA password). No paid plan.
- **Reads, writes or both:** both. Reads by default; writes after the user
  enables sending.

## 5. Company

| Field | Value |
|---|---|
| Company name | MCTL (operated by Dmitrii Mashkov, as stated on `/privacy`) |
| Website | `https://mctl.ai` |
| Primary contact for review updates | `support@mctl.ai` |

## 6. Authentication

- Authentication requirement: **required** (every tool needs a signed-in
  identity).
- Method: OAuth 2.1 with PKCE (S256) and dynamic client registration
  (RFC 7591). Client ID metadata documents are also accepted.
- Leave the optional Anthropic-held client ID and secret empty: Claude
  registers dynamically.

## 7. Data handling

**API ownership: answer "a third party's API you don't control".** This is the
honest answer and the main rejection risk. The criteria say a server "must
call your first-party APIs or ones you legitimately proxy".

Proposed answer text:

> The server calls the Telegram API (MTProto) as a client application
> registered with Telegram under our own api_id, in line with the Telegram API
> Terms of Service. Each user signs in with their own Telegram account and
> authorizes this client; the server acts only on that user's own account and
> only within the OAuth scopes they granted. We are not a Telegram partner and
> do not proxy Telegram on anyone else's behalf. The MCP server domain
> (tg.mctl.ai) is our own service, which also hosts the account management
> page, documentation, privacy policy and terms. Telegram API use and the
> restriction on using Telegram data for AI training are disclosed on /privacy
> and /terms.

- Personal health data: no.
- Sponsored content: no. Telegram may attach sponsored messages to channels;
  they are returned as Telegram supplies them and the server adds none.

## 8. Test & launch

- Confirm every user tool was run as a custom connector in Claude (or with
  MCP Inspector) from a client-tier account before submitting.
- **Do not put credentials in the portal.** If Anthropic escalates to Verified
  review, answer the reviewer's email with access to the demo identity:
  - turn on `DEMO_REVIEWER_ENABLED` and set `DEMO_REVIEWER_*` on production
    first; it is unknown whether they are on today;
  - the `/oauth/authorize` page then offers a password-gated reviewer login
    for one pre-provisioned demo identity, with no phone code or 2FA;
  - send the password by email only.
- What the reviewer can and cannot do (`internal/mcp/reviewer.go`):
  - all read tools work;
  - `send_message` and `send_reply` really deliver, but only to the chats
    listed in `DEMO_REVIEWER_WRITE_PEERS`, given as `user:<id>`, `chat:<id>`
    or `channel:<id>`;
  - every other write, including `pin_message`, is refused with an error, not
    a preview;
  - a tool added later stays refused until it is classified there
    (`TestReviewerWriteRules_CoverEveryRegisteredTool`).
- Suggested reviewer flow: `list_dialogs` → `get_unread_messages` →
  `get_messages` on one chat → ask for a summary → `prepare_send_message` →
  `send_message` to the allowlisted test chat → `get_my_audit_log`.

## 9. Compliance acknowledgments

| Acknowledgment | Position |
|---|---|
| Directory guidelines | Agree. |
| First-party API usage | Read together with step 7: Telegram is a third-party API used as a registered client on the user's own account. Agree only if the owner accepts that position; this is the open risk. |
| Financial transactions | No tool moves money or financial assets. |
| AI media generation | No tool generates images, video or audio. |
| Prompt injection | Descriptions name only this server's own tools; Telegram content is returned as untrusted user data. |
| Conversation data collection | The server never reads Claude's memory, chat history or files. It writes an audit row per call; Telegram message content is stored (encrypted) only when the user turns on Communication Agent, as `/privacy` describes. |
| Public documentation | `https://tg.mctl.ai/docs` is live. |

## 10. Open items before submitting

1. The owner decides whether to submit with the third-party API answer in
   step 7. Nothing else in the criteria blocks a Community listing.
2. Prepare MCP App carousel screenshots.
3. Decide on the `destructiveHint` question for `fork_assistant` and
   `update_fork`, the server-state writes in the production listing.
4. Close or update issue mctlhq/mctl-telegram#852; the disclosure it asks for
   is live on `/privacy` and `/terms`.
5. Check whether the reviewer login is armed on production, only if a
   Verified review is requested.
