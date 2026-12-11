package mcp

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

// ownerToolFixture returns a store with one local account and one registered
// device belonging to it, plus the owner's user id.
func ownerToolFixture(t *testing.T, tgID int64) (*db.Store, int64, string) {
	t.Helper()
	ctx := context.Background()
	store := newToolsTestStore(t)
	uid, err := store.EnsureUserByTelegramID(ctx, tgID, "owner", "Owner")
	if err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	if err := store.ProvisionLocalAccount(ctx, uid, tgID, "Owner", "owner"); err != nil {
		t.Fatalf("provision local account: %v", err)
	}
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	deviceID, err := store.RegisterDevice(ctx, uid, "laptop", "idem-owner", pub)
	if err != nil {
		t.Fatalf("register device: %v", err)
	}
	return store, uid, deviceID
}

// The account:manage gate is the whole reason the owner consent tool is safe
// to expose: a device credential authenticates AS its owner, so a tool open
// to any authenticated identity would let a stolen device credential re-grant
// itself the send consent its owner had just revoked. Device and worker
// credentials can never hold account:manage, so the scope is the boundary.
func TestToolSetSendConsent_RequiresAccountManage(t *testing.T) {
	store, uid, _ := ownerToolFixture(t, 700000301)
	srv := &Server{Store: store}
	_, handler := srv.toolSetSendConsent()

	// The scope set a device credential actually carries.
	ctx := auth.With(context.Background(), &auth.Identity{
		UserID: uid, Scopes: []string{"telegram:dialogs:read", "telegram:messages:read"},
	})
	res, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "set_send_consent", Arguments: map[string]any{"enabled": true},
	}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if !res.IsError {
		t.Fatal("a credential without account:manage was allowed to grant send consent")
	}
	enabled, err := store.IsSendEnabled(context.Background(), uid)
	if err != nil {
		t.Fatalf("IsSendEnabled: %v", err)
	}
	if enabled {
		t.Fatal("send_enabled was flipped by a call that should have been refused")
	}
}

// The owner's own session does hold account:manage, yet the tool only turns
// sending off: turning it on is the owner's act on the manage page.
func TestToolSetSendConsent_RevokeOnly(t *testing.T) {
	store, uid, _ := ownerToolFixture(t, 700000302)
	if _, err := store.SetSendEnabled(context.Background(), uid, true); err != nil {
		t.Fatalf("SetSendEnabled: %v", err)
	}
	srv := &Server{Store: store, ManageURL: "https://tg.example/telegram/connect/manage"}
	_, handler := srv.toolSetSendConsent()
	ctx := auth.With(context.Background(), &auth.Identity{
		UserID: uid, Scopes: []string{"account:manage"},
	})
	call := func(enabled bool) *mcplib.CallToolResult {
		t.Helper()
		res, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
			Name: "set_send_consent", Arguments: map[string]any{"enabled": enabled},
		}})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		return res
	}

	if res := call(false); res.IsError {
		t.Fatalf("enabled=false was refused: %+v", res.Content)
	}
	if got, _ := store.IsSendEnabled(context.Background(), uid); got {
		t.Fatal("send_enabled still true after enabled=false")
	}
	res := call(true)
	if !res.IsError || !strings.Contains(contentText(res), srv.ManageURL) {
		t.Fatalf("enabled=true must be refused naming the manage page, got %+v", res.Content)
	}
	if got, _ := store.IsSendEnabled(context.Background(), uid); got {
		t.Fatal("enabled=true turned sending on")
	}
}

func TestToolRevokeLocalBridgeDevice_RequiresAccountManage(t *testing.T) {
	store, uid, deviceID := ownerToolFixture(t, 700000303)
	srv := &Server{Store: store}
	_, handler := srv.toolRevokeLocalBridgeDevice()
	ctx := auth.With(context.Background(), &auth.Identity{
		UserID: uid, Scopes: []string{"telegram:messages:read"},
	})
	res, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "revoke_local_bridge_device", Arguments: map[string]any{"device_id": deviceID},
	}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if !res.IsError {
		t.Fatal("a credential without account:manage was allowed to revoke a device")
	}
	dev, err := store.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if dev.RevokedAt != nil {
		t.Fatal("the device was revoked by a call that should have been refused")
	}
}

// A device belonging to somebody else must be refused, and refused the same
// way a nonexistent one is -- otherwise the tool tells a caller which device
// ids exist on other accounts.
func TestToolRevokeLocalBridgeDevice_OwnershipIsEnforcedWithoutAnOracle(t *testing.T) {
	store, _, victimDevice := ownerToolFixture(t, 700000304)
	ctx := context.Background()
	attacker, err := store.EnsureUserByTelegramID(ctx, 700000305, "attacker", "Attacker")
	if err != nil {
		t.Fatalf("ensure attacker: %v", err)
	}
	srv := &Server{Store: store}
	_, handler := srv.toolRevokeLocalBridgeDevice()
	actx := auth.With(ctx, &auth.Identity{UserID: attacker, Scopes: []string{"account:manage"}})

	call := func(id string) *mcplib.CallToolResult {
		res, err := handler(actx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
			Name: "revoke_local_bridge_device", Arguments: map[string]any{"device_id": id},
		}})
		if err != nil {
			t.Fatalf("unexpected Go error: %v", err)
		}
		return res
	}
	someoneElses := call(victimDevice)
	nonexistent := call("dev_no_such_device")
	if !someoneElses.IsError || !nonexistent.IsError {
		t.Fatal("expected both calls to be refused")
	}
	if a, b := renderToolText(t, someoneElses), renderToolText(t, nonexistent); a != b {
		t.Fatalf("messages differ, revealing whether the id exists: someone-else=%q nonexistent=%q", a, b)
	}

	dev, err := store.GetDevice(ctx, victimDevice)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if dev.RevokedAt != nil {
		t.Fatal("another user's device was revoked")
	}
}

// The owner can revoke their own device, and the lineage denylisting runs in
// the same call.
func TestToolRevokeLocalBridgeDevice_OwnerSucceeds(t *testing.T) {
	store, uid, deviceID := ownerToolFixture(t, 700000306)
	srv := &Server{Store: store}
	_, handler := srv.toolRevokeLocalBridgeDevice()
	ctx := auth.With(context.Background(), &auth.Identity{
		UserID: uid, TelegramID: 700000306, Scopes: []string{"account:manage"},
	})
	res, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "revoke_local_bridge_device", Arguments: map[string]any{"device_id": deviceID},
	}})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if res.IsError {
		t.Fatalf("owner's own revoke was refused: %+v", res.Content)
	}
	dev, err := store.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	if dev.RevokedAt == nil {
		t.Fatal("device row is not revoked after a successful revoke call")
	}

	// Re-running it must repair rather than report success over a partial
	// state: an already-revoked device is still accepted.
	res2, err := handler(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "revoke_local_bridge_device", Arguments: map[string]any{"device_id": deviceID},
	}})
	if err != nil {
		t.Fatalf("unexpected Go error on re-revoke: %v", err)
	}
	if res2.IsError {
		t.Fatalf("re-revoking an already-revoked device was refused: %+v", res2.Content)
	}
}

// renderToolText flattens a tool result's text content for comparison.
func renderToolText(t *testing.T, res *mcplib.CallToolResult) string {
	t.Helper()
	b, err := json.Marshal(res.Content)
	if err != nil {
		t.Fatalf("marshal tool content: %v", err)
	}
	return string(b)
}

// A driver failure on the ownership read is a server fault, not a refusal: it
// must surface as a store error rather than the generic not-found message, so
// outages keep feeding the tool SLO.
func TestToolRevokeLocalBridgeDevice_GetDeviceDriverFailureIsNotARefusal(t *testing.T) {
	store, uid, deviceID := ownerToolFixture(t, 700000307)
	reg := metrics.New()
	mcpSrv := (&Server{Store: store, Metrics: reg}).newMCPServer()
	if err := store.DB.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	ctx := auth.With(context.Background(), &auth.Identity{
		UserID: uid, TelegramID: 700000307, Scopes: []string{"account:manage"},
	})
	res := callTool(t, ctx, mcpSrv, "revoke_local_bridge_device", map[string]any{"device_id": deviceID})
	if !res.IsError {
		t.Fatal("a driver failure was reported as success")
	}
	text := renderToolText(t, res)
	if strings.Contains(text, "no such device on your account") {
		t.Fatalf("driver failure was collapsed into the not-found refusal: %q", text)
	}
	if !strings.Contains(text, "revoke_local_bridge_device:") {
		t.Fatalf("expected a storeErr-formatted message, got %q", text)
	}
	// The point of the branch: a server fault must stay an SLO input and be
	// classified as a store error. The audit row itself cannot be read here —
	// with the pool closed LogToolCall gives up at BeginTx — but writeAuditRow
	// still increments the metrics, so routing this through auditRefusal (the
	// regression this guards) would leave the error sample at 0.
	if got := testutil.ToFloat64(reg.ToolInvocationsTotal.WithLabelValues("revoke_local_bridge_device", "error", "user")); got != 1 {
		t.Fatalf("ToolInvocationsTotal{revoke_local_bridge_device,error} = %v, want 1 (a driver failure must feed the availability SLO)", got)
	}
	if got := testutil.ToFloat64(reg.ToolCallErrorsTotal.WithLabelValues("revoke_local_bridge_device", ReasonStoreError)); got != 1 {
		t.Fatalf("ToolCallErrorsTotal{revoke_local_bridge_device,store_error} = %v, want 1", got)
	}
}
