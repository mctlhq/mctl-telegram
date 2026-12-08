package mcp

import (
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// TestToolAnnotations is a regression guard: it asserts that every MCP tool
// carries explicit readOnly/destructive/openWorld annotation hints so no tool
// silently ships the mcp-go defaults (readOnly=false, destructive=true,
// openWorld=true).
func TestToolAnnotations(t *testing.T) {
	s := &Server{}

	cases := []struct {
		name                             string
		tool                             mcplib.Tool
		readOnly, destructive, openWorld bool
	}{
		{"list_dialogs", first(s.toolListDialogs()), true, false, true},
		{"list_folders", first(s.toolListFolders()), true, false, true},
		{"list_topics", first(s.toolListTopics()), true, false, true},
		{"get_unread_messages", first(s.toolGetUnreadMessages()), true, false, true},
		{"get_message_context", first(s.toolGetMessageContext()), true, false, true},
		{"get_messages", first(s.toolGetMessages()), true, false, true},
		{"get_message_reactions", first(s.toolGetMessageReactions()), true, false, true},
		{"list_pinned_messages", first(s.toolListPinnedMessages()), true, false, true},
		{"prepare_pin_message", first(s.toolPreparePinMessage()), false, false, false},
		{"prepare_send_message", first(s.toolPrepareSendMessage()), false, false, false},
		{"telegram_dashboard", first(s.toolTelegramDashboard()), true, false, true},
		{"list_dashboard_templates", first(s.toolListDashboardTemplates()), true, false, false},
		{"get_dashboard_template", first(s.toolGetDashboardTemplate()), true, false, false},
		{"save_dashboard_template", first(s.toolSaveDashboardTemplate()), false, false, false},
		{"delete_dashboard_template", first(s.toolDeleteDashboardTemplate()), false, true, false},
		{"prepare_dashboard_action", first(s.toolPrepareDashboardAction()), false, false, false},
		{"prepare_get_media", first(s.toolPrepareGetMedia()), true, false, true},
		{"get_media", first(s.toolGetMedia()), true, false, true},
		{"list_telegram_identities", first(s.toolListIdentities()), true, false, false},
		{"get_user_audit_log", first(s.toolGetUserAuditLog()), true, false, false},
		{"get_acquisition_report", first(s.toolGetAcquisitionReport()), true, false, false},
		{"get_connect_audience_report", first(s.toolGetConnectAudienceReport()), true, false, false},
		{"prepare_broadcast", first(s.toolPrepareBroadcast()), false, false, false},
		{"list_broadcasts", first(s.toolListBroadcasts()), true, false, false},
		{"get_broadcast", first(s.toolGetBroadcast()), true, false, false},
		{"cancel_broadcast", first(s.toolCancelBroadcast()), false, true, false},
		{"get_my_audit_log", first(s.toolGetMyAuditLog()), true, false, false},
		{"get_my_send_status", first(s.toolGetMySendStatus()), true, false, false},
		{"get_my_identity", first(s.toolGetMyIdentity()), true, false, false},
		{"disconnect_telegram_account", first(s.toolDisconnectAccount()), false, true, false},
		{"delete_telegram_account", first(s.toolDeleteAccount()), false, true, false},
		{"revoke_telegram_session", first(s.toolRevokeSession()), false, true, false},
		{"revoke_worker_token", first(s.toolRevokeWorkerToken()), false, true, false},
		{"mint_worker_token", first(s.toolMintWorkerToken()), false, true, false},
		{"set_telegram_access", first(s.toolSetAccess()), false, true, false},
		{"set_pa_principal_disabled", first(s.toolSetPAPrincipalDisabled()), false, true, false},
		{"get_pa_principal_status", first(s.toolGetPAPrincipalStatus()), true, false, false},
		{"set_account_send", first(s.toolSetAccountSend()), false, true, false},
		{"set_send_consent", first(s.toolSetSendConsent()), false, true, false},
		{"revoke_local_bridge_device", first(s.toolRevokeLocalBridgeDevice()), false, true, false},
		{"set_account_mode", first(s.toolSetAccountMode()), false, true, false},
		{"provision_local_account", first(s.toolProvisionLocalAccount()), false, true, false},
		{"send_message", first(s.toolSendMessage()), false, true, true},
		{"send_media", first(s.toolSendMedia()), false, true, true},
		{"draft_reply", first(s.toolDraftReply()), true, false, true},
		{"send_reply", first(s.toolSendReply()), false, true, true},
		{"pin_message", first(s.toolPinMessage()), false, true, true},
		{"edit_message", first(s.toolEditMessage()), false, true, true},
		{"delete_messages", first(s.toolDeleteMessages()), false, true, true},
		{"forward_messages", first(s.toolForwardMessages()), false, true, true},
		{"search_messages", first(s.toolSearchMessages()), true, false, true},
		{"set_reaction", first(s.toolSetReaction()), false, true, true},
		{"save_draft", first(s.toolSaveDraft()), false, true, true},
		{"set_dialog_state", first(s.toolSetDialogState()), false, true, true},
		{"mark_read", first(s.toolMarkRead()), false, true, true},
		{"get_my_notification_preferences", first(s.toolGetMyNotificationPreferences()), true, false, false},
		{"set_my_notification_preferences", first(s.toolSetMyNotificationPreferences()), false, true, false},
		{"list_assistants", first(s.toolListAssistants()), true, false, false},
		{"install_assistant", first(s.toolInstallAssistant()), false, true, false},
		{"update_install", first(s.toolUpdateInstall()), false, true, false},
		{"fork_assistant", first(s.toolForkAssistant()), false, false, false},
		{"update_fork", first(s.toolUpdateFork()), false, false, false},
		{"delete_fork", first(s.toolDeleteFork()), false, true, false},
	}

	// Every registered tool must have a row here: a tool without one would
	// ship whatever hints it happens to carry, unreviewed.
	covered := map[string]bool{}
	for _, c := range cases {
		covered[c.name] = true
		if c.tool.Name != c.name {
			t.Errorf("case %q builds tool %q", c.name, c.tool.Name)
		}
	}
	for name := range fullSurfaceServer(&Server{}).ListTools() {
		if !covered[name] {
			t.Errorf("%s is registered but has no annotation case", name)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := c.tool.Annotations
			assertHint(t, c.name, "readOnly", a.ReadOnlyHint, c.readOnly)
			assertHint(t, c.name, "destructive", a.DestructiveHint, c.destructive)
			assertHint(t, c.name, "openWorld", a.OpenWorldHint, c.openWorld)
		})
	}
}

// TestToolFilter verifies that toolPassesFilter respects the "read-only" mode.
func TestToolFilter(t *testing.T) {
	s := &Server{}
	trueVal := true
	falseVal := false

	readOnlyTool := mcplib.Tool{Annotations: mcplib.ToolAnnotation{ReadOnlyHint: &trueVal}}
	writeTool := mcplib.Tool{Annotations: mcplib.ToolAnnotation{ReadOnlyHint: &falseVal}}
	noHintTool := mcplib.Tool{}

	cases := []struct {
		tool   mcplib.Tool
		filter string
		want   bool
	}{
		{readOnlyTool, "all", true},
		{writeTool, "all", true},
		{noHintTool, "all", true},
		{readOnlyTool, "read-only", true},
		{writeTool, "read-only", false},
		{noHintTool, "read-only", false},
		{readOnlyTool, "", true}, // empty filter treated as "all"
		{writeTool, "", true},
	}

	_ = s // kept to avoid "declared but not used" in future where we test via Server

	for _, c := range cases {
		got := toolPassesFilter(c.tool, c.filter)
		if got != c.want {
			t.Errorf("toolPassesFilter(filter=%q, readOnly=%v) = %v, want %v",
				c.filter, c.tool.Annotations.ReadOnlyHint, got, c.want)
		}
	}
}

// first drops the handler returned alongside a tool builder.
func first(tool mcplib.Tool, _ mcpserver.ToolHandlerFunc) mcplib.Tool { return tool }

func assertHint(t *testing.T, tool, hint string, got *bool, want bool) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: %s hint is nil (expected an explicit value)", tool, hint)
	}
	if *got != want {
		t.Errorf("%s: %sHint = %v, want %v", tool, hint, *got, want)
	}
}
