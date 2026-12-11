# LLMS.md — mctl-telegram MCP Remote Server Overview

> `mctl-telegram` is a hosted Go MCP (Model Context Protocol) remote server exposing user-authorized Telegram account access (via `gotd/td` MTProto) for Claude (claude.ai and the desktop and mobile apps) and for ChatGPT by URL. Claude Code, Grok and Town are observed working against tg.mctl.ai (2026-11-22). Cursor Desktop completed sign-in and a read-only call (2026-11-24). Other MCP clients, including VS Code, Windsurf, Gemini, Notion and Rayrun, are not yet tested against tg.mctl.ai (per-client status: https://tg.mctl.ai/docs#client-status). If your client does not work, write to support@mctl.ai.

## Core Capabilities

- **Hosted URL**: `https://tg.mctl.ai/mcp` (OAuth 2.1 PKCE + Dynamic Client Registration). Claude is the client we test against: add it as a custom connector. ChatGPT adds it as a personal plugin (Plugins → Add → Add custom MCP server, OAuth), not a directory listing. Cursor Desktop can use the MCTL Assistant plugin or a Custom MCP server. Claude Code, Grok and Town work. VS Code, Windsurf, Gemini, Notion and Rayrun are not yet tested against tg.mctl.ai. If your client does not work, write to support@mctl.ai.
- **Read-only by default**: a newly connected account has `send_enabled=false`; write tools return previews until the owner turns sending on at the manage page; `set_send_consent` can only turn it off.
- **Data Minimization & Encryption**: Message bodies are fetched live for user-requested tool calls and are not persisted for ordinary MCP use (Communication Agent accounts store encrypted content, see `/privacy`). MTProto session blobs are encrypted at rest with AES-256-GCM under per-user HKDF keys.
- **Archived submission packets** (historical): `docs/archive/chatgpt-submission-package.md`, `docs/archive/claude-connector-submission.md`.

## Tool Surface (40 MCP tools)

The authoritative, generated list with schemas and annotations is `docs/tool-descriptors.json`.

### Read (10)
`list_dialogs`, `get_unread_messages`, `get_messages`, `search_messages`, `prepare_get_media`, `get_media`, `get_my_identity`, `get_my_audit_log` (tamper-evident hash-chain), `get_my_send_status`, `get_my_notification_preferences`.

### Write (9)
`prepare_send_message`, `send_message`, `send_media`, `edit_message`, `delete_messages`, `forward_messages`, `set_reaction`, `pin_message`. Sends and pins are gated: server `ALLOW_SEND`, the `telegram:messages:send` scope, and per-account `send_enabled`; otherwise a preview (`sent=false`, `dry_reason`) is returned.

### Own account (5)
`set_send_consent`, `set_my_notification_preferences`, `revoke_local_bridge_device`, `disconnect_telegram_account`, `delete_telegram_account`. All require the `account:manage` scope, which worker and device credentials never carry.

### Your assistant (3)
`list_assistants` (any signed-in connection) lists the installable assistants and which one your account runs, with its `install_revision`. `install_assistant` installs an exact `name`/`version`, starting paused and not listening unless told otherwise; `update_install` takes an RFC 7396 merge `patch` over the install spec and a required `expected_revision`, and refuses with `revision_conflict` (carrying `current_revision`) if the install moved. Both need `account:manage`. No output ever carries install values or owner notes. See `docs/assistants/spec.md`, "MCP tools".

### Admin, `admin:users` scope (9)
`list_telegram_identities`, `get_user_audit_log`, `set_telegram_access`, `set_account_send`, `set_account_mode`, `revoke_telegram_session`, `provision_local_account`, `mint_worker_token`, `revoke_worker_token`.

### Broadcast operators, `admin:broadcast` scope (4)
`prepare_broadcast`, `list_broadcasts`, `get_broadcast`, `cancel_broadcast`. No tool can approve a broadcast; a human approves in the browser.

## Package Architecture

- `cmd/server/`: Main server entrypoint serving `/mcp`, `/privacy`, `/terms`, `/docs`.
- `internal/mcp/`: MCP server implementation, tool definitions, and schema annotations (snapshot in `docs/tool-descriptors.json`).
- `internal/telegram/`: `gotd/td` MTProto client lifecycle and session management.
- `internal/auth/`: OAuth 2.1 server, PKCE verification, and token handlers.
- `internal/crypto/`: Per-user AES-256-GCM session blob encryption.

## Testing Commands

```bash
go test ./... -v                 # Run full Go test suite
go test ./internal/mcp -v        # Test MCP tool handlers and dry-run guarantees
```
