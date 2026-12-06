# Telegram Dictator vs MCTL Personal Assistant: architecture gap analysis (spike #1622)

Status: PROPOSED research. Refs #1622 (not Closes). Docs only: no code, schema,
flag, workflow, dependency or deployment change. Creating this document grants
no authority and ships no feature. Every recommendation below is pending the
owner's verdict. Nothing is merged by the author, and the follow-up issue drafts
in section 9 are not filed.

## 0. Pins, evidence limits and labels (read first)

### 0.1 Pins

| Source | Pin | Read on |
|---|---|---|
| `TelegramMessenger/Dictator` (cited as `D:`) | `93f3e818f3b0a1e7406341e925f794285b462f79`, committed 2026-12-02 21:26 +0400, the commit `HEAD` pointed at on 2026-12-03 | 2026-12-03 |
| `TelegramMessenger/telegram-macos` (cited as `TM:`) | `c364d063a568929a6ad1506c602b9a1d8dbbea6d`, committed 2026-12-02 18:51 UTC, default branch `master`, licence GPL-2.0 | 2026-12-03 |
| `TelegramMessenger/Loom` (cited as `L:`) | gitlink recorded in `TM` at `packages/Loom`: `6dee64f426d097f57451f97ee3c2c976be707d47` (the gitlink commit resolves on GitHub); `main` was `92d42723b2a5599c8a3d1d494829491f527e85cb` at read time. Docs were read from `main` through the GitHub API, so they are not pinned to the gitlink | 2026-12-03 |
| `NousResearch/hermes-agent` (cited as `H:`) | latest release `v0.23.6` (published 2026-12-02), tag object `da946250c0b2007b2a0b04efe51815849fa63ed3`, release target `a6d60eda2aa6d0bf59189a79647ca8e35600a141`. Only the licence file and release metadata were read | 2026-12-03 |
| `vercel-labs/agent-desktop` | only its licence file was read (Apache-2.0 by GitHub licence detection) | 2026-12-03 |
| `google/A2UI`, `ag-ui-protocol/ag-ui`, `modelcontextprotocol/ext-apps` | READMEs only, at `a7631c25ad42`, `d80e95424fe9`, `87bcdc8cb626` respectively | 2026-12-03 |
| `mctlhq/mctl-telegram` (cited as `M:`) | `origin/main` = `2761b00af5ea3b2d30c99c83fc4c15c7964e6238` | 2026-12-03 |

The `TM` repository pins its own copy of Dictator as the submodule
`tools/agent-harness` at `8e0ff97e206a658c6fbadc8d68e8e88cc829c10a`
(`TM:.gitmodules`, gitlink), which is not the Dictator pin above. Dictator
claims here are about the Dictator pin; the two moved independently.

### 0.2 Statement

Nothing was installed, built, run or logged in. No Dictator, Hermes or Loom
code is copied into this document: it holds prose, tables and diagrams only,
with short attributed paraphrases. No production system was accessed and no
MCTL secret was used. Source files were read from read-only clones in a
scratch directory outside this repository.

### 0.3 Evidence labels

- `VERIFIED`: read in source at the pin above (`path:line`).
- `VENDOR-DOCUMENTED`: stated in a README or doc of the vendor, with no source
  confirmation. Says nothing about what the code does.
- `UNKNOWN`: not read, not reachable or not found. Never read as "absent".
- A `NOT FOUND` entry means a targeted search of the named files found nothing;
  it is evidence about those files only.

### 0.4 Correction to the proposal's working assumption

The proposal assumed that `packages/LocalAgent`, `packages/AIAssistantUI` and
`packages/Loom` of the Telegram macOS tree are not public. That is wrong at the
pins above: `TM` is a public repository (GPL-2.0, `TM:LICENSE:1`), and
`packages/LocalAgent`, `AIAssistantUI`, `LoomWidgets`, `LoomCompilerXPC` and
`LockdownMode` exist in it. `packages/Loom` is a submodule pointing at the
public `TelegramMessenger/Loom` repository. So the Telegram-side transport is
`VERIFIED` below where read, not `UNKNOWN`. Parts that were not read are marked
`UNKNOWN` (not-read), not `not public`.

Search record for this claim: repository `TelegramMessenger/telegram-macos`,
commit `c364d063a568`, date 2026-12-03, GitHub code search counts for `Loom`
(3248), `LoomWidgets` (17), `LoomCompilerXPC` (56) and `agent-harness` (42);
directory listing of `packages/`.

### 0.5 Access limits and unverified hypotheses

- Not read: `TM:packages/AIAssistantUI` (only its doc description),
  `TM:packages/LockdownMode` internals, `telegram-tools.json`, Hermes Agent
  source, the Loom engine source, the Loom licence (none found, see section 6).
- The Dictator marketing page (`macos-beta.telegram.org/dictator/`) was not
  fetched; no claim here relies on it.
- Docs in `D:docs/` describe behaviour; where a statement rests only on them it
  is `VENDOR-DOCUMENTED`.
- Hypotheses left unverified: (a) that `AIAssistantUI` history is encrypted at
  rest (only `TM:...AIAssistantEncryptedStorage.swift` was seen, not its
  call sites); (b) that the Telegram-side audit log is not tamper-evident (no
  hash chain was found in the files read, but the stamp at
  `TM:packages/LocalAgent/Sources/LocalAgent/AIAgentAuditLog.swift:138` was not
  analysed); (c) whether `PA_ENABLED` is set in production (not observed; the
  deployed config of tenant `labs` shows image `0.160.0`, host `tg.mctl.ai`,
  nothing about PA flags).
- Issue states were read with `gh` on 2026-12-03 and can change.

## 1. Dictator component trace

All `D:` paths are under `Sources/HarnessCore/` unless stated.

### 1.1 Voice and input

- Push-to-talk dictation is a separate macOS feature of the app, with
  Accessibility and Speech permissions: `D:Sources/AgentHarnessApp/Dictation/DictationController.swift:853`
  (`AXIsProcessTrusted`), `:1612` (`SFSpeechRecognizer` authorisation). `VERIFIED`.
- Voice messages sent into the AI Assistant chat are transcribed by a Whisper
  plugin inside the VM: `D:docs/architecture.md` (AI Assistant bullet).
  `VENDOR-DOCUMENTED`. The plugin hook is `D:TinyAsrPlugin.swift` (not read in
  detail).
- Over the optional bot, voice notes are downloaded with `getFile` and sent as
  `audio`: `D:docs/architecture.md` (remote control bot bullet),
  `VENDOR-DOCUMENTED`; the Bot API client is in `D:TelegramBot/TelegramBotMedia.swift`
  (not read).

### 1.2 Telegram transport (local)

- Transport lives in `TM:packages/LocalAgent`, not in Dictator.
  `LocalAgentActionService` performs the agent's Telegram actions through
  the Mac app's own MTProto session (`TM:packages/LocalAgent/Sources/LocalAgent/LocalAgentActionService.swift:540`,
  `perform(action:params:permissions:audit:)`). `VERIFIED`.
- Secret chats are never available to the agent: message hooks skip peers in the
  `SecretChat` namespace (`TM:.../LocalAgentMessageHooks.swift:199`, `:411`, `:669`)
  and the action layer names secret chats and service notifications as
  unavailable (`TM:.../LocalAgentActions.swift:274`). `VERIFIED`.
- The Mac app polls the harness every 2 seconds (`TM:.../AIAssistantService.swift:189-190`,
  timer with `timeout: 2, repeat: true`). `VERIFIED`.
- The client refuses a socket not served by a binary signed as the harness
  identity: `D:ClientPeer.swift:89-92` (code requirements), `D:ClientPeer.swift:42-43`
  (`allows(method:path:peerTrusted:selfSigned:override:)`); the hardened-runtime
  and `get-task-allow` check is at `D:ClientPeer.swift:80`. `VERIFIED`.
- The socket file is created with mode 0600: `D:ClientServer.swift:160`. `VERIFIED`.

### 1.3 Hermes runtime

- The agent is Hermes Agent, installed in the VM from `NousResearch/hermes-agent`
  releases: repository constant `D:AgentUpdates.swift:99`, releases API
  `:101`, checkout path `:222`, install script URL for a tag `:237` (and the
  `main` script at `:223`). `VERIFIED`.
- Because the install script is fetched by tag (`:237`) with a commit field that is
  only kept when it looks like a commit (`:86`), the pin is by release tag, with
  an optional commit. Whether the commit is compared against the tag after
  install was not traced. `UNKNOWN`.
- The Hermes API server key is random on every boot and known only to the host:
  `D:docs/architecture.md` ("What isolates the agent"). `VENDOR-DOCUMENTED`.
- Hermes commands in the VM run without Hermes approval prompts by default
  (Settings, "Run commands without asking"): `D:docs/architecture.md`.
  `VENDOR-DOCUMENTED`.

### 1.4 Model and provider proxy

- A host-side HTTP proxy is the only path to the model. It adds the real key
  on the host (`D:ProxyServer.swift:748`, `:803`). `VERIFIED`.
- Policy: default model, allowed models and a `max_tokens` cap are held in
  `LLMPolicy` (`D:ProxyServer.swift:217`); the path allowlist
  (`chat/completions`, `models`, `generation`, `key`) is `VENDOR-DOCUMENTED`
  (`D:docs/architecture.md`) with the completion branch visible at
  `D:ProxyServer.swift:691`.
- A daily request limit is a config value, `D:Harness+Controls.swift:18`, `:107`.
  `VERIFIED`.
- Secrets configured by the user are redacted from model requests and replies
  by the proxy: `D:ProxyServer.swift:715`, `:720`, `:752`. `VERIFIED`.
- Provider choice includes OpenRouter, a ChatGPT sign-in bridge and local models
  (`D:ChatGPT/ResponsesBridge.swift`, `D:LLMProviders.swift`); not read in detail.

### 1.5 Credential custody

- Keychain items are stored `kSecAttrAccessibleWhenUnlockedThisDeviceOnly`
  (`D:SecretStore.swift:220`) and the code inspects the keychain ACL for which
  apps can read an item (`D:SecretStore.swift:78-90`, `verdict`). `VERIFIED`.
- The bot token is kept in the Keychain as `telegram-bot-token`, not in
  `config.json` or the journal: `D:docs/architecture.md`. `VENDOR-DOCUMENTED`.
- User secrets (Settings, Secrets) do reach the VM as environment variables
  (`D:docs/architecture.md`, Secrets bullet). `VENDOR-DOCUMENTED`. So "the key never
  enters the VM" holds for the model key only; other secrets do enter it, and
  the proxy redaction (above) is the compensating control. Under Lockdown,
  secrets are not passed (`D:LockdownPolicy.swift:14` summary line). `VERIFIED`.

### 1.6 Virtual machine

- Apple Virtualization.framework (`VZVirtualMachine`) with a virtio socket
  device: `D:HarnessVirtualMachine.swift:4`, `:19`, `:205`. `VERIFIED`.
- Host-guest channels are vsock only: a listener accepts guest connections
  (`D:HarnessVirtualMachine.swift:146`); the ports (8080 proxy, 8642 agent API)
  are `VENDOR-DOCUMENTED` in `D:docs/architecture.md`.
- With the internet switch off, the VM has no network device
  (`D:HarnessVirtualMachine.swift:180`, `configuration.networkDevices = []`; the
  status text at `:122`). `VERIFIED`.

### 1.7 Networking and guest-side egress

- With internet on (the default, `D:HarnessConfig.swift:18`), a NAT device is
  attached: `D:HarnessVirtualMachine.swift:177-178`. `VERIFIED`.
- Egress control is a set of nftables rules written for the unprivileged guest
  user `hermes`: TCP redirected to a guest-local relay on port 3129, DNS to
  5353, IPv6, non-DNS UDP, TCP/53 and ICMP rejected
  (`D:EgressGuest.swift:7-21`). `VERIFIED`.
- These rules run inside the guest. They bind the `hermes` user id only
  (`meta skuid "hermes"`, `:10-17`), so they do not bind root in the guest or
  any other uid, and a guest root compromise can remove them. The host does not
  filter the NAT traffic in the files read. This is a guest-enforced control.
  The `GuestGuardian` and relay sources are embedded there
  (`D:EgressGuest.swift:25`); the relay's allow decisions were not traced. `UNKNOWN`.

### 1.8 Persistence and memory

- State lives under `~/Library/Application Support/AgentHarness/`; the journal,
  keys and memory stay there while the VM disks may move to another volume:
  `D:docs/architecture.md` ("VM storage"). `VENDOR-DOCUMENTED`.
- A run that did not stop cleanly restarts from the clean snapshot, keeping the old
  disk for a week: `D:Harness+Lifecycle.swift:382-388`. `VERIFIED`.
- Chat history is stored in the account folder (`ai-assistant/history.json`):
  `D:docs/architecture.md`, `VENDOR-DOCUMENTED`. An encrypted-storage layer exists
  in `TM:.../AIAssistantEncryptedStorage.swift:21` (prefix `TGASSIST`); what it
  covers was not traced (hypothesis (a) above).

### 1.9 Reconnect

- The Mac app re-polls every 2 seconds and watches the socket path
  (`TM:.../AIAssistantService.swift:189`, `TM:.../LocalAgentSocketWatcher.swift:30`). `VERIFIED`.
- VM boot failures retry with growing delays: `D:BootRetry.swift:3-20`. `VERIFIED`.
- A Telegram send that can wait keeps its remote buttons up to 12 hours:
  `D:TelegramBot/TelegramBotConfirm.swift:44` (`longest`), `:272`, `:305`.
  `VERIFIED`.

### 1.10 Grants and revocation

- Per-action `allow` / `confirm` / `deny`: `D:TelegramPermissions.swift:5`.
  `fullAccess` is honoured only for permission files with `version >= 2`
  (`:7`, `:35`); `blockedChats` (`:12`) and `maxMessages = 30` (`:13`).
  `VERIFIED`. The permissions load through `StateSeal` (`D:StateSeal.swift:12`).
  A tamper-seal over the file is `VERIFIED` to exist; the algorithm was not read.
- The Mac app sends the policy with every action and Telegram applies it
  (`D:docs/architecture.md`, `VENDOR-DOCUMENTED`); the Telegram-side copy is
  `TM:.../LocalAgentPermissions.swift:15-46` (same `version` rule). `VERIFIED`.
- Removing an account revokes its passcode gate:
  `TM:.../LocalAgentAccountLifecycle.swift:21`. `VERIFIED`.
- The agent cannot edit the policy: it lives in files on the Mac
  (`D:docs/architecture.md`). `VENDOR-DOCUMENTED`.

### 1.11 Host OS integration

- Mac scripts are a fixed list; each is allow / ask / never; the agent supplies only
  values (`D:MacScripts.swift`; `memoryKey` at `:385`). `VERIFIED` for the key rule.
- `agent-desktop` (Apache-2.0) is shipped inside the app to see and operate Mac apps:
  `D:docs/architecture.md`, `D:.gitmodules:1-3`. `VENDOR-DOCUMENTED` for use.
- Screen lock: the agent's access follows the passcode and screen lock state
  (`TM:.../LocalAgentLockPolicy.swift:32-42`). `VERIFIED`.

### 1.12 Audit

- The harness journal is a rotating plain text log with a timestamp and channel
  per line (`D:Journal.swift:53` `log`, `:41` `rotate`). The rotation deletes the
  previous file and moves the current one (`:41-47`). There is no hash, MAC or
  chain in the file (the whole file is 72 lines). `VERIFIED`. Model output can
  appear in it (for example `D:Harness.swift:161` logs the first 200 characters of a
  reviewer answer).
- The Telegram-side action audit log appends one entry per action with outcome
  `done` / `declined` / `blocked` / `failed` and drops chat names and detail in
  the stored form (`TM:.../AIAgentAuditLog.swift:2-8`, `:24`, `:53`, `:90-91`);
  it keeps at most 5000 entries (`:62`, `limit`). `VERIFIED` for those
  properties; no chain found (hypothesis (b)).
- Every remembered "Always" choice is journalled
  (`D:RememberedAnswers.swift:41-53`). `VERIFIED`.

### 1.13 Other relevant pieces

- Prompt-injection taint: per-session tainted state with a window after tainted
  reads (`D:InjectionGuard.swift:431`, `:447`; windows `:143-246`). `VERIFIED`.
- Emergency stop (Lockdown): a fixed set of disabled services and a tool
  allowlist (`D:LockdownPolicy.swift:4-8`) and a summary (`:11-19`): no
  automations, VM without internet except the model, commands ask, secrets not
  passed, Gmail/phone/Mac off, web off, Telegram read-only. `VERIFIED`.
  `isLockdown` is read from config (`D:Harness+Lockdown.swift:6-13`).
- Integrity watch on Python injection surfaces (`.pth`, `*customize.py`):
  `D:IntegrityWatch.swift:773`. `VERIFIED`.
- Updates require a DSA signature (and, once a key is present, Ed25519) and a
  Telegram-team-signed app: `D:docs/architecture.md`. `VENDOR-DOCUMENTED`.
- Owner-paired remote bot: only the paired private chat is heard; pairing is a
  one-use code (`D:TelegramBot/TelegramBotRules.swift:205`, `:157`); remote
  confirmation kinds are a fixed set (`D:TelegramBot/TelegramBotConfirm.swift:47`:
  `send_message`, `edit_message`, `send_file`, `gmail-send`, `macfile`).
  `VERIFIED`. Everything else, and every "Always" answer, is Mac-only
  (`D:docs/architecture.md`), `VENDOR-DOCUMENTED`.

## 2. Diagrams

Mermaid, so they render in the GitHub preview.

### 2.1 Dictator components

```mermaid
flowchart LR
  subgraph Mac
    TG["Telegram.app (TM: LocalAgent, AIAssistantUI)"]
    SOCK["agent.sock (0600, signature-checked)"]
    HARNESS["Dictator host: policies, journal, proxy"]
    KC[("Keychain: model key, bot token")]
    subgraph VM["Linux VM (Virtualization.framework)"]
      HERMES["Hermes Agent"]
      NFT["nftables + relay (guest-side)"]
    end
  end
  TG <--> SOCK <--> HARNESS
  HARNESS -- "vsock 8080 / 8642" --- VM
  HARNESS --> KC
  HARNESS -- "adds real key" --> LLM["Model provider (OpenRouter etc.)"]
  VM -- "NAT, if internet on" --> NET["Internet"]
  BOT["Optional owner-paired Bot API bot"] <-- "long poll from the Mac" --> HARNESS
```

### 2.2 MCTL PA components, with the Local Bridge variant

```mermaid
flowchart LR
  USER["Telegram user"] --> BOTAPI["Bot API webhook"]
  BOTAPI --> ING["internal/pa (ingress, taint, cards)"]
  ING --> WORKER["managed runtime worker (model, no downstream credential)"]
  WORKER -- "pa-job token" --> CONN["internal/pa/connector (executor)"]
  CONN -- "pinned tools, re-read before and after" --> MCP["user MCP servers"]
  ING --> AUD["internal/db/audit_chain.go"]
  CONN --> AUD
  DASH["internal/mcpui (MCP Apps)"] -.-> USER
  subgraph LB["Local Bridge variant"]
    DAEMON["cmd/local daemon (MTProto session on the user's machine)"]
    HUB["internal/bridge hub (websocket relay on tg.mctl.ai)"]
    DAEMON <--> HUB
  end
  HUB --> MCPSRV["MCP tools to an assistant client"]
```

The Local Bridge is a transport for MCP clients, not a PA runtime. Its own
design note records that the relay still sees every payload it routes
(`M:internal/bridge/DESIGN.md:12`).

### 2.3 Dictator turn with a confirm-gated Telegram send

```mermaid
sequenceDiagram
  participant U as User
  participant T as Telegram.app (LocalAgent)
  participant H as Dictator host
  participant V as VM (Hermes)
  U->>T: voice or text in AI Assistant chat
  T->>H: /v1/message over agent.sock
  H->>V: turn over vsock (model calls go through the host proxy)
  V->>H: Telegram action send_message (VM can ask, not decide)
  H->>T: action with the policy attached
  T-->>U: confirmation sheet (policy: confirm)
  U->>T: Allow / Don't allow (optionally "Always")
  T->>H: answer
  H->>V: result (or awaiting_approval for a deferred send)
  T->>T: audit entry (outcome only)
```

### 2.4 PA interactive turn with an approval card (ADR 0011)

```mermaid
sequenceDiagram
  participant U as Telegram user
  participant I as internal/pa ingress
  participant W as worker
  participant C as connector executor
  participant S as user MCP server
  participant A as audit chain
  U->>I: private chat message (Bot API webhook)
  I->>W: job (pa-job token, no downstream credential)
  W->>I: tool call request
  I-->>U: approval card (binding: principal, connection and revision, tool schema and description hash, args hash, 5 min)
  U->>I: Approve (single-use receipt)
  I->>C: consume receipt, re-read authority and consent at dispatch
  C->>S: MCP call (pre-dispatch re-read)
  C->>S: post-dispatch re-read: ok, fenced or outcome_unknown
  C->>A: hash-chained audit entry
  C-->>W: result (tainted if it carries foreign content)
```

Sources for 2.2 and 2.4: `M:docs/adr/0011-personal-assistant.md:1`,
`M:docs/agent-runtime/personal-assistant-threat-model.md:387` (T7 binding),
`M:internal/pa/approval/approval.go:297` (`Binding.Validate`), `:320` (`New`),
`:353` (`ConsumeRequest.Validate`), `M:internal/pa/connector/dispatch.go:86`
(`JobGate`), `M:internal/pa/connector/execute.go:47` (`Taint`),
`M:internal/db/audit_chain.go:29` (`hashAuditEntry`).

## 3. Comparative matrix

"Stronger" is relative to a PA threat the row covers, not an overall score.

| Capability | Dictator | MCTL PA / Local Bridge | Gap and trade-off |
|---|---|---|---|
| Input / voice | Dictation (`D:...DictationController.swift:853`), voice into chat (Whisper in VM, `VENDOR-DOCUMENTED`) | Text in a Bot API private chat; no voice path found in `M:internal/pa/ingress.go` (`NOT FOUND`) | PA has no voice-note ingress. Draft D1 |
| Telegram transport | The user's own MTProto session via the Mac app (`TM:...LocalAgentActionService.swift:540`) | Bot API bot (not the user's account); Local Bridge keeps an MTProto session on the user's machine (`M:internal/bridge/DESIGN.md:12`) | Different account model: Dictator acts as the user; PA acts as a bot |
| Agent runtime | Hermes in a VM (`D:AgentUpdates.swift:99`) | Managed runtime worker (`M:internal/pa`) | Not interchangeable; see 4.1 |
| Model / provider proxy | Host proxy, key injected host-side, model and token caps (`D:ProxyServer.swift:748`, `:217`) | Platform-held provider keys; user-owned keys not in PA | Dictator is a user-owned-key design. See 4.3 |
| Credential custody | Keychain, `ThisDeviceOnly` (`D:SecretStore.swift:220`); user secrets still enter the VM as env vars (`VENDOR-DOCUMENTED`) | Worker never holds a downstream credential; executor calls MCP (`M:internal/pa/connector/identity.go`) | PA is stronger for downstream credentials; Dictator differs in model-key ownership; relative security requires threat-specific evidence |
| Isolation | VM, vsock, optional no-NIC (`D:HarnessVirtualMachine.swift:180`) | Process and cluster isolation of the managed runtime; no per-user VM | VM isolation is a stronger boundary for arbitrary code; PA runs no user code |
| Network egress | Guest-side nftables for uid `hermes` (`D:EgressGuest.swift:7-21`) | HTTPS-only, host allowlist, post-DNS address check, pinned dial (`M:internal/pa/egress/egress.go:349`, `:355`, `:373`) | PA enforces on the host side of the call; Dictator's rule is guest-enforced |
| Persistence / memory | Local state, snapshots, user memory (`D:Harness+Lifecycle.swift:382`) | Server-side conversation state in Postgres; sealed connections | Local-first vs server-held |
| Reconnect | 2 s poll, boot retry, 12 h deferred confirm (`D:TelegramBot/TelegramBotConfirm.swift:44`) | Webhook plus monitor (`M:internal/pa/webhookmonitor.go`) | Comparable; no gap |
| Grants / revocation | Local per-action rules, `StateSeal`, Full Access (`D:TelegramPermissions.swift:5-35`) | Bound approvals and standing permissions bound to `authority_revision` (`M:docs/adr/0011-personal-assistant.md:69`) | PA binds to schema and args hash; Dictator keys to kind and title (`D:MacScripts.swift:385`) |
| Host OS integration | Mac scripts, Accessibility, agent-desktop (`D:...`) | None (cloud bot); Local Bridge has local files and Telegram only (`M:cmd/local/daemon.go:33`) | Out of scope for PA (T6) |
| UI surface | Native chat, Loom widgets and add-ons (`TM`, `L:`) | Bot cards; MCP Apps (`M:internal/mcpui/app.go:52`) | See 4.2 |
| Audit | Plain rotating journal (`D:Journal.swift:53`); Telegram-side outcome log (`TM:...AIAgentAuditLog.swift`) | Hash-chained audit (`M:internal/db/audit_chain.go:29`) | PA has hash chaining; the observed Dictator journal lacks it; Telegram-side audit remains partially unverified |
| Emergency stop | Lockdown (`D:LockdownPolicy.swift:4-19`) | Independent fail-closed flags rechecked at every dispatch (`M:docs/agent-runtime/personal-assistant-threat-model.md:559`) | Different shape: Dictator is user-facing and one switch; PA's are operator flags plus a principal disable |
| Multi-account isolation | Per-account gates on the Mac app (`TM:...LocalAgentAccountLifecycle.swift:10-21`) | Principal-scoped connections, jobs and cards (T4) | Comparable; not cross-tested |

## 4. Focused comparisons

### 4.1 Hermes: reusable harness or reference only

Hermes is already an MCP client of tg.mctl.ai under `core-readonly`
(`M:docs/platforms/compatibility.md:39`, #1384 closed, #1402 open). That is the
interoperable path: Hermes can sit in front of MCTL as a client without MCTL
embedding it. Using Hermes as the PA runtime would put an agent that runs
arbitrary commands (Dictator's default is no prompts, `D:docs/architecture.md`)
into a service whose model is "the worker has no downstream credential". Hermes
is MIT-licensed (section 6), so reuse is legally possible; the security model
is the blocker. Verdict: reference and client only; do not adopt as the PA runtime.

### 4.2 Loom vs A2UI vs AG-UI vs MCP Apps

This builds on the earlier research (`M:docs/reports/mcp-apps-spike.md`,
`M:docs/reports/telegram-dashboard.md:22`, which records that the real A2UI
renderer is not embedded, and `mctlhq/.github#430`). It does not restart it.

Loom rows are from `L:docs/security.md` (the security model was additionally checked at the actual gitlink; see section 11)
and `TM:docs/loom/README.md:3`. A2UI and AG-UI are from their READMEs. MCP Apps
is the repository's own implementation (`M:internal/mcpui/app.go:52`) and the
`ext-apps` README.

| Row | Loom | A2UI | AG-UI | MCP Apps / `internal/mcpui` |
|---|---|---|---|---|
| UI description model | Declarative source compiled to a binary document, SwiftUI-like (`TM:docs/loom/README.md:3`) `VENDOR-DOCUMENTED` | UI expressed as data against a component catalog (A2UI README) `VENDOR-DOCUMENTED` | Not a UI format; an event protocol between agent and app (AG-UI README) `VENDOR-DOCUMENTED` | HTML resource at a `ui://` URI (`M:internal/mcpui/app.go:52`) `VERIFIED` |
| Executable code | The README says "no executable code"; `security.md` says a VM runs bytecode with no I/O (`L:docs/security.md`, "model in one paragraph"). The two statements differ; read the second as the precise one. `VENDOR-DOCUMENTED` | Data, not code (A2UI README) `VENDOR-DOCUMENTED` | Not applicable `VENDOR-DOCUMENTED` | Sandboxed iframe with script in the host's sandbox; the dashboard's CSP allows no origin and no loaded script (`M:docs/reports/telegram-dashboard.md:22`) `VERIFIED` |
| Interactivity and events | Actions are host-chosen commands; `emit` events; async in actions (`L:docs/security.md`) `VENDOR-DOCUMENTED` | Interaction events back to the agent (A2UI README, not read in depth) `UNKNOWN` | Bi-directional typed events (README) `VENDOR-DOCUMENTED` | `postMessage` to the host (`M:docs/reports/telegram-dashboard.md:5`) `VERIFIED` |
| Streaming updates | Widgets refresh by calling back into the VM (`D:docs/architecture.md`, Widgets) `VENDOR-DOCUMENTED` | "Streaming dynamic user interfaces" (README) `VENDOR-DOCUMENTED` | Core purpose: one event stream (README) `VENDOR-DOCUMENTED` | Current MCTL dashboard polls every 15–300 s (`M:docs/reports/telegram-dashboard.md:13`) `VERIFIED`; MCP Apps protocol also supports host-to-view notifications and partial tool-input streaming (section 11) `VENDOR-DOCUMENTED` |
| Isolation and sandbox | Three trust levels; untrusted widgets get public functions only, 1 MiB source cap, compiled in a separate XPC compiler (`L:docs/security.md`, `D:Package.swift:19` names `LoomCompilerXPC`) `VENDOR-DOCUMENTED` | Strict schema and catalog as the trust boundary (README) `VENDOR-DOCUMENTED` | Transport only; isolation is the host's `VENDOR-DOCUMENTED` | Host iframe sandbox plus server-side allowlist of data sources and actions (`M:docs/reports/telegram-dashboard.md:13-20`) `VERIFIED` |
| Persistence | Per-document key-value store in the account database (`TM:docs/loom/README.md`, `import store` row) `VENDOR-DOCUMENTED` | Not in the README `UNKNOWN` | Shared state events (README) `VENDOR-DOCUMENTED` | Server-side templates in the repository; no client store `VERIFIED` |
| Cross-platform reach | Apple platforms only in the material read (CoreAnimation renderer, `TM:docs/loom/README.md:3`) `VENDOR-DOCUMENTED` | Flutter, React, SwiftUI, Compose (README) `VENDOR-DOCUMENTED` | Web, mobile, chat apps, terminal clients (README) `VENDOR-DOCUMENTED` | Any MCP Apps host; Telegram Mini App path in #1589 `VENDOR-DOCUMENTED` |
| Licensing | No LICENSE found in `TelegramMessenger/Loom` (GitHub licence API 404) `VERIFIED`; used inside GPL-2.0 `TM` | Apache-2.0 (GitHub licence detection) `VERIFIED` | MIT (GitHub licence detection) `VERIFIED` | `ext-apps` LICENSE at the pin documents MIT/Apache-2.0 transition and CC-BY-4.0 for non-spec docs; review specific files before reuse (section 11) `VERIFIED` |

Conclusion: no new renderer. The examined Loom integration renders natively in Telegram for macOS; the separate engine is public, but other host support is not established by this review. MCTL does not control the Telegram host, and no reuse licence grant was found at the pin. The dashboard's catalog-based renderer already follows the
A2UI "data not code" shape. A2UI and AG-UI stay comparison material; their
adoption would be a separate decision under #1589 and `.github#430`.

### 4.3 Local-first vs cloud runtime, and user-owned keys

- Dictator keeps the model key in the Mac Keychain and injects it on the host
  (`D:ProxyServer.swift:748`); its remote-controlled mode still runs the model
  call from the user's own Mac.
- PA runs in a managed runtime with a platform-held provider path. User-owned
  model keys are a gateway question (`.github#414`), not a PA feature today.
- The Local Bridge moves the MTProto session local, but the relay sees
  every payload (`M:internal/bridge/DESIGN.md:12`), so it is not equivalent to
  Dictator's "nothing leaves the Mac except the model call" claim
  (`VENDOR-DOCUMENTED`, `D:README.md`).

### 4.4 VM isolation

A VM adds a boundary that the Local Bridge daemon does not have: the Bridge
daemon is a trusted process holding the user's session, with no model or
arbitrary code in it. A VM matters only when untrusted code or an
agent with a shell runs next to the session. PA has no such component; the case
for a VM arises only if MCTL ever runs an agent shell locally (see section 8).

### 4.5 Existing MCTL directions

Each was found with `gh search issues` on 2026-12-03 and confirmed with
`gh issue view` (state in brackets).

| Direction | Existing epic or issue | Relevance to Dictator |
|---|---|---|
| Agent security | `mctlhq/.github#417` epic (open), `mctlhq/mctl-api#1191` runtime policy enforcement (open), `mctlhq/mctl-api#1192` (open) | Policy and posture; Lockdown, taint and guest egress map here |
| Harness engineering | `mctlhq/mctl-agents#1156` harness architecture gap analysis (open) | Dictator is a harness; its pieces (journal, recipes, tool learning) are comparison inputs |
| Session lifecycle | `mctlhq/mctl-agents#1035` (open) | VM snapshots and boot recovery (`D:Harness+Lifecycle.swift:382`) |
| Execution isolation and credential proxy | `mctlhq/mctl-agents#869` credential-separated Bash (open), `mctlhq/mctl-claude-remote#59` broker credentials (open), `mctlhq/mctl-agents#852` (closed) | Host-side key injection and guest egress are the closest analogues |
| Multi-provider AI gateway | `mctlhq/.github#414` epic (open) | User-owned keys and model allowlist/caps (`D:ProxyServer.swift:217`) |
| PA, connectors, automation, dashboards | #1312 (closed), #1048, #1028, #1320, #1395, #1398, #1506, #1589 (open) | See section 7 |

A search for "agent session lifecycle" returned nothing with that exact wording;
`#1035` is the nearest match. No issue was found for a local desktop VM runtime
(searched "execution sandbox", "sandbox isolation", "agent sandbox").

## 5. Threat-model cross-walk (T1 to T14)

Dictator evidence class: `code-enforced`, `UI/doc only`, `absent`, `UNKNOWN`.
Titles follow `M:docs/agent-runtime/personal-assistant-threat-model.md` (T1 at
`:109`, T7 at `:387`, T11 at `:559`, T12 at `:579`). Dictator is not built for
that threat model, so "absent" means "no counterpart found", not "a defect".

| Threat | Class | Dictator evidence | Note |
|---|---|---|---|
| T1 account-linking misbinding | code-enforced (bot pairing), UI/doc (Mac pairing) | One-use pairing code, owner fixed on first pair: `D:TelegramBot/TelegramBotRules.swift:205`; signed-peer checks `D:ClientPeer.swift:89-92` | Different problem: Dictator pairs one owner to one Mac |
| T2 connection state, scope, revocation | code-enforced (partly) | Policy `version` rule `D:TelegramPermissions.swift:35`; account removal revokes the gate `TM:...LocalAgentAccountLifecycle.swift:21` | No `authority_revision` equivalent found |
| T3 credential theft | code-enforced for the model key, UI/doc for others | Host-side injection `D:ProxyServer.swift:748`; redaction `:715`; Keychain `D:SecretStore.swift:220`. Other user secrets enter the VM as env vars (`VENDOR-DOCUMENTED`) | Different custody model; user ownership alone does not demonstrate stronger security |
| T4 ingress and cross-user | code-enforced | Only the paired private chat is heard `D:TelegramBot/TelegramBotRules.swift:205`; groups and other bots ignored (`VENDOR-DOCUMENTED`) | Close to PA ingress rules |
| T5 prompt injection and taint | code-enforced | `D:InjectionGuard.swift:431`, `:447` | Closest analogue; its model (per-session windows) differs from PA's conversation taint |
| T6 physical-world actions | UI/doc only | Mac scripts are allow/ask/never with fixed scripts (`D:MacScripts.swift:385`); no device bridge found | Not comparable |
| T7 approvals, standing permissions | code-enforced but weaker binding; see below | Remembered "Always" keyed by script and subject-or-title (`D:MacScripts.swift:385`, `D:RememberedAnswers.swift:41`); Full Access (`D:TelegramPermissions.swift:35`); remote kinds `D:TelegramBot/TelegramBotConfirm.swift:47`. No schema or args hash binding found in the files read | See "T7 detail" |
| T8 tool surface, scopes | UI/doc only | Tool catalog is `telegram-tools.json` (not read) `UNKNOWN`; Lockdown tool allowlist `D:LockdownPolicy.swift:5-8` | |
| T9 egress, SSRF | code-enforced but guest-side | `D:EgressGuest.swift:7-21` | Guest-enforced; binds uid `hermes` only |
| T10 resource, cost | code-enforced | Daily request limit `D:Harness+Controls.swift:18`; `max_tokens` cap `D:ProxyServer.swift:217`; `maxMessages` `D:TelegramPermissions.swift:13` | |
| T11 kill switches | code-enforced | Lockdown `D:LockdownPolicy.swift:4-19`, `D:Harness+Lockdown.swift:6` | User-facing; PA's are fail-closed operator flags rechecked per dispatch |
| T12 audit | code-enforced but not chained | Plain rotating journal `D:Journal.swift:53`, `:41`; outcome-only action log `TM:...AIAgentAuditLog.swift:2-8` | The observed journal is not hash-chained and replaces its previous file on rotation; other Telegram-side audit properties remain UNKNOWN |
| T13 consent and model provider | UI/doc only | User chooses provider and key in Settings; no consent record found | |
| T14 output exfiltration | UNKNOWN | Markdown formatting of outbound bot text is in `D:TelegramBot/TelegramBotFormat.swift` (not read) | |

Items the issue asked to be explicit about:

- Guest-side egress: control is code, but it is enforced inside the guest for
  one uid (T9).
- Non-chained journal: confirmed (T12).
- Remembered "Always": code-enforced mechanism with a coarse key (script plus
  subject or title); it is applied before any card is shown, and it is set aside
  under Lockdown (`D:docs/architecture.md`, `VENDOR-DOCUMENTED`).
- Full Access: opt-in, off by default, honoured only for version 2 files; still
  asks for deletes, edits, blocks and the like (`D:TelegramPermissions.swift:143`).
- Host-side key injection: code-enforced (T3).
- Emergency stop: code-enforced, user-facing (T11).
- Cross-account isolation: per-account gate objects in the Mac app
  (`TM:...LocalAgentAccountLifecycle.swift:10`); the harness side serves a single
  paired Telegram process, so cross-account behaviour inside the harness was not traced. `UNKNOWN`.

T7 detail. PA's standing permission is also a form of "remember": a tool marked
`lowerable` can run without a card under it (`M:docs/adr/0011-personal-assistant.md:110`),
but it binds to `authority_revision` and cancels on revocation
(`:69`, `:91`), and disclosure-class tools are never lowerable (`:111`). The
difference is the binding key, not the existence of the feature. So "reject
Always" in the earlier proposal text was too blunt: what to reject is a
title-keyed answer.

## 6. Licensing and dependencies

| Item | Status | Source | Reuse verdict |
|---|---|---|---|
| Dictator repository root | No LICENSE file at the pin (`git ls-files` shows only `App/Licenses/hex-LICENSE`) `VERIFIED` | `D:` tree at `93f3e81` | No licence granted: reference only, no copying |
| `App/Licenses/hex-LICENSE` | MIT, "Copyright (c) 2026 Christopher Langton" `VERIFIED` | `D:App/Licenses/hex-LICENSE:1-3` | Covers its own dependency only; does not cover the rest |
| `third-party/agent-desktop` | Apache-2.0 by GitHub licence detection on `vercel-labs/agent-desktop` (`LICENSE`); declared Apache-2.0 in `D:docs/architecture.md` | `D:.gitmodules:1-3` | Usable under Apache-2.0 independent of Dictator, if ever needed; not needed now |
| Hermes Agent | MIT, file `LICENSE` at `NousResearch/hermes-agent` (release `v0.23.6`) `VERIFIED` by GitHub licence detection | `H:LICENSE` | Legally reusable; rejected on security grounds (4.1) |
| `telegram-macos` | GPL-2.0 `VERIFIED` | `TM:LICENSE:1` | GPL-2.0 obligations depend on the manner of reuse/distribution; no reuse without license review |
| `TelegramMessenger/Loom` | No LICENSE found (GitHub licence API 404 at read time); the repository is public `VERIFIED` | repository listing: `.gitignore Devkit Package.swift README.md Sources Tests docs scripts` | No grant found: do not reuse |
| Non-public parts | None found: all `packages/*` named in `D:Package.swift:14-19` exist in `TM` | `TM` tree | Nothing is `not public` at the pin |

Verdict: no code, prompt or asset reuse from Dictator, `TM` or Loom. Reading and
citing is the only use. A licence is not legal advice; the owner may want counsel
before any future reuse.

## 7. Prioritized gap matrix

Cost: S, M, L. Decision: adopt, experiment, defer, reject. "Issue" is an existing
issue where one applies.

| # | Gap | Priority | Issue | Testable proposal | Cost | Decision |
|---|---|---|---|---|---|---|
| G1 | PA has no voice-note ingress | P2 | new: no issue covers Bot API voice notes into PA (#1395 is a hardware desk client). Draft D1 | A PA turn from a voice note, transcript treated as untrusted and tainted; eval shows no write without a card | M | experiment |
| G2 | User-owned model key via a host-side broker | P3 | `.github#414` | Spike inside the gateway epic: a Local Bridge account supplies its own key and the broker injects it; key never in a worker env | M | defer |
| G3 | Telegram-local AI chat surface | P3 | #1028 | No PA change; keep as input to #1028's transport comparison | S | defer |
| G4 | Automations and background tasks (Dictator has timers, hooks, automations: `D:LockdownPolicy.swift:12`) | P2 | #1398 | Compare Dictator's automation list against #1398's governed-automation design; each automation needs a bound approval | S | experiment |
| G5 | Dashboards via MCP Apps, not Loom | P2 | #1589 | Keep `internal/mcpui`; add nothing for Loom | S | adopt (no new renderer) |
| G6 | User-facing one-switch lockdown | P2 | `.github#417` | Acceptance test: from a single user or operator action, in-flight approvals, standing permissions and queued jobs are refused at the next dispatch (extends S1-F4, S2-F3) | S | experiment |
| G7 | Title-keyed "Always" answers | P1 | #1320, #1506 | Adversarial eval: an approval or standing permission is never satisfied by tool name or title alone; must match schema and args hash | S | reject the mechanism, adopt as eval |
| G8 | Hermes as the PA runtime | P3 | `mctl-agents#1156` | None; Hermes stays an MCP client (#1402) | S | reject |
| G9 | Prompt-injection regression corpus including Dictator's taint windows | P1 | #1506 | Add Dictator-style delayed-injection cases (tainted read, then a write after a time gap) to the PyRIT adapter | M | adopt |
| G10 | Approval binding parity | P1 | #1320 | Already binds schema, args and expiry (`M:internal/pa/approval/approval.go:297`); no action beyond Phase 2 tests | S | adopt (no change) |
| G11 | Tamper-evident audit (Dictator's is not) | P3 | none needed | None: PA already chains (`M:internal/db/audit_chain.go:29`) | S | n/a, MCTL stronger |
| G12 | Guest or host egress for any future local runtime | P2 | `mctl-agents#869`, `mctl-claude-remote#59` | If a local runtime is ever built, enforce egress on the host side, not in the guest | M | defer |
| G13 | Local desktop VM execution | P3 | none found | See section 8 | L | defer (no separate spike now) |

## 8. Local desktop execution spike verdict

Verdict: no, a separate local desktop execution spike is not justified now.

Reasons:

1. No demand evidence found in the issues searched (no issue asks for a local VM
   runtime), and PA is a Bot API bot with no local component.
2. The residual risks the Local Bridge already carries (the relay sees every
   payload, `M:internal/bridge/DESIGN.md:12`) would be inherited by anything built
   on it; a VM would not remove them.
3. What a VM adds over the `cmd/local` daemon is isolation for an agent that runs
   code. MCTL has no such local agent. Without one, a VM adds cost and an Apple-only
   dependency (`D:HarnessVirtualMachine.swift:4`, Virtualization.framework).
4. The licence situation (section 6) means nothing can be borrowed.

Revisit if: the owner decides a local agent with a shell is wanted. Then the
closest existing work is `mctl-agents#869` and `mctl-claude-remote#59`, and the
design rule from G12 applies (host-side egress and key injection).

## 9. Draft follow-up issues (not filed)

Only gaps that no existing issue covers. Owner GO is required before filing.

### D1. spike(pa): voice-note ingress for the Personal Assistant

- Goal: decide whether PA accepts Bot API voice notes, and how the transcript is
  treated.
- Acceptance: a written design that (a) says where transcription runs and who sees
  the audio, (b) treats the transcript as untrusted user input subject to the
  conversation taint rules (T5), (c) shows the data flow in the threat model's
  terms (T13), (d) states how it differs from #1395 (hardware client).
- Gap row: G1.
- Owner-GO gate: the owner approves any audio or provider data flow before
  implementation, because it changes what leaves the platform.

No other draft is warranted: every other gap maps to an existing issue. Recheck D1 against #1586 and #1548 before filing (section 11).

## 10. Reviewer checklist

- Loom matrix has eight rows and four columns, each cell labelled (section 4.2).
- The Telegram macOS repository search is recorded with commit and date (0.4).
- No fenced block holds Swift, Python or shell; the only fenced blocks are Mermaid.
- No real Telegram ids, handles or phone numbers appear. The pairing
  references name no person.
- The final head SHA of the PR carries an independent review recorded against
  that exact SHA (to be recorded in the PR by the reviewer; not claimed here).

## 11. Technical review addendum (2026-12-03)

Reviewed the initial report head `feed0b293f97b2c062f7677ac4a055c3ad0db5fb` against the following primary sources, without executing any upstream code. This is a targeted technical review, not a full verification of every citation or a formal independent gate receipt. The amended head still requires independent review.

- [Telegram macOS Loom integration](https://github.com/TelegramMessenger/telegram-macos/blob/c364d063a568929a6ad1506c602b9a1d8dbbea6d/docs/loom/README.md) and [gitmodules](https://github.com/TelegramMessenger/telegram-macos/blob/c364d063a568929a6ad1506c602b9a1d8dbbea6d/.gitmodules) confirm the public engine submodule and native rendering path. The engine is a distinct project; do not claim that its use is restricted to Telegram for macOS.
- [Loom security model at the actual gitlink](https://github.com/TelegramMessenger/Loom/blob/6dee64f426d097f57451f97ee3c2c976be707d47/docs/security.md) confirms the documented source-only trust boundary, three trust levels, compile/load checks, VM work budgets, per-instance grants and cancellation on revocation. This is vendor documentation, not a verified security audit. The host implementations and the trusted compiler remain part of the trusted computing base. A root LICENSE lookup at this pin returned 404; no reuse permission established.
- [MCP Apps specification at the report's pin](https://github.com/modelcontextprotocol/ext-apps/blob/87bcdc8cb626/specification/2026-01-26/apps.mdx) includes host-to-view notifications and partial tool inputs for streaming. The 15–300s poll in MCTL's dashboard is an implementation choice, not a protocol limitation. Compare protocols separately from current MCTL implementation.
- [ext-apps LICENSE](https://github.com/modelcontextprotocol/ext-apps/blob/87bcdc8cb626/LICENSE) documents an MIT-to-Apache-2.0 licensing transition and CC-BY-4.0 for non-specification documentation; evaluate the specific contribution and file before reuse. GitHub NOASSERTION alone is not evidence that a license is unavailable.
- [Dictator ProxyServer.swift](https://github.com/TelegramMessenger/Dictator/blob/93f3e818f3b0a1e7406341e925f794285b462f79/Sources/HarnessCore/ProxyServer.swift#L748) confirms host-side provider header injection; [EgressGuest.swift](https://github.com/TelegramMessenger/Dictator/blob/93f3e818f3b0a1e7406341e925f794285b462f79/Sources/HarnessCore/EgressGuest.swift#L7-L21) confirms the guest UID-scoped rules. Neither establishes end-to-end isolation under a compromised guest. User ownership of keys is a custody/UX distinction, not by itself stronger security.
- [Dictator Journal.swift](https://github.com/TelegramMessenger/Dictator/blob/93f3e818f3b0a1e7406341e925f794285b462f79/Sources/HarnessCore/Journal.swift) confirms append/rotation without a hash chain in that component; do not generalize to the unread Telegram-side audit implementation.
- [MCTL approval binding](https://github.com/mctlhq/mctl-telegram/blob/2761b00af5ea3b2d30c99c83fc4c15c7964e6238/internal/pa/approval/approval.go#L297) is the relevant comparison point; existing revocation, freshness and argument binding gates must not be weakened.

Recommended disposition: keep the existing UI architecture (no Loom adoption or code reuse), treat Loom's documented trust tiers, scoped grants, revocation and bounded computation as reference for tests only. Map delayed prompt-injection regression cases and title-keyed approval negatives to #1506/#1320; one-switch lockdown to mctlhq/.github#417; governed automations to #1398; UI safeguards to #1589. These are proposed backlog additions only, not authorizations. Recheck overlaps of voice-note ingress with #1586 (media/voice ingress gap) and #1548 (voice-message transcription) before filing D1. No new runtime or desktop VM. Other report citations have not been independently revalidated. Open review of the new exact head before merge; no author merge.

