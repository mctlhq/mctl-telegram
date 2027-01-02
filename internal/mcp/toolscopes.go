package mcp

import (
	"context"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/mctlhq/mctl-telegram/internal/auth"
)

// toolScopes is the access contract of the tool surface: for every tool, the
// scopes of which an identity must hold at least one to see the tool in
// tools/list AND to call it. An empty, non-nil list means "any authenticated
// identity". A tool missing from this map is visible to nobody and callable
// by nobody, so a newly added tool fails closed until it is classified here;
// TestToolScopes_CoverEveryRegisteredTool turns that into a test failure
// rather than a silently hidden tool.
//
// It is enforced through mcpserver.WithToolFilter, which mcp-go applies on
// tools/list and again on tools/call before any handler runs. Before this
// existed, discovery was global: a read-only token was shown the admin and
// broadcast tools, and tools whose handler routed a missing scope through
// the send gate (send_message, edit_message, delete_messages,
// forward_messages, set_reaction) answered a successful dry-run preview
// instead of a refusal.
//
// The handlers keep their own requireScope checks. This table is the outer
// boundary, not a replacement for them.
var toolScopes = map[string][]string{
	// Reads.
	"telegram_dashboard":        {"telegram:dialogs:read"},
	"list_dialogs":              {"telegram:dialogs:read"},
	"list_dashboard_templates":  {"telegram:dialogs:read"},
	"get_dashboard_template":    {"telegram:dialogs:read"},
	"save_dashboard_template":   {"telegram:dialogs:read"},
	"delete_dashboard_template": {"telegram:dialogs:read"},
	"list_folders":              {"telegram:dialogs:read"},
	"list_topics":               {"telegram:messages:read"},
	"get_unread_messages":       {"telegram:messages:read"},
	"get_message_context":       {"telegram:messages:read"},
	"get_messages":              {"telegram:messages:read"},
	"get_message_reactions":     {"telegram:messages:read"},
	"list_pinned_messages":      {"telegram:messages:read"},
	"search_messages":           {"telegram:messages:read"},
	"prepare_get_media":         {"telegram:messages:read"},
	"get_media":                 {"telegram:messages:read"},

	// Writes to Telegram. prepare_send_message issues the confirmation a
	// send consumes, so it is offered only to an identity that could send.
	"prepare_send_message":     {"telegram:messages:send"},
	"prepare_dashboard_action": {"telegram:messages:send"},
	"send_message":             {"telegram:messages:send"},
	"send_media":               {"telegram:messages:send"},
	"edit_message":             {"telegram:messages:send"},
	"delete_messages":          {"telegram:messages:send"},
	"forward_messages":         {"telegram:messages:send"},
	"set_dialog_state":         {"telegram:messages:send"},
	"set_reaction":             {"telegram:messages:send"},
	// save_draft delivers nothing, but it writes to the account, so it
	// needs the send scope; it does not need send_enabled (#1175).
	"save_draft": {"telegram:messages:send"},
	// mark_read shows the other side a read receipt: a write like a send.
	"mark_read":   {"telegram:messages:send"},
	"pin_message": {"telegram:messages:pin"},
	// core-reply only (toolprofile.ProfileOnly). draft_reply sends nothing
	// but issues the confirmation send_reply consumes, so like
	// prepare_send_message it needs the send scope.
	"draft_reply": {"telegram:messages:send"},
	"send_reply":  {"telegram:messages:send"},

	// The caller's own state. Every credential may inspect itself.
	"get_my_identity":    {},
	"get_my_audit_log":   {},
	"get_my_send_status": {},
	// The installable catalog and the caller's own assistant reference;
	// never install values or notes (#1021).
	"list_assistants": {},

	// The caller's own account, changed. All require account:manage.
	//
	// Who grants it: oauth.ResolveScopes (admin and client tiers), every
	// default group of sharedhmac (whose deployments have no manage page, so
	// this is the owner's only self-service way out there), and the local-dev
	// provider.
	//
	// Who never holds it: worker and device credentials (their allowlists
	// in internal/oauth/scopes.go and internal/workertoken exclude it). So a
	// read-only credential cannot grant itself send consent, revoke its
	// owner's devices, or end the session it was issued against. The HTTP
	// twins hold the same line (internal/web.canManageAccount): /api/account
	// disconnect, delete and GET/PUT notifications, and the manage page's
	// send toggle. The manage page's notification form also lets the
	// browser sign-in token turn notifications off, never on, so an owner
	// whose sign-in resolves to no scopes can still withdraw consent.
	//
	// disconnect and delete were open to any authenticated credential by the
	// 2026-09-12 decision (mctlhq/.github#35). Revised 2026-10-20: a read-only
	// worker token or a device token could end the session it was issued
	// against, so a read-only connection was not read-only. The owner keeps
	// disconnect through the manage page, whose disconnect alone also
	// accepts the browser sign-in token
	// (internal/web.canDisconnectFromManagePage); the /api/account endpoints
	// and these tools take no such exception, so a delete always needs
	// account:manage.
	"disconnect_telegram_account":     {"account:manage"},
	"delete_telegram_account":         {"account:manage"},
	"get_my_notification_preferences": {"account:manage"},
	"set_my_notification_preferences": {"account:manage"},
	"set_send_consent":                {"account:manage"},
	"revoke_local_bridge_device":      {"account:manage"},
	// The caller's own assistant install (#1021).
	"install_assistant": {"account:manage"},
	"update_install":    {"account:manage"},
	// The caller's own private assistant forks (#1043).
	"fork_assistant": {"account:manage"},
	"update_fork":    {"account:manage"},
	"delete_fork":    {"account:manage"},

	// Operator lookups: the lookup tier's admin:users:read is accepted here
	// and nowhere else (see requireAnyScope).
	"list_telegram_identities":    {"admin:users", "admin:users:read"},
	"get_user_audit_log":          {"admin:users", "admin:users:read"},
	"get_acquisition_report":      {"admin:users", "admin:users:read"},
	"get_connect_audience_report": {"admin:users", "admin:users:read"},
	"get_pa_principal_status":     {"admin:users", "admin:users:read"},

	// Operator writes.
	"set_telegram_access":       {"admin:users"},
	"set_pa_principal_disabled": {"admin:users"},
	"set_account_send":          {"admin:users"},
	"set_account_mode":          {"admin:users"},
	"provision_local_account":   {"admin:users"},
	"revoke_telegram_session":   {"admin:users"},
	"revoke_worker_token":       {"admin:users"},
	"mint_worker_token":         {"admin:users"},

	// Broadcast operators.
	"prepare_broadcast": {BroadcastScope},
	"list_broadcasts":   {BroadcastScope},
	"get_broadcast":     {BroadcastScope},
	"cancel_broadcast":  {BroadcastScope},
}

// toolAllowed reports whether id may see and call the named tool: its scopes
// allow it AND its tool profile, if the credential carries one, lists it
// (profiles.go). A profile can only remove tools from what the scopes allow.
func toolAllowed(id *auth.Identity, name string) bool {
	return scopeAllows(id, name) && profileAllows(id, name)
}

// scopeAllows is the scope half of toolAllowed. A nil identity is allowed
// nothing: every handler refuses an anonymous caller anyway, so listing
// tools to one would advertise a surface it cannot use.
func scopeAllows(id *auth.Identity, name string) bool {
	if id == nil {
		return false
	}
	scopes, ok := toolScopes[name]
	if !ok {
		return false
	}
	if len(scopes) == 0 {
		return true
	}
	for _, sc := range scopes {
		if id.HasScope(sc) {
			return true
		}
	}
	return false
}

// scopeToolFilter is the mcpserver.ToolFilterFunc that applies toolScopes and
// the caller's tool profile to the identity auth.Middleware put in ctx. A
// profiled caller is shown each remaining tool with the profile's argument
// rules applied to its schema; mcp-go runs the same filter on tools/call,
// where only the name matters.
func scopeToolFilter(ctx context.Context, tools []mcplib.Tool) []mcplib.Tool {
	id := auth.From(ctx)
	if catalogueOnly(id) {
		// Listing only; catalogueCallGuard refuses every call.
		return catalogueTools(tools)
	}
	p, restricted, _ := profileOf(id)
	out := make([]mcplib.Tool, 0, len(tools))
	for _, t := range tools {
		if !toolAllowed(id, t.Name) {
			continue
		}
		if restricted {
			t = applyProfileSchema(t, p.Name, p.Tools[t.Name])
		}
		out = append(out, t)
	}
	return out
}
