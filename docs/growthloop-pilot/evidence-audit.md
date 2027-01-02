# Evidence audit (read-only), 2026-12-13

Scope: mctlhq/.github#435 amendment of 2026-12-13, with #349, #315, #433, #434, #427, #406.
Method: public sources only (anonymous GET, repository clones, issue reads). No production
query, no authenticated MCP call, no Telegram account, no gitops access, no model API spend.

## Evidence pins

| Item | Pin | Result |
| --- | --- | --- |
| mctl-telegram default branch | `6577e14a27f72fb79644b1b3b0d98bfa015001f2` (2026-12-13T20:20+01:00) | cloned and read |
| `docs/platforms/compatibility.md` | blob `bef9a84ad9a2fb558391872c04fbf79a26941016` | matches the blob named in #435 |
| `internal/db/acquisition.go` | blob `09e8187fa762a5d624c7039d6a89cf8fb9bfc240` | matches #433 |
| `internal/db/public_stats.go` | blob `4401ab54166eeb45a03641f4695556d94f3e5e4a` | matches #433 |
| DevLoop proposal `.status.yaml` | blob `22510db15452693dc8c35ad7f4c440936f9261be`, `status: proposed` | matches #435; read-only fetch of requirements/design/tasks |
| mctl-web default branch | `5f20ef12bcf326fd20478514575c02068fb6e847` | cloned; no blog or article path found |
| Live tg.mctl.ai (2026-12-13 20:40Z) | `/`, `/platforms`, `/privacy` 200; `/healthz` ok; `/mcp` 401; OAuth discovery 200 | see below |

## Findings

**Code** `[CODE]`
- Read tools are annotated read-only; send tools need `telegram:messages:send` and, for a real send,
  per-account `send_enabled`, otherwise `send_message` returns a dry-run preview.
- A new account starts read-only (send checkbox unchecked); `set_send_consent` can only turn sending off.
- Hidden chats are one account-wide blocklist (owner decision 2026-11-07 in #1152, closed). This is
  not a per-client control; articles say so.
- Local Bridge is beta; the relay still sees payloads; seven tools return errors in that mode.
- A scoped OAuth request yields the intersection of entitlement and request; an unscoped request
  yields the full entitled set. Article A therefore tells readers to prefer clients that request read scopes.

**Live public endpoints** `[LIVE]`
- Authorization-server metadata advertises scopes `telegram:dialogs:read`, `telegram:messages:read`,
  `telegram:messages:send`, `telegram:messages:pin`, `account:manage`, PKCE `S256`, and
  `client_id_metadata_document_supported: true`.
- The privacy page states: Umami (self-hosted) on public content pages; optional self-reported source;
  the `mctl_acq` cookie is no longer set. This agrees with #433.

**Canonical content** `[CODE]`
- tg.mctl.ai pages are Go-embedded HTML/Markdown in `internal/web` (`docs`, `platforms`, `security`,
  `privacy`, `local-bridge`, `productupdates`). There is no blog path. mctl-web (Nuxt) has no blog either.
- Consequence: enrich `/docs`, `/platforms`, `/security` and the Local Bridge docs rather than create a
  competing blog. Owner decision D5.

**DevLoop proposal** (requirements/design/tasks, 2026-11-28)
- Still `proposed`; not stale on gate logic, but stale on scope: it assumed source trees were
  unobservable and delivers outlines only. See `proposal-update.md`.

## Gaps (all recorded as UNKNOWN, none as zero)

1. **Deployed version unknown.** `/version` is 404 and gitops/ArgoCD were not read (out of limits). Whether
   production equals commit `6577e14` is UNKNOWN. Live checks are limited to public endpoints.
2. **No authenticated test.** Article A read behavior, the consent screen for external clients, and the
   `tools/list` of the production catalog were not exercised. Claims are qualified accordingly.
3. **Host menus** for Claude and ChatGPT come from the README and were not re-verified.
4. **Meaningful-action definition missing (#433).** `publicToolFilter` counts every `status='ok'` call except
   `connect*`, `local_bridge*`, `POST *`, `pa:*`. That includes self-inspection tools (for example
   `get_my_identity`), listing tools and operator tools, so it is not a "first meaningful permitted action".
   `acquisition.go` counts success any time after signup plus 2+ UTC call days: not 24h activation, not D7 retention.
5. **Contradictory matrix claim.** The compatibility matrix and README say Grok "works" without separating
   Grok Chat from Grok Bot; #650 records Grok Bot with no UI card and Grok Chat web with a render.
   Article B separates them; the matrix itself needs a reconcile PR under #784/#650 (not done here).
6. **Demand evidence unverified.** The Reddit thread and the competitor pages (mcp-telegram.com, telemcp,
   reduck.ai) were not re-fetched in this pass; #315 owns that. No demand, volume or willingness-to-pay claim is made.
7. **No human baselines** (acceptance item 2): comparison is `INCONCLUSIVE (baseline not supplied)`.
8. **Cost and reviewer minutes** are not measured; this run used the owner's existing subscriptions.
   No API credits were spent. No per-article figure is claimed.
9. **#435 template precondition** (title prefix, `Source:` line, labels) from the proposal tasks is unresolved.
10. **Push access.** The lab App has no write access to `mctlhq/.github`, and `mctl-gitops` is out of limits, so
    this review-only PR lives in mctl-telegram under `docs/growthloop-pilot/` (not embedded in any served page).
