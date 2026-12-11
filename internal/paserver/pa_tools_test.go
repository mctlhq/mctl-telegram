package paserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/config"
	"github.com/mctlhq/mctl-telegram/internal/db"
	mcpapp "github.com/mctlhq/mctl-telegram/internal/mcp"
	"github.com/mctlhq/mctl-telegram/internal/pa"
	"github.com/mctlhq/mctl-telegram/internal/pa/catalog"
	"github.com/mctlhq/mctl-telegram/internal/pa/connection"
	"github.com/mctlhq/mctl-telegram/internal/pa/connector"
	"github.com/mctlhq/mctl-telegram/internal/pa/jobs"
	"github.com/mctlhq/mctl-telegram/internal/pa/linking"
	"github.com/mctlhq/mctl-telegram/internal/pa/output/safetext"
	"github.com/mctlhq/mctl-telegram/internal/web"
)

// The tg server's fake endpoints. Hosts only: every request is routed to
// one httptest server by paRewrite, because the egress clients refuse
// loopback and the configuration refuses anything but https on 443.
const (
	paTGIssuer   = "https://as.tg.example.test"
	paTGAuthz    = paTGIssuer + "/authorize"
	paTGToken    = paTGIssuer + "/token"
	paTGRevoke   = paTGIssuer + "/revoke"
	paTGMCP      = "https://mcp.tg.example.test/mcp"
	paTGClientID = "pa-client-tg"
)

// enablePAToolsEnv is enablePAEnv with the tg server enabled for linking
// and dispatch.
func enablePAToolsEnv(t *testing.T) {
	t.Helper()
	enablePAEnv(t)
	for k, v := range map[string]string{
		"ENV":                                 "preview",
		"PA_KEK_MODE":                         "local",
		"PA_KEK_LOCAL_KEY":                    base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)),
		"PA_BOT_USERNAME":                     "fake_pa_bot",
		"PA_MINI_APP_NAME":                    "link",
		"PA_APP_URL":                          testPABaseURL + config.PAAppPath,
		"PA_SERVER_TG_ENABLED":                "true",
		"PA_SERVER_TG_CLIENT_ID":              paTGClientID,
		"PA_SERVER_TG_ALLOWED_HOSTS":          "as.tg.example.test,mcp.tg.example.test",
		"PA_SERVER_TG_ISSUER":                 paTGIssuer,
		"PA_SERVER_TG_AUTHORIZATION_ENDPOINT": paTGAuthz,
		"PA_SERVER_TG_TOKEN_ENDPOINT":         paTGToken,
		"PA_SERVER_TG_REVOCATION_ENDPOINT":    paTGRevoke,
		"PA_SERVER_TG_MCP_URL":                paTGMCP,
		"PA_SERVER_TG_RESOURCE":               paTGMCP,
	} {
		t.Setenv(k, v)
	}
}

// paRewrite sends every request to the httptest server behind target,
// whatever its URL says.
type paRewrite struct{ target *url.URL }

func (p paRewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = p.target.Scheme, p.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

// paFakeAS is the tg authorization server: RFC 8414 metadata and the token
// endpoint. Codes are minted by authorize, the browser's trip.
type paFakeAS struct {
	mu        sync.Mutex
	metadata  map[string]any
	status    int
	codes     map[string]url.Values
	issued    []string
	exchanges int
}

func newPAFakeAS() *paFakeAS {
	return &paFakeAS{codes: map[string]url.Values{}, status: http.StatusOK, metadata: map[string]any{
		"issuer": paTGIssuer, "authorization_endpoint": paTGAuthz, "token_endpoint": paTGToken,
		"revocation_endpoint": paTGRevoke, "authorization_response_iss_parameter_supported": true,
	}}
}

func (a *paFakeAS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch r.URL.Path {
	case "/.well-known/oauth-authorization-server":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_ = json.NewEncoder(w).Encode(a.metadata)
	case "/token":
		a.exchanges++
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		q, ok := a.codes[r.PostForm.Get("code")]
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != q.Get("code_challenge") ||
			r.PostForm.Get("redirect_uri") != q.Get("redirect_uri") || r.PostForm.Get("client_id") != paTGClientID ||
			r.PostForm.Get("resource") != paTGMCP {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		delete(a.codes, r.PostForm.Get("code"))
		at := fmt.Sprintf("fake-at-tg-%d", a.exchanges)
		a.issued = append(a.issued, at)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": at, "refresh_token": "fake-rt-tg-" + strconv.Itoa(a.exchanges),
			"token_type": "Bearer", "expires_in": 3600, "scope": q.Get("scope")})
	default:
		http.NotFound(w, r)
	}
}

// authorize checks the authorization URL and returns the callback query.
func (a *paFakeAS) authorize(t *testing.T, authURL string) url.Values {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != paTGAuthz {
		t.Fatalf("authorization URL %q", authURL)
	}
	q := u.Query()
	if q.Get("client_id") != paTGClientID || q.Get("code_challenge_method") != "S256" || q.Get("resource") != paTGMCP {
		t.Fatalf("authorization request %v", q)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	code := fmt.Sprintf("fake-code-tg-%d", len(a.codes)+1)
	a.codes[code] = q
	return url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {paTGIssuer}}
}

// paFakeMCP is the tg MCP endpoint: the committed tools/list, the identity
// tool answering for principal, and a text result for any other tool.
type paFakeMCP struct {
	t         *testing.T
	principal int64
	mu        sync.Mutex
	calls     []string
	// lists records the bearer of every tools/list; reject answers
	// tools/list with a 401 for the tokens in it.
	lists  []string
	reject map[string]bool
}

func (m *paFakeMCP) Server() string { return "tg" }

func (m *paFakeMCP) ListTools(_ context.Context, token connection.Secret) ([][]byte, error) {
	m.mu.Lock()
	m.lists = append(m.lists, token.Reveal())
	rejected := m.reject[token.Reveal()]
	m.mu.Unlock()
	if rejected {
		return nil, connector.ErrMCPTokenRejected
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "tool-descriptors.json"))
	if err != nil {
		return nil, err
	}
	var snap struct {
		Tools map[string]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	tools := make([]json.RawMessage, 0, len(snap.Tools))
	for _, d := range snap.Tools {
		tools = append(tools, d)
	}
	page, err := json.Marshal(map[string]any{"tools": tools})
	return [][]byte{page}, err
}

func (m *paFakeMCP) CallTool(_ context.Context, token connection.Secret, tool string, _ json.RawMessage) ([]byte, error) {
	m.mu.Lock()
	m.calls = append(m.calls, tool+" "+token.Reveal())
	m.mu.Unlock()
	if tool == "get_my_identity" {
		return []byte(fmt.Sprintf(`{"content":[{"type":"text","text":"{}"}],"structuredContent":{"telegram_id":%d,"display_name":"Carol"}}`, m.principal)), nil
	}
	return []byte(`{"content":[{"type":"text","text":"no dialogs"}]}`), nil
}

func (m *paFakeMCP) got() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

// paFakeRevoker records every revocation.
type paFakeRevoker struct {
	mu      sync.Mutex
	revoked []string
}

func (r *paFakeRevoker) Revoke(_ context.Context, server connection.Server, token connection.Secret, hint connection.TokenHint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.revoked = append(r.revoked, string(server)+" "+string(hint)+" "+token.Reveal())
	return nil
}

func (r *paFakeRevoker) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.revoked)
}

type paToolsFakes struct {
	as      *paFakeAS
	mcp     *paFakeMCP
	revoker *paFakeRevoker
	// built counts newPAServerNet calls.
	built int
	// refreshes counts the refresh-token grants the server's Refresh got.
	refreshes atomic.Int32
}

// fakePAServerNet points newPAServerNet at the fakes for the test.
func fakePAServerNet(t *testing.T, principal int64) *paToolsFakes {
	t.Helper()
	f := &paToolsFakes{as: newPAFakeAS(), mcp: &paFakeMCP{t: t, principal: principal}, revoker: &paFakeRevoker{}}
	srv := httptest.NewServer(f.as)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: paRewrite{target: target}, Timeout: 5 * time.Second}
	prev := newPAServerNet
	newPAServerNet = func(s config.PAServer) (paServerNet, error) {
		f.built++
		return paServerNet{Metadata: client, Revoker: f.revoker,
			Tokens: linking.FormTokenClient{Clients: map[connection.Server]*http.Client{s.Name: client}},
			Refresh: func(context.Context, connection.Server, connection.Secret) ([]byte, error) {
				f.refreshes.Add(1)
				return []byte(`{"access_token":"fake-at-refreshed","token_type":"Bearer","expires_in":3600,` +
					`"refresh_token":"fake-rt-refreshed","scope":"` + paTGScope + `"}`), nil
			},
			Endpoint: f.mcp}, nil
	}
	t.Cleanup(func() { newPAServerNet = prev })
	return f
}

// paSignInitData is what Telegram does for a Mini App launch, from the Bot
// API rules (independently of linking.VerifyInitData).
func paSignInitData(user int64, startParam string) string {
	fields := map[string]string{
		"auth_date": strconv.FormatInt(time.Now().Unix(), 10),
		"query_id":  "AAF-fake-query",
		"user":      fmt.Sprintf(`{"id":%d,"first_name":"Carol","language_code":"en"}`, user),
	}
	if startParam != "" {
		fields["start_param"] = startParam
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, len(keys))
	v := url.Values{}
	for i, k := range keys {
		lines[i] = k + "=" + fields[k]
		v.Set(k, fields[k])
	}
	sk := hmac.New(sha256.New, []byte("WebAppData"))
	sk.Write([]byte(testPABotToken))
	m := hmac.New(sha256.New, sk.Sum(nil))
	m.Write([]byte(strings.Join(lines, "\n")))
	v.Set("hash", hex.EncodeToString(m.Sum(nil)))
	return v.Encode()
}

var (
	paHandoffField = regexp.MustCompile(`name="handoff" value="([A-Za-z0-9_-]+)"`)
	paStartApp     = regexp.MustCompile(`startapp=([A-Za-z0-9_-]+)`)
)

// TestBuildPA_WiresToolsOnlyWhenEnabled: with PA_SERVER_TG_ENABLED the
// linking routes and the tool route are mounted on top of the base ones;
// without it (TestBuildPA_EnabledRoutes) none of them is, and no server
// client is built.
func TestBuildPA_WiresToolsOnlyWhenEnabled(t *testing.T) {
	f := fakePAServerNet(t, 4242003)
	store := paTestStore(t)
	_, off := buildEnabledPA(t, store)
	if off.staleWrites != nil {
		t.Fatal("stale write sweep wired without a tools runtime")
	}
	if off.auditEvents != nil {
		t.Fatal("audit event sweep wired without a tools runtime")
	}
	if off.tools != nil || off.dispatcher != nil || off.Links() != nil || off.Connections() != nil || f.built != 0 {
		t.Fatalf("tools built with every server off (built %d)", f.built)
	}
	enablePAToolsEnv(t)
	_, on := buildEnabledPA(t, paTestStore(t))
	if on.staleWrites == nil || on.staleWrites.Store == nil || on.staleWrites.Executor != on.tools.executor {
		t.Fatal("stale write sweep not wired to the store and the audited executor")
	}
	if on.auditEvents == nil || on.auditEvents.Store == nil {
		t.Fatal("audit event sweep not wired to the store")
	}
	if on.tools == nil || on.dispatcher == nil || on.Links() == nil || on.Connections() == nil || f.built != 1 {
		t.Fatalf("tools not built with tg enabled (built %d)", f.built)
	}
	mux := chi.NewRouter()
	on.Mount(mux)
	got := paRoutes(mux)
	for _, want := range []string{
		"POST " + connector.RouteTool, "GET " + linking.AppPath, "POST " + linking.BeginPath,
		"POST " + linking.CompletePath, "GET " + linking.CallbackPath, "POST " + linking.HandoffPath,
	} {
		if !slices.Contains(got, want) {
			t.Fatalf("route %s missing from %v", want, got)
		}
	}
}

// TestBuildPA_MetadataRefusesStart: the startup metadata fetch refuses to
// start on an unreadable document, another issuer, or an endpoint the
// configuration names differently, and the error names the variable.
func TestBuildPA_MetadataRefusesStart(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(a *paFakeAS)
		want   string
	}{
		{"unreachable", func(a *paFakeAS) { a.status = http.StatusInternalServerError }, "PA_SERVER_TG_ISSUER"},
		{"issuer", func(a *paFakeAS) { a.metadata["issuer"] = "https://as.other.example.test" }, "PA_SERVER_TG_ISSUER"},
		{"authorization", func(a *paFakeAS) { a.metadata["authorization_endpoint"] = paTGIssuer + "/other" }, "PA_SERVER_TG_AUTHORIZATION_ENDPOINT"},
		{"authorization absent", func(a *paFakeAS) { delete(a.metadata, "authorization_endpoint") }, "PA_SERVER_TG_AUTHORIZATION_ENDPOINT"},
		{"token", func(a *paFakeAS) { a.metadata["token_endpoint"] = paTGIssuer + "/other" }, "PA_SERVER_TG_TOKEN_ENDPOINT"},
		{"revocation", func(a *paFakeAS) { a.metadata["revocation_endpoint"] = paTGIssuer + "/other" }, "PA_SERVER_TG_REVOCATION_ENDPOINT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fakePAServerNet(t, 4242003)
			tc.mutate(f.as)
			enablePAToolsEnv(t)
			cfg, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			rt, err := BuildPA(context.Background(), cfg, paTestStore(t), localjwt.NewRevocationCache(paTestStore(t), localjwt.DefaultRevocationCacheTTL), nil, nil)
			if err == nil || rt != nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("BuildPA = %v, %v; want a refusal naming %s", rt, err, tc.want)
			}
			if tc.name != "unreachable" && tc.name != "issuer" && !errors.Is(err, errPAMetadataMismatch) {
				t.Fatalf("err = %v, want errPAMetadataMismatch", err)
			}
		})
	}
}

// TestBuildPA_MetadataFetchUsesMainContext: the startup metadata fetch runs
// under main's context, so a SIGTERM during startup (a cancelled context)
// stops it and refuses the start instead of waiting out paMetadataTimeout.
func TestBuildPA_MetadataFetchUsesMainContext(t *testing.T) {
	fakePAServerNet(t, 4242003)
	enablePAToolsEnv(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rt, err := BuildPA(ctx, cfg, paTestStore(t), localjwt.NewRevocationCache(paTestStore(t), localjwt.DefaultRevocationCacheTTL), nil, nil)
	// The metadata error carries the transport error as text only.
	if err == nil || rt != nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("BuildPA on a cancelled context = %v, %v; want a refusal from the cancelled fetch", rt, err)
	}
}

// TestPAToolResolver binds only active connections on enabled servers, and
// only while PA_EXTERNAL_TOOLS_ENABLED and the server flag are on. A failed
// read is a store fault, never an empty set.
func TestPAToolResolver(t *testing.T) {
	pt := &paTools{servers: []connection.Server{connection.ServerTG}}
	var err error
	if pt.pin, err = catalog.LoadPin(); err != nil {
		t.Fatal(err)
	}
	// A write tool and an approval-tier read tool are pinned too: neither
	// is ever bound at claim.
	tg := pt.pin.Servers["tg"]
	w, a := tg.Tools["list_dialogs"], tg.Tools["list_dialogs"]
	w.Class, a.Tier = catalog.ClassWrite, catalog.TierApprove
	tg.Tools["fake_write"], tg.Tools["fake_approve"] = w, a
	flags := connector.Flags{ExternalTools: true, Servers: map[string]bool{"tg": true}}
	var flagErr error
	pt.flags = func() (connector.Flags, error) { return flags, flagErr }
	lister := &paFakeLister{conns: []connection.Connection{
		{ID: "c-active", Server: connection.ServerTG, State: connection.StateActive, AuthorityRevision: 3},
		{ID: "c-pending", Server: connection.ServerTG, State: connection.StatePendingLink, AuthorityRevision: 1},
		{ID: "c-alice", Server: connection.ServerAlice, State: connection.StateActive, AuthorityRevision: 1},
	}}
	resolve := pt.toolResolver(lister)
	ctx := context.Background()
	bound, tools, err := resolve(ctx, nil, 4242003)
	if err != nil || len(bound) != 1 || bound[0].ConnectionID != "c-active" || bound[0].AuthorityRevision != 3 {
		t.Fatalf("bound %+v err %v", bound, err)
	}
	want := []string{"tg/get_messages", "tg/get_my_identity", "tg/list_dialogs", "tg/list_folders", "tg/list_topics", "tg/search_messages"}
	if !slices.Equal(tools, want) {
		t.Fatalf("tools %v, want %v", tools, want)
	}
	for name, set := range map[string]func(){
		"external tools off": func() { flags = connector.Flags{ExternalTools: false, Servers: map[string]bool{"tg": true}} },
		"server off":         func() { flags = connector.Flags{ExternalTools: true, Servers: map[string]bool{"tg": false}} },
		"flags unreadable": func() {
			flags, flagErr = connector.Flags{ExternalTools: true, Servers: map[string]bool{"tg": true}}, errors.New("bad flag")
		},
	} {
		flags, flagErr = connector.Flags{ExternalTools: true, Servers: map[string]bool{"tg": true}}, nil
		set()
		bound, tools, err := resolve(ctx, nil, 4242003)
		if err != nil || len(bound) != 0 || len(tools) != 0 {
			t.Fatalf("%s: bound %v tools %v err %v", name, bound, tools, err)
		}
	}
	flags, flagErr = connector.Flags{ExternalTools: true, Servers: map[string]bool{"tg": true}}, nil
	lister.err = errors.New("disk")
	if _, _, err := resolve(ctx, nil, 4242003); !errors.Is(err, jobs.ErrStoreFault) {
		t.Fatalf("store fault: err = %v", err)
	}
}

type paFakeLister struct {
	conns []connection.Connection
	err   error
}

func (l *paFakeLister) ListPAConnectionsTx(context.Context, *sql.Tx, int64) ([]connection.Connection, error) {
	return l.conns, l.err
}

// paE2E drives the wired PA runtime over its HTTP routes as Carol does:
// webhook updates, the Mini App and the OAuth pages.
type paE2E struct {
	t    *testing.T
	f    *paToolsFakes
	conn *sql.DB
	sent *paSendRecorder
	rt   *Runtime
	mux  *chi.Mux
	user int64
	upd  int64
	// server is the server toCard connects: "tg" unless set.
	server string
}

func newPAE2E(t *testing.T) *paE2E {
	t.Helper()
	const carol = 4242003
	e := &paE2E{t: t, user: carol, upd: 7000}
	e.f = fakePAServerNet(t, carol)
	var store *db.Store
	store, e.conn = paTestStoreConn(t)
	e.sent = recordPASends(t)
	enablePAToolsEnv(t)
	t.Setenv("PA_EXTERNAL_TOOLS_ENABLED", "true")
	_, e.rt = buildEnabledPA(t, store)
	e.mux = chi.NewRouter()
	e.rt.Mount(e.mux)
	return e
}

func (e *paE2E) send(kind, payload string) {
	e.t.Helper()
	e.upd++
	if code := postPAWebhook(e.mux, fmt.Sprintf(`{"update_id":%d,%q:%s}`, e.upd, kind, payload)); code != http.StatusOK {
		e.t.Fatalf("%s update: status %d", kind, code)
	}
	// A write path's dispatch after the commit first: it ends by starting
	// a delivery, which the wait below then covers.
	e.rt.writes.wait()
	e.rt.loop.WaitDeliveries()
	e.rt.tools.commands.Wait()
	e.rt.loop.WaitDeliveries()
}

func (e *paE2E) text(s string) {
	e.t.Helper()
	e.send("message", fmt.Sprintf(`{"message_id":7,"date":1,"text":%q,`+
		`"from":{"id":%d,"is_bot":false,"first_name":"Carol"},"chat":{"id":%d,"type":"private"}}`, s, e.user, e.user))
}

func (e *paE2E) press(data string) {
	e.t.Helper()
	e.send("callback_query", fmt.Sprintf(`{"id":"cb","data":%q,"from":{"id":%d,"is_bot":false},`+
		`"message":{"message_id":9,"date":1,"chat":{"id":%d,"type":"private"}}}`, data, e.user, e.user))
}

func (e *paE2E) last() paSend {
	e.t.Helper()
	got := e.sent.get()
	if len(got) == 0 {
		e.t.Fatal("nothing sent")
	}
	return got[len(got)-1]
}

func (e *paE2E) do(method, path, ctype, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, req)
	return w
}

// consent accepts the data-flow consent: linking commands need it.
func (e *paE2E) consent() {
	e.t.Helper()
	e.text("hello")
	var button string
	if err := e.conn.QueryRowContext(context.Background(), `SELECT id FROM pa_callbacks WHERE principal = $1`, e.user).Scan(&button); err != nil {
		e.t.Fatal(err)
	}
	e.press(button)
}

// toCard runs /connect tg through the Mini App, the authorization server
// and the handoff page, and returns the confirm card.
func (e *paE2E) toCard() paSend {
	t := e.t
	t.Helper()
	text, last, do := e.text, e.last, e.do
	sent, f, carol := e.sent, e.f, e.user
	// /connect tg: the web_app button carries the link token.
	server := e.server
	if server == "" {
		server = "tg"
	}
	text("/connect " + server)
	app := last()
	// Exactly <base>/pa/link/app?link=<43-char token>: the recorder also ran
	// it through a real output.Sender's checks (checkWebAppURL).
	wantApp := regexp.MustCompile(`^` + regexp.QuoteMeta(testPABaseURL+linking.AppPath) + `\?link=[A-Za-z0-9_-]{43}$`)
	if r := sent.refusals(); len(r) != 0 || sent.real == nil {
		t.Fatalf("the real sender refused the connect button (%v), or none was built", r)
	}
	appURL, err := url.Parse(app.webApp)
	if err != nil || app.chat != carol || !wantApp.MatchString(app.webApp) {
		t.Fatalf("connect button %+v", app)
	}
	begin, _ := json.Marshal(map[string]string{"init_data": paSignInitData(carol, ""), "link": appURL.Query().Get("link")})
	w := do(http.MethodPost, linking.BeginPath, "application/json", string(begin))
	var authz struct {
		URL string `json:"url"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &authz) != nil {
		t.Fatalf("begin: %d %s", w.Code, w.Body.String())
	}
	cb := f.as.authorize(t, authz.URL)
	w = do(http.MethodGet, "/pa/oauth/callback/"+server+"?"+cb.Encode(), "", "")
	m := paHandoffField.FindStringSubmatch(w.Body.String())
	if w.Code != http.StatusOK || m == nil {
		t.Fatalf("callback: %d", w.Code)
	}
	w = do(http.MethodPost, linking.HandoffPath, "application/x-www-form-urlencoded", url.Values{"handoff": {m[1]}}.Encode())
	m = paStartApp.FindStringSubmatch(w.Body.String())
	if w.Code != http.StatusOK || m == nil {
		t.Fatalf("handoff: %d", w.Code)
	}
	complete, _ := json.Marshal(map[string]string{"init_data": paSignInitData(carol, m[1])})
	if w := do(http.MethodPost, linking.CompletePath, "application/json", string(complete)); w.Code != http.StatusOK {
		t.Fatalf("complete: %d %s", w.Code, w.Body.String())
	}
	card := last()
	if len(card.buttons) != 2 || !strings.HasPrefix(card.buttons[0], "pa:lc:") {
		t.Fatalf("confirm card %+v", card)
	}
	return card
}

// TestPATools_ConnectDispatchDisconnect is the wired path end to end over
// the HTTP routes, with the authorization server and the MCP endpoint
// faked: /connect tg, the OAuth round trip and the confirm card; a run
// claimed with the tg tools bound, a tool call dispatched through the
// executor and audited; then /disconnect tg revoking at the server.
func TestPATools_ConnectDispatchDisconnect(t *testing.T) {
	e := newPAE2E(t)
	ctx := context.Background()
	f, conn, rt, mux, carol := e.f, e.conn, e.rt, e.mux, e.user
	text, press, last := e.text, e.press, e.last
	e.consent()
	card := e.toCard()
	press(card.buttons[0])
	if got := last().text; got != safetext.ServerText(safetext.TextConnected).String() {
		t.Fatalf("after confirm: %q", got)
	}
	conns, err := rt.Connections().List(ctx, carol)
	if err != nil || len(conns) != 1 || conns[0].State != connection.StateActive || conns[0].AccountID != "telegram:4242003" {
		t.Fatalf("connections %+v err %v", conns, err)
	}

	// A run claimed now has the tg read tools and the connection bound.
	text("what is in my dialogs")
	iss, err := localjwt.NewIssuer([]byte(testPASigningKey), testPABaseURL)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := iss.Mint(localjwt.Claims{
		Subject: "pool:main", Audience: []string{localjwt.PoolAudience}, Jti: "pool-jti-tools",
		OriginalIssuedAt: time.Now().Add(-time.Minute).Unix(),
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	post := func(route, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	w := post(pa.RouteClaim, pool, "")
	var claim struct {
		Token   string   `json:"token"`
		ToolSet []string `json:"tool_set"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &claim) != nil || claim.Token == "" {
		t.Fatalf("claim: %d %s", w.Code, w.Body.String())
	}
	if !slices.Contains(claim.ToolSet, "tg/list_dialogs") {
		t.Fatalf("tool set %v", claim.ToolSet)
	}
	call, _ := json.Marshal(map[string]any{"server": "tg", "tool": "list_dialogs", "connection_id": conns[0].ID, "arguments": map[string]any{}})
	w = post(connector.RouteTool, claim.Token, string(call))
	var res struct {
		Status string `json:"status"`
		Output string `json:"output"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Status != "ok" {
		t.Fatalf("tool call: %d %s", w.Code, w.Body.String())
	}
	at := f.as.issued[len(f.as.issued)-1]
	if calls := f.mcp.got(); !slices.Contains(calls, "list_dialogs "+at) {
		t.Fatalf("MCP calls %v, want list_dialogs with the issued token", calls)
	}
	var audited int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE tool_name = ? AND call_path = ?`,
		connector.AuditToolPrefix+"tg/list_dialogs", connector.AuditCallPath).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if audited == 0 {
		t.Fatal("the tool call was not audited")
	}

	// /disconnect tg revokes locally and at the server.
	text("/disconnect tg")
	if got := last().text; got != safetext.ServerText(safetext.TextDisconnected).String() {
		t.Fatalf("after /disconnect: %q", got)
	}
	if rv := f.revoker.got(); len(rv) == 0 || !slices.ContainsFunc(rv, func(s string) bool { return strings.HasPrefix(s, "tg ") }) {
		t.Fatalf("revocations %v", rv)
	}
	conns, err = rt.Connections().List(ctx, carol)
	if err != nil || len(conns) != 1 || conns[0].State != connection.StateRevoked {
		t.Fatalf("after /disconnect: %+v err %v", conns, err)
	}
}

// TestPATools_ConsentLossBeforeConfirm: Carol runs /connect tg and gets the
// confirm card, then sends /forget or /consent withdraw before pressing
// Confirm. The press links nothing: there is no active connection, the
// pending one is failed with its stored tokens wiped, and the tokens the
// authorization server issued are revoked there.
func TestPATools_ConsentLossBeforeConfirm(t *testing.T) {
	for _, cmd := range []string{"/forget", "/consent withdraw"} {
		t.Run(cmd, func(t *testing.T) {
			e := newPAE2E(t)
			ctx := context.Background()
			e.consent()
			card := e.toCard()
			e.text(cmd)
			e.press(card.buttons[0])
			if got := e.last().text; got == safetext.ServerText(safetext.TextConnected).String() {
				t.Fatalf("after %s the press connected", cmd)
			}
			conns, err := e.rt.Connections().List(ctx, e.user)
			if err != nil || len(conns) != 1 || conns[0].State != connection.StateFailed {
				t.Fatalf("after %s and the press: %+v err %v", cmd, conns, err)
			}
			var sealed []byte
			if err := e.conn.QueryRowContext(ctx, `SELECT sealed_tokens FROM pa_connections WHERE id = ?`, conns[0].ID).Scan(&sealed); err != nil || len(sealed) != 0 {
				t.Fatalf("stored tokens left: %d bytes (%v)", len(sealed), err)
			}
			at := e.f.as.issued[len(e.f.as.issued)-1]
			if rv := e.f.revoker.got(); !slices.ContainsFunc(rv, func(s string) bool { return strings.Contains(s, at) }) {
				t.Fatalf("the issued access token was not revoked: %v", rv)
			}
		})
	}
}

// TestPARuntime_StartRunsDispatcher: with tools on, Start runs the wired
// dispatcher's pin refresh loop at PinRefreshInterval on Start's context,
// and Shutdown waits for it to return; with every server off it never runs.
func TestPARuntime_StartRunsDispatcher(t *testing.T) {
	type run struct {
		d     *connector.Dispatcher
		every time.Duration
	}
	started := make(chan run, 4)
	returned := make(chan struct{}, 4)
	prev := runPADispatcher
	runPADispatcher = func(ctx context.Context, d *connector.Dispatcher, every time.Duration) {
		started <- run{d, every}
		<-ctx.Done()
		returned <- struct{}{}
	}
	t.Cleanup(func() { runPADispatcher = prev })
	fakePAServerNet(t, 4242003)

	_, off := buildEnabledPA(t, paTestStore(t))
	offCtx, offCancel := context.WithCancel(context.Background())
	off.Start(offCtx)
	offCancel()
	off.Shutdown(time.Now().Add(5 * time.Second))
	select {
	case <-started:
		t.Fatal("dispatcher loop ran with every server off")
	default:
	}

	enablePAToolsEnv(t)
	_, on := buildEnabledPA(t, paTestStore(t))
	ctx, cancel := context.WithCancel(context.Background())
	on.Start(ctx)
	select {
	case got := <-started:
		if got.d == nil || got.d != on.dispatcher || got.every != connector.PinRefreshInterval {
			t.Fatalf("dispatcher loop ran with %p every %v, want %p every %v", got.d, got.every, on.dispatcher, connector.PinRefreshInterval)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not run the dispatcher loop")
	}
	select {
	case <-returned:
		t.Fatal("dispatcher loop returned before its context ended")
	default:
	}
	cancel()
	on.Shutdown(time.Now().Add(5 * time.Second))
	select {
	case <-returned:
	default:
		t.Fatal("Shutdown returned before the dispatcher loop did")
	}
}

// TestWirePARevokers: with a connection manager, the web account handlers
// and the MCP server both get it as their PA revoker; with none (no server
// enabled) both stay a nil interface, never a typed-nil *connection.Manager.
func TestWirePARevokers(t *testing.T) {
	fakePAServerNet(t, 4242003)
	check := func(name string, c *Connections, want *connection.Manager) {
		t.Helper()
		account, srv := &web.AccountHandlers{}, &mcpapp.Server{}
		WirePARevokers(c, account, srv)
		if want == nil {
			if account.PARevoker != nil || srv.PARevoker != nil {
				t.Fatalf("%s: revokers set to %#v / %#v, want nil interfaces", name, account.PARevoker, srv.PARevoker)
			}
			return
		}
		a, aok := account.PARevoker.(*connection.Manager)
		m, mok := srv.PARevoker.(*connection.Manager)
		if !aok || !mok || a != want || m != want {
			t.Fatalf("%s: revokers %#v / %#v, want the manager %p", name, account.PARevoker, srv.PARevoker, want)
		}
	}
	check("no connections", nil, nil)
	check("empty connections", &Connections{}, nil)
	enablePAToolsEnv(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	conns, err := BuildConnections(cfg, paTestStore(t))
	if err != nil || conns == nil {
		t.Fatalf("BuildConnections: %v, %v", conns, err)
	}
	check("connections", conns, conns.Manager)
}

// TestBuildConnections_RevokesWithPADisabled: the server builds the
// connection manager with PA_ENABLED=false (the PA loop lives in
// cmd/pa-server), and deleting an account through it revokes the provider
// tokens a connection holds. Without it, account deletion would stop
// revoking them after the cutover.
func TestBuildConnections_RevokesWithPADisabled(t *testing.T) {
	const carol = 4242003
	f := fakePAServerNet(t, carol)
	enablePAToolsEnv(t)
	t.Setenv("PA_ENABLED", "false")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PAEnabled {
		t.Fatal("PA_ENABLED=false loaded as enabled")
	}
	store := paTestStore(t)
	if rt, err := BuildPA(context.Background(), cfg, store, localjwt.NewRevocationCache(store, time.Second), nil, nil); rt != nil || err != nil {
		t.Fatalf("BuildPA with PA off: %v, %v, want nil nil", rt, err)
	}
	conns, err := BuildConnections(cfg, store)
	if err != nil || conns == nil || conns.Manager == nil {
		t.Fatalf("BuildConnections with PA off: %v, %v", conns, err)
	}
	account, srv := &web.AccountHandlers{}, &mcpapp.Server{}
	WirePARevokers(conns, account, srv)
	if account.PARevoker == nil || srv.PARevoker == nil {
		t.Fatal("revokers not wired with PA off")
	}

	// A connection that holds tokens.
	ctx := context.Background()
	c, err := conns.Manager.Begin(ctx, carol, connection.ServerTG)
	if err != nil {
		t.Fatal(err)
	}
	if c, err = conns.Manager.StartOAuth(ctx, carol, c.ID, c.AuthorityRevision); err != nil {
		t.Fatal(err)
	}
	if c, err = conns.Manager.StoreAuthorizationCode(ctx, carol, c.ID, c.AuthorityRevision, connection.NewSecret("fake-code")); err != nil {
		t.Fatal(err)
	}
	tokens := `{"access_token":"fake-at-held","token_type":"Bearer","expires_in":3600,` +
		`"refresh_token":"fake-rt-held","scope":"` + paTGScope + `"}`
	if _, err = conns.Manager.CompleteExchange(ctx, carol, c.ID, c.AuthorityRevision, "fake-account", []byte(tokens)); err != nil {
		t.Fatal(err)
	}

	// What the account handlers and the MCP delete tool call per principal
	// (db.Store.RevokeAccountPATokens), through both wired fields.
	for name, r := range map[string]db.PATokenRevoker{"account": account.PARevoker, "mcp": srv.PARevoker} {
		if err := r.RevokeHeldTokens(ctx, carol); err != nil {
			t.Fatalf("%s revoker: %v", name, err)
		}
	}
	if rv := f.revoker.got(); !slices.ContainsFunc(rv, func(s string) bool { return strings.Contains(s, "fake-at-held") }) {
		t.Fatalf("revocations %v, want the held access token revoked at the provider", rv)
	}
}

// TestBuildConnections_Config: no server enabled is nil (nothing could have
// been connected); an enabled server without its registration refuses
// startup rather than returning a nil manager.
func TestBuildConnections_Config(t *testing.T) {
	fakePAServerNet(t, 4242003)
	enablePAToolsEnv(t)
	t.Setenv("PA_ENABLED", "false")
	t.Setenv("PA_SERVER_TG_ENABLED", "false")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c, err := BuildConnections(cfg, paTestStore(t)); c != nil || err != nil {
		t.Fatalf("no server enabled: %v, %v, want nil nil", c, err)
	}
	t.Setenv("PA_SERVER_TG_ENABLED", "true")
	t.Setenv("PA_SERVER_TG_CLIENT_ID", "")
	if c, err := BuildConnections(cfg, paTestStore(t)); c != nil || err == nil {
		t.Fatalf("enabled server without a client id: %v, %v, want an error", c, err)
	}
}

// paTGScope is tg's canonical scope, which a refresh response must carry.
var paTGScope, _ = connection.CanonicalScope(connection.ServerTG)

// TestPATools_RefreshOnRejectedToken (#1318 slice C2b): the server's
// refresh-token grant reaches the connection manager through
// newPAServerNet and the per-server dispatch. A 401 on tools/list is
// answered by one refresh and one retry with the refreshed token.
func TestPATools_RefreshOnRejectedToken(t *testing.T) {
	e := newPAE2E(t)
	ctx := context.Background()
	f, rt, mux, carol := e.f, e.rt, e.mux, e.user
	e.consent()
	card := e.toCard()
	e.press(card.buttons[0])
	conns, err := rt.Connections().List(ctx, carol)
	if err != nil || len(conns) != 1 || conns[0].State != connection.StateActive {
		t.Fatalf("connections %+v err %v", conns, err)
	}
	issued := f.as.issued[len(f.as.issued)-1]
	f.mcp.mu.Lock()
	f.mcp.reject = map[string]bool{issued: true}
	f.mcp.mu.Unlock()

	e.text("what is in my dialogs")
	iss, err := localjwt.NewIssuer([]byte(testPASigningKey), testPABaseURL)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := iss.Mint(localjwt.Claims{
		Subject: "pool:main", Audience: []string{localjwt.PoolAudience}, Jti: "pool-jti-refresh",
		OriginalIssuedAt: time.Now().Add(-time.Minute).Unix(),
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	post := func(route, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	w := post(pa.RouteClaim, pool, "")
	var claim struct {
		Token string `json:"token"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &claim) != nil || claim.Token == "" {
		t.Fatalf("claim: %d %s", w.Code, w.Body.String())
	}
	call, _ := json.Marshal(map[string]any{"server": "tg", "tool": "list_dialogs", "connection_id": conns[0].ID, "arguments": map[string]any{}})
	w = post(connector.RouteTool, claim.Token, string(call))
	if w.Code != http.StatusOK {
		t.Fatalf("tool call after a 401: %d %s", w.Code, w.Body.String())
	}
	f.mcp.mu.Lock()
	lists := slices.Clone(f.mcp.lists)
	f.mcp.mu.Unlock()
	if n := f.refreshes.Load(); n != 1 || !slices.Equal(lists, []string{issued, "fake-at-refreshed"}) {
		t.Fatalf("refreshes %d, tools/list bearers %v; want one refresh and a retry with the refreshed token", n, lists)
	}
	if calls := f.mcp.got(); !slices.Contains(calls, "list_dialogs fake-at-refreshed") {
		t.Fatalf("MCP calls %v, want list_dialogs with the refreshed token", calls)
	}
}

// TestNewPAServerNet_CarriesRefresh: the production builder hands the
// OAuth client's refresh-token grant on; without it no connection would
// ever refresh.
func TestNewPAServerNet_CarriesRefresh(t *testing.T) {
	n, err := newPAServerNet(config.PAServer{
		Name: connection.ServerTG, ClientID: "client-x",
		TokenEndpoint: "https://as.example.test/token", RevocationEndpoint: "https://as.example.test/revoke",
		Resource: "https://mcp.example.test/mcp", AllowedHosts: []string{"as.example.test", "mcp.example.test"},
		MCPURL: "https://mcp.example.test/mcp",
	})
	if err != nil {
		t.Fatalf("newPAServerNet: %v", err)
	}
	if n.Refresh == nil || n.Revoker == nil || n.Tokens == nil || n.Endpoint == nil {
		t.Fatalf("server net %+v: a client is missing", n)
	}
}

// TestPARefreshers: a server without a refresh client fails the refresh,
// never answers it.
func TestPARefreshers(t *testing.T) {
	r := paRefreshers{}
	if _, err := r.Refresh(context.Background(), connection.ServerTG, connection.NewSecret("fake-rt")); err == nil {
		t.Fatal("refresh without a client succeeded")
	}
	r[connection.ServerTG] = func(context.Context, connection.Server, connection.Secret) ([]byte, error) { return []byte("ok"), nil }
	if b, err := r.Refresh(context.Background(), connection.ServerTG, connection.NewSecret("fake-rt")); err != nil || string(b) != "ok" {
		t.Fatalf("refresh %q %v", b, err)
	}
}

// enableSelfIssuedTGEnv points the tg server at this process's own
// authorization server, as preview does: the issuer is PUBLIC_BASE_URL and
// the endpoints are the ones oauth.MetadataDocument publishes.
func enableSelfIssuedTGEnv(t *testing.T) {
	t.Helper()
	enablePAToolsEnv(t)
	for k, v := range map[string]string{
		"PA_SERVER_TG_ISSUER":                 testPABaseURL,
		"PA_SERVER_TG_AUTHORIZATION_ENDPOINT": testPABaseURL + "/oauth/authorize",
		"PA_SERVER_TG_TOKEN_ENDPOINT":         testPABaseURL + "/oauth/token",
		"PA_SERVER_TG_REVOCATION_ENDPOINT":    testPABaseURL + "/oauth/revoke",
		"PA_SERVER_TG_ALLOWED_HOSTS":          "tg.example,mcp.tg.example.test",
	} {
		t.Setenv(k, v)
	}
}

// TestBuildPA_SelfIssuerMetadataInProcess: when the tg server's issuer is
// this process's own authorization server, startup reads the metadata this
// process publishes instead of fetching its public URL, which answers 503
// while a Recreate rollout starts the only pod (gitops#2961). The fake AS
// answers 503 to every metadata request, so a fetch would refuse the start.
func TestBuildPA_SelfIssuerMetadataInProcess(t *testing.T) {
	f := fakePAServerNet(t, 4242003)
	f.as.status = http.StatusServiceUnavailable
	enableSelfIssuedTGEnv(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := BuildPA(context.Background(), cfg, paTestStore(t), localjwt.NewRevocationCache(paTestStore(t), localjwt.DefaultRevocationCacheTTL), nil, nil)
	if err != nil || rt == nil || rt.tools == nil {
		t.Fatalf("BuildPA with a self-issued tg server = %v, %v; want the tools runtime built without a fetch", rt, err)
	}
}

// TestBuildPA_SelfIssuerMetadataStillChecked: the in-process document goes
// through the same comparisons, so a configured endpoint this server does
// not publish still refuses startup and names the variable.
func TestBuildPA_SelfIssuerMetadataStillChecked(t *testing.T) {
	for _, tc := range []struct{ env, want string }{
		{"PA_SERVER_TG_AUTHORIZATION_ENDPOINT", "PA_SERVER_TG_AUTHORIZATION_ENDPOINT"},
		{"PA_SERVER_TG_TOKEN_ENDPOINT", "PA_SERVER_TG_TOKEN_ENDPOINT"},
		{"PA_SERVER_TG_REVOCATION_ENDPOINT", "PA_SERVER_TG_REVOCATION_ENDPOINT"},
	} {
		t.Run(tc.env, func(t *testing.T) {
			fakePAServerNet(t, 4242003)
			enableSelfIssuedTGEnv(t)
			t.Setenv(tc.env, testPABaseURL+"/other")
			cfg, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			rt, err := BuildPA(context.Background(), cfg, paTestStore(t), localjwt.NewRevocationCache(paTestStore(t), localjwt.DefaultRevocationCacheTTL), nil, nil)
			if err == nil || rt != nil || !errors.Is(err, errPAMetadataMismatch) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("BuildPA = %v, %v; want errPAMetadataMismatch naming %s", rt, err, tc.want)
			}
		})
	}
}

// TestPASelfIssuer: only AUTH_MODE=local-jwt mounts this process's OAuth
// server, so only then is PUBLIC_BASE_URL a self issuer.
func TestPASelfIssuer(t *testing.T) {
	for _, tc := range []struct {
		mode, base, want string
	}{
		{"local-jwt", "https://tg.example", "https://tg.example"},
		{"LOCAL-JWT", "https://tg.example/", "https://tg.example"},
		{"shared-hmac", "https://tg.example", ""},
		{"local-dev", "https://tg.example", ""},
	} {
		if got := paSelfIssuer(&config.Config{AuthMode: tc.mode, PublicBaseURL: tc.base}); got != tc.want {
			t.Errorf("paSelfIssuer(%s, %s) = %q, want %q", tc.mode, tc.base, got, tc.want)
		}
	}
	if got := paSelfIssuer(nil); got != "" {
		t.Errorf("paSelfIssuer(nil) = %q", got)
	}
}

// TestS2A8_StartRunsTheAuditEventSweep: the runtime that serves writes
// runs the sweep that moves queued permission and approval events into the
// audit chain. A queued event of a principal with a users row is in that
// principal's chain, and off the queue, soon after Start.
func TestS2A8_StartRunsTheAuditEventSweep(t *testing.T) {
	fakePAServerNet(t, 4242003)
	enablePAToolsEnv(t)
	store, conn := paTestStoreConn(t)
	_, on := buildEnabledPA(t, store)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	user, err := store.EnsureUserByTelegramID(ctx, 4242001, "alice", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO pa_audit_events(principal, kind, subject, server, tool, connection_id, authority_revision, reason, created_at_ms)
		VALUES(4242001, 'permission_revoked', 'prm_1', 'alice', 'alice_set_volume', 'pac_1', 5, 'by_principal', 1000)`); err != nil {
		t.Fatal(err)
	}
	on.Start(ctx)
	deadline := time.Now().Add(5 * time.Second)
	var status, record string
	for {
		err := conn.QueryRowContext(ctx, `SELECT status, peer_redacted FROM audit_logs WHERE user_id = $1 AND tool_name = 'pa:alice/alice_set_volume'`, user).Scan(&status, &record)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("the queued event did not reach the audit chain: Start runs no audit event sweep")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if want := "pa-event/v1 event=permission_revoked principal=4242001 server=alice tool=alice_set_volume conn=pac_1 rev=5 permission=prm_1 approval=- args=- reason=by_principal at=1000"; status != "permission_revoked" || record != want {
		t.Fatalf("audit row %q %q, want permission_revoked %q", status, record, want)
	}
	var queued int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM pa_audit_events`).Scan(&queued); err != nil || queued != 0 {
		t.Fatalf("%d events still queued, %v", queued, err)
	}
	cancel()
	on.Shutdown(time.Now().Add(5 * time.Second))
}
