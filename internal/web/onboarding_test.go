package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/broadcast"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/notify"
)

func getManage(t *testing.T, srv *ManageServer, uid int64) string {
	t.Helper()
	return getManagePath(t, srv, uid, "/telegram/connect/manage")
}

func getManagePath(t *testing.T, srv *ManageServer, uid int64, path string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(auth.With(req.Context(), &auth.Identity{UserID: uid, Scopes: []string{accountManageScope}}))
	rec := httptest.NewRecorder()
	srv.HandleManage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestManagePage_BotReachabilityBlock(t *testing.T) {
	ctx := context.Background()
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5151)

	body := getManage(t, srv, uid)
	if !strings.Contains(body, "Not yet observed") || !strings.Contains(body, "We have not yet seen your login bot respond") {
		t.Errorf("unknown copy missing: %s", body)
	}
	for _, bad := range []string{"have not started", "did not start"} {
		if strings.Contains(body, bad) {
			t.Errorf("unknown copy claims %q", bad)
		}
	}
	if strings.Contains(body, "t.me/") {
		t.Error("link rendered without a configured username")
	}
	if !strings.Contains(body, "cannot deliver the categories") {
		t.Error("not-reachable note missing")
	}
	var n int
	_ = store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_bot_reachability`).Scan(&n)
	if n != 0 {
		t.Errorf("GET wrote %d reachability rows", n)
	}
	if err := store.RecordBotReachability(ctx, uid, notify.DeliveryOutcome{State: notify.StateBlocked, ReasonCode: "blocked", Conclusive: true}, "digest"); err != nil {
		t.Fatal(err)
	}
	if body := getManage(t, srv, uid); !strings.Contains(body, "Blocked") {
		t.Errorf("blocked label missing")
	}
	if err := store.RecordBotReachability(ctx, uid, notify.DeliveryOutcome{State: notify.StateReachable, ReasonCode: "bot_start", Conclusive: true}, "bot_start"); err != nil {
		t.Fatal(err)
	}
	body = getManage(t, srv, uid)
	if !strings.Contains(body, "Reachable") || strings.Contains(body, "cannot deliver the categories") {
		t.Errorf("reachable rendering wrong: %s", body)
	}

	srv.loginBotUsername = "mctl_demo_bot"
	if body := getManage(t, srv, uid); strings.Contains(body, "t.me/") || strings.Contains(body, "Let the bot message you") {
		t.Errorf("link rendered for a reachable user")
	}
	for _, state := range []string{notify.StateBlocked, notify.StateCannotInitiate} {
		if err := store.RecordBotReachability(ctx, uid, notify.DeliveryOutcome{State: state, ReasonCode: "x", Conclusive: true}, "digest"); err != nil {
			t.Fatal(err)
		}
		body := getManage(t, srv, uid)
		if !strings.Contains(body, `https://t.me/mctl_demo_bot?start=onboarding`) || !strings.Contains(body, "Let the bot message you") {
			t.Errorf("start link missing for %s", state)
		}
	}
}

func TestManagePage_ReachabilityReadFailureHidesBlock(t *testing.T) {
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5151)
	if _, err := store.DB.Exec(`DROP TABLE client_bot_reachability`); err != nil {
		t.Fatal(err)
	}
	body := getManage(t, srv, uid)
	if strings.Contains(body, "Login bot") {
		t.Error("block rendered despite read failure")
	}
	if !strings.Contains(body, "Notifications") {
		t.Error("page broken by reachability read failure")
	}
}

func TestManagePage_NotChosenPromptUntilSaved(t *testing.T) {
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5151)
	body := getManage(t, srv, uid)
	if !strings.Contains(body, "You have not chosen yet") || !strings.Contains(body, `id="notifications"`) {
		t.Errorf("prompt or anchor missing: %s", body)
	}
	form := strings.NewReader("submitted=notifications")
	req := httptest.NewRequest(http.MethodPost, "/telegram/connect/manage/notifications", form)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(auth.With(req.Context(), &auth.Identity{UserID: uid, Scopes: []string{accountManageScope}}))
	srv.HandleSetNotifications(httptest.NewRecorder(), req)
	if body := getManage(t, srv, uid); strings.Contains(body, "You have not chosen yet") {
		t.Error("prompt still shown after save")
	}
}

func TestLoginBotStartURL(t *testing.T) {
	if got := loginBotStartURL(""); got != "" {
		t.Errorf("got %q", got)
	}
	if got := loginBotStartURL("x_bot"); got != "https://t.me/x_bot?start=onboarding" {
		t.Errorf("got %q", got)
	}
}

func TestConnectSuccessPage_ExplicitChoiceStep(t *testing.T) {
	for _, tc := range []struct {
		user     string
		wantLink bool
	}{{"mctl_demo_bot", true}, {"", false}} {
		rec := httptest.NewRecorder()
		renderConnectSuccess(rec, connectSuccessData{
			ClaudeURL: "https://claude.test", MCPURL: "https://tg.test/mcp",
			LoginBotStartURL: loginBotStartURL(tc.user),
		})
		body := rec.Body.String()
		if !strings.Contains(body, "/telegram/connect/manage?onboarding=1#notifications") {
			t.Errorf("choice link missing")
		}
		if got := strings.Contains(body, "https://t.me/mctl_demo_bot?start=onboarding"); got != tc.wantLink {
			t.Errorf("t.me link present=%v, want %v", got, tc.wantLink)
		}
		if !tc.wantLink && !strings.Contains(body, "press Start") {
			t.Error("plain-text instructions missing")
		}
	}
}

// ?onboarding=1 is where the connect success page sends a new client: the page
// leads with the explicit category choice, and the parameter writes nothing.
func TestManagePage_OnboardingParamLeadsWithChoice(t *testing.T) {
	ctx := context.Background()
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5252)

	plain := getManage(t, srv, uid)
	if strings.Contains(plain, `id="onboarding"`) {
		t.Error("onboarding callout rendered without ?onboarding=1")
	}
	body := getManagePath(t, srv, uid, "/telegram/connect/manage?onboarding=1")
	if !strings.Contains(body, `id="onboarding"`) || !strings.Contains(body, `href="#notifications"`) {
		t.Errorf("onboarding callout missing: %s", body)
	}
	if strings.Index(body, `id="onboarding"`) > strings.Index(body, `id="notifications"`) {
		t.Error("onboarding callout is not ahead of the notifications form")
	}
	var n int
	_ = store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_notification_prefs`).Scan(&n)
	if n != 0 {
		t.Errorf("GET ?onboarding=1 wrote %d preference rows", n)
	}
}

// The unknown-state explanation hangs off the typed Unobserved flag, not the
// display label, so rewording the label cannot drop it.
func TestBotReachabilityView_UnobservedIsTyped(t *testing.T) {
	v := buildBotReachabilityView(nil, "")
	if !v.Unobserved || !v.NotReachable {
		t.Errorf("nil row: %+v, want Unobserved and NotReachable", v)
	}
	for _, st := range []string{notify.StateReachable, notify.StateBlocked, notify.StateCannotInitiate} {
		if v := buildBotReachabilityView(&db.BotReachability{State: st}, ""); v.Unobserved {
			t.Errorf("state %q marked Unobserved", st)
		}
	}
	var buf bytes.Buffer
	data := managePageData{Bot: &botReachabilityView{Label: "Reworded", Unobserved: true, NotReachable: true}}
	if err := manageTemplate.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "We have not yet seen your login bot respond") {
		t.Error("unknown-state explanation depends on the label text")
	}
}

// T8: the broadcast audience respects the explicit choice. Before any save a
// product_updates campaign skips the client as unsubscribed (authentication
// is not consent); after the client saves product_updates on the manage page,
// the same evaluation includes them.
func TestBroadcastRespectsExplicitChoice(t *testing.T) {
	ctx := context.Background()
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5353)
	if _, err := store.DB.ExecContext(ctx, `UPDATE users SET identity_captured_at = $1, access_tier = 'client' WHERE id = $2`, time.Now().UTC(), uid); err != nil {
		t.Fatalf("capture identity: %v", err)
	}
	sel, err := broadcast.Selector{Category: string(db.CategoryProductUpdates), Tiers: []string{broadcast.TierClient}}.Normalize()
	if err != nil {
		t.Fatalf("selector: %v", err)
	}
	evaluate := func() broadcast.Decision {
		t.Helper()
		f, err := store.GetBroadcastRecipientFacts(ctx, uid, time.Now())
		if err != nil || f == nil {
			t.Fatalf("facts: %v %v", f, err)
		}
		return broadcast.Evaluate(sel, *f, broadcast.Policy{}, time.Now())
	}

	if d := evaluate(); d.Eligible || d.Reason != broadcast.SkipUnsubscribed {
		t.Fatalf("before any save: %+v, want skipped as unsubscribed", d)
	}

	form := url.Values{"submitted": {"notifications"}, string(db.CategoryProductUpdates): {"on"}}
	post := httptest.NewRequest(http.MethodPost, "/telegram/connect/manage/notifications", strings.NewReader(form.Encode()))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	pw := httptest.NewRecorder()
	srv.HandleSetNotifications(pw, withIdentity(post, uid))
	if pw.Code != http.StatusFound {
		t.Fatalf("save: status %d: %s", pw.Code, pw.Body.String())
	}

	if d := evaluate(); !d.Eligible {
		t.Fatalf("after saving product_updates: %+v, want eligible", d)
	}
}

// Once product_updates has been saved explicitly, ?onboarding=1 must not claim
// the client has not chosen; it shows a neutral "saved" line instead.
func TestManagePage_OnboardingCalloutRespectsSavedChoice(t *testing.T) {
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5454)
	const path = "/telegram/connect/manage?onboarding=1"

	if body := getManagePath(t, srv, uid, path); !strings.Contains(body, "One more step: choose your notifications") {
		t.Fatalf("not-chosen callout missing before any save: %s", body)
	}

	form := url.Values{"submitted": {"notifications"}}
	post := httptest.NewRequest(http.MethodPost, "/telegram/connect/manage/notifications", strings.NewReader(form.Encode()))
	post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	pw := httptest.NewRecorder()
	srv.HandleSetNotifications(pw, withIdentity(post, uid))
	if pw.Code != http.StatusFound {
		t.Fatalf("save: status %d: %s", pw.Code, pw.Body.String())
	}

	body := getManagePath(t, srv, uid, path)
	for _, bad := range []string{"One more step", "did not subscribe you", "You have not chosen yet"} {
		if strings.Contains(body, bad) {
			t.Errorf("after an explicit save the page still says %q", bad)
		}
	}
	if !strings.Contains(body, "Your notification choices are saved") {
		t.Errorf("saved-state line missing: %s", body)
	}
}

// A failed preferences read is unknown, not a choice: ?onboarding=1 must make
// no positive claim either way ("could not observe" is never "observed").
func TestManagePage_OnboardingPrefsReadFailureClaimsNothing(t *testing.T) {
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5555)
	// Safe to drop: this server has its own database.
	if _, err := store.DB.Exec(`DROP TABLE client_notification_prefs`); err != nil {
		t.Fatalf("drop prefs table: %v", err)
	}
	body := getManagePath(t, srv, uid, "/telegram/connect/manage?onboarding=1")
	for _, bad := range []string{"choices are saved", "One more step", "You have not chosen yet", "did not subscribe you"} {
		if strings.Contains(body, bad) {
			t.Errorf("failed prefs read still claims %q", bad)
		}
	}
	if !strings.Contains(body, "could not load your notification choices") {
		t.Errorf("unknown-state note missing: %s", body)
	}
}

func TestConnectSuccessPage_PerClientSetup(t *testing.T) {
	rec := httptest.NewRecorder()
	renderConnectSuccess(rec, connectSuccessData{ClaudeURL: "https://claude.test", MCPURL: "https://tg.test/mcp"})
	body := rec.Body.String()
	for _, want := range []string{
		"https://tg.test/mcp", "Claude:", "ChatGPT:", "Other MCP clients:",
		`href="/docs#setup"`, `href="/docs#chatgpt-setup"`, `href="/docs#other-clients-setup"`,
		"list my recent Telegram chats",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("success page missing %q", want)
		}
	}
}

// T11: with no reachability row the link (or, without a username, the
// plain-text fallback) is shown.
func TestManagePage_BotLinkForUnobservedUser(t *testing.T) {
	srv, store := newIsolatedManageServer(t)
	uid := seedManageUser(t, store, 5152)

	if body := getManage(t, srv, uid); !strings.Contains(body, "open it in Telegram and press Start") {
		t.Errorf("fallback text missing for an unobserved user without a username")
	}
	srv.loginBotUsername = "mctl_demo_bot"
	if body := getManage(t, srv, uid); !strings.Contains(body, `https://t.me/mctl_demo_bot?start=onboarding`) || !strings.Contains(body, "Let the bot message you") {
		t.Errorf("start link missing for an unobserved user")
	}
}

// The choice prompt at the top of the page is only for a client who never
// decided about product_updates, and showing it records nothing.
func TestManagePage_ChooseNotificationsBlock(t *testing.T) {
	const marker = `id="choose-notifications"`
	ctx := context.Background()
	countPrefs := func(t *testing.T, store *db.Store) int {
		t.Helper()
		var n int
		if err := store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM client_notification_prefs`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("never chose", func(t *testing.T) {
		srv, store := newIsolatedManageServer(t)
		uid := seedManageUser(t, store, 5601)
		// A decision about another category is not a product_updates choice.
		if err := store.SetNotificationPrefs(ctx, uid, map[string]string{string(db.CategoryMaintenance): db.PrefUnsubscribed}, "test"); err != nil {
			t.Fatal(err)
		}
		body := getManage(t, srv, uid)
		if !strings.Contains(body, marker) || !strings.Contains(body, "product news stays off until you save a choice") {
			t.Fatalf("block missing: %s", body)
		}
		if strings.Index(body, marker) > strings.Index(body, `id="notifications"`) {
			t.Error("block is not ahead of the notifications form")
		}
		if productUpdatesChecked(body) {
			t.Error("product_updates preselected")
		}
		if n := countPrefs(t, store); n != 1 {
			t.Errorf("viewing changed preference rows: %d, want the 1 seeded", n)
		}
		// ?onboarding=1 already leads with its own callout.
		if strings.Contains(getManagePath(t, srv, uid, "/telegram/connect/manage?onboarding=1"), marker) {
			t.Error("block duplicates the onboarding callout")
		}
	})

	for name, state := range map[string]string{"subscribed": db.PrefSubscribed, "unsubscribed": db.PrefUnsubscribed} {
		t.Run(name, func(t *testing.T) {
			srv, store := newIsolatedManageServer(t)
			uid := seedManageUser(t, store, 5602)
			if err := store.SetNotificationPrefs(ctx, uid, map[string]string{string(db.CategoryProductUpdates): state}, "test"); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(getManage(t, srv, uid), marker) {
				t.Errorf("block shown after an explicit %s", state)
			}
		})
	}

	t.Run("read error", func(t *testing.T) {
		srv, store := newIsolatedManageServer(t)
		uid := seedManageUser(t, store, 5603)
		if _, err := store.DB.Exec(`DROP TABLE client_notification_prefs`); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(getManage(t, srv, uid), marker) {
			t.Error("block shown although the preference could not be read")
		}
	})

	// Without account:manage the form cannot turn anything on, so there is
	// no choice to invite.
	t.Run("cannot opt in", func(t *testing.T) {
		srv, store := newIsolatedManageServer(t)
		srv.connectClient = "browser"
		uid := seedManageUser(t, store, 5604)
		req := httptest.NewRequest(http.MethodGet, "/telegram/connect/manage", nil)
		req = req.WithContext(auth.With(req.Context(), &auth.Identity{UserID: uid, ClientID: "browser"}))
		rec := httptest.NewRecorder()
		srv.HandleManage(rec, req)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), marker) {
			t.Errorf("status %d, or block shown to a reduce-only sign-in", rec.Code)
		}
	})
}

// The block's bot hint follows the reachability the page reports.
func TestManagePage_ChooseNotificationsBotHint(t *testing.T) {
	ctx := context.Background()
	srv, store := newIsolatedManageServer(t)
	srv.loginBotUsername = "mctl_demo_bot"
	uid := seedManageUser(t, store, 5605)
	block := func() string {
		t.Helper()
		body := getManage(t, srv, uid)
		start := strings.Index(body, `id="choose-notifications"`)
		if start < 0 {
			t.Fatalf("block missing: %s", body)
		}
		return body[start : start+strings.Index(body[start:], "</div>")]
	}

	if b := block(); !strings.Contains(b, "We have not yet seen your login bot respond") || !strings.Contains(b, "?start=onboarding") {
		t.Errorf("unobserved hint wrong: %s", b)
	}
	for state, want := range map[string]bool{notify.StateBlocked: true, notify.StateReachable: false} {
		if err := store.RecordBotReachability(ctx, uid, notify.DeliveryOutcome{State: state, ReasonCode: "x", Conclusive: true}, "digest"); err != nil {
			t.Fatal(err)
		}
		b := block()
		if got := strings.Contains(b, "?start=onboarding"); got != want {
			t.Errorf("%s: start link=%v, want %v: %s", state, got, want, b)
		}
		if got := strings.Contains(b, "cannot deliver"); got != want {
			t.Errorf("%s: delivery note=%v, want %v: %s", state, got, want, b)
		}
	}
}
