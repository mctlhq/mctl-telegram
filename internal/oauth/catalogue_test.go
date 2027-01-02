package oauth

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
)

// Placeholder ids in the shape of a Cloudflare portal's admin registration.
const (
	catalogueClientID   = "https://portal.example.test/oauth/client-metadata/00000000/1/tg/shared"
	otherPortalClientID = "https://portal.example.test/oauth/client-metadata/00000000/2/mcp/shared"
	catalogueAdmin      = int64(500100101)
	catalogueNonAdmin   = int64(555000111)
)

func catalogueDoc(id string) cimd.Document {
	return cimd.Document{ClientID: id, ClientName: "Example Portal",
		RedirectURIs: []string{sharedTenantCallbackURL}, AuthMethod: cimd.AuthMethodNone}
}

func newCatalogueServer(t *testing.T, opts ...func(*Config)) (*Server, *mockRouter) {
	t.Helper()
	stub := &stubCIMD{}
	stub.set(catalogueDoc(catalogueClientID), nil)
	all := append([]func(*Config){withCIMD(stub), func(c *Config) {
		c.CIMDCatalogueClientID = catalogueClientID
	}}, opts...)
	srv := newTestServer(t, all...)
	mux := newMockRouter()
	srv.Register(mux)
	return srv, mux
}

// catalogueCode signs the fake identity in as the catalogue client and
// returns the code and its PKCE verifier. No Telegram session is seeded.
func catalogueCode(t *testing.T, mux *mockRouter) (code, verifier string) {
	t.Helper()
	verifier, challenge := pkceVerifierAndChallenge()
	state := stateFromAuthorizeFor(t, mux, challenge, catalogueClientID, sharedTenantCallbackURL)
	loc := authCodeRedirect(t, callbackWithState(t, mux, state))
	code = loc.Query().Get("code")
	if code == "" {
		t.Fatalf("no code in %s", loc)
	}
	return code, verifier
}

func catalogueExchange(t *testing.T, mux *mockRouter, code, verifier string) *httptest.ResponseRecorder {
	t.Helper()
	return doTokenRequest(t, mux, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"client_id": {catalogueClientID}, "redirect_uri": {sharedTenantCallbackURL}, "code_verifier": {verifier}})
}

func catalogueRefresh(t *testing.T, mux *mockRouter, refreshTok string) *httptest.ResponseRecorder {
	t.Helper()
	return doTokenRequest(t, mux, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshTok},
		"client_id": {catalogueClientID}})
}

// assertCatalogueResponse checks a token response and its access token.
func assertCatalogueResponse(t *testing.T, rec *httptest.ResponseRecorder) (access, refresh string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("token = %d %s", rec.Code, rec.Body.String())
	}
	if got := jsonField(t, rec.Body.Bytes(), "scope"); got != catalogueScope {
		t.Fatalf("response scope = %q, want %q", got, catalogueScope)
	}
	access = jsonField(t, rec.Body.Bytes(), "access_token")
	c := claimsOf(t, access)
	if c.Profile != toolprofile.CatalogueOnly || !slices.Equal(c.Scopes, []string{catalogueScope}) || len(c.Groups) != 0 {
		t.Fatalf("claims prf=%q scopes=%v groups=%v, want a catalogue grant", c.Profile, c.Scopes, c.Groups)
	}
	return access, jsonField(t, rec.Body.Bytes(), "refresh_token")
}

func assertStoredCatalogue(t *testing.T, srv *Server, refreshTok string) *db.RefreshToken {
	t.Helper()
	rt, err := srv.store.LookupRefreshToken(context.Background(), refreshTok)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if rt.Scope != catalogueScope {
		t.Fatalf("stored scope = %q, want %q", rt.Scope, catalogueScope)
	}
	return rt
}

func TestCatalogue_FullFlow(t *testing.T) {
	// Every binding and ceiling a catalogue grant must override, and the
	// refuse policy that must not lock the catalogue client out.
	srv, mux := newCatalogueServer(t, func(c *Config) {
		c.CIMDUnmappedPolicy = CIMDPolicyRefuse
		c.ClientProfiles = toolprofile.Bindings{
			ByClientID:             map[string]string{catalogueClientID: toolprofile.CoreReply},
			ByRedirectURI:          map[string]string{sharedTenantCallbackURL: toolprofile.CoreReadonly},
			ScopeCeilingByClientID: map[string][]string{catalogueClientID: {"telegram:dialogs:read"}},
		}
		c.EndpointScopeCeiling = []string{"telegram:dialogs:read"}
	})

	code, verifier := catalogueCode(t, mux)
	access, refresh := assertCatalogueResponse(t, catalogueExchange(t, mux, code, verifier))
	assertStoredCatalogue(t, srv, refresh)

	// Every route behind auth.Middleware refuses the token; only the MCP
	// middleware admits it.
	provider, err := localjwt.NewProvider(srv.store, localjwt.ProviderConfig{Secret: testJWTSecret, ExpectedIssuer: testIssuer})
	if err != nil {
		t.Fatal(err)
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for name, tc := range map[string]struct {
		h    http.Handler
		want int
	}{
		"api": {auth.Middleware(provider, true, nil, auth.ResourceMetadata{})(ok), http.StatusForbidden},
		"mcp": {auth.MCPMiddleware(provider, true, nil, auth.ResourceMetadata{})(ok), http.StatusOK},
	} {
		req := httptest.NewRequest("GET", "/api/account", nil)
		req.Header.Set("Authorization", "Bearer "+access)
		rec := httptest.NewRecorder()
		tc.h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s route = %d %s, want %d", name, rec.Code, rec.Body.String(), tc.want)
		}
	}

	_, next := assertCatalogueResponse(t, catalogueRefresh(t, mux, refresh))
	assertStoredCatalogue(t, srv, next)
	_, replayed := assertCatalogueResponse(t, catalogueRefresh(t, mux, refresh))
	if replayed != next {
		t.Fatal("grace replay did not return the successor")
	}
}

// A non-admin gets no code, and no user row is created for them.
func TestCatalogue_NonAdminRefused(t *testing.T) {
	srv, mux := newCatalogueServer(t, nonAdminIsClient)
	assertNonAdminRefused(t, srv, mux)
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.codes) != 0 {
		t.Fatalf("%d auth codes issued", len(srv.codes))
	}
}

func nonAdminIsClient(c *Config) {
	c.ClientTelegramIDs = map[int64]bool{catalogueNonAdmin: true}
	c.AutoApproveClients = true
}

func assertNonAdminRefused(t *testing.T, srv *Server, mux *mockRouter) {
	t.Helper()
	authFake(srv).identity.TelegramID = catalogueNonAdmin
	_, challenge := pkceVerifierAndChallenge()
	state := stateFromAuthorizeFor(t, mux, challenge, catalogueClientID, sharedTenantCallbackURL)
	rec := callbackWithState(t, mux, state)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "code=") || rec.Header().Get("Location") != "" {
		t.Fatalf("non-admin callback = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := srv.store.UserIDByTelegramID(context.Background(), catalogueNonAdmin); !errors.Is(err, db.ErrUserNotFound) {
		t.Fatalf("user lookup err = %v, want ErrUserNotFound", err)
	}
}

// With OAuth state in the database, the exchange reads client_id and
// redirect_uri back from the stored code, and no code is stored for a
// non-admin. Postgres only: SQLite has no OAuth state tables.
func TestCatalogue_PostgresOAuthState(t *testing.T) {
	store := newPostgresOAuthStore(t)
	stub := &stubCIMD{}
	stub.set(catalogueDoc(catalogueClientID), nil)
	cfg := Config{
		Issuer: testIssuer, JWTSecret: testJWTSecret, TelegramOIDC: newFakeAuthenticator(),
		AdminTelegramIDs: map[int64]bool{catalogueAdmin: true},
		AccessTokenTTL:   time.Hour, CodeTTL: time.Minute, UseDBForOAuth: true,
		CIMDCatalogueClientID: catalogueClientID,
	}
	withCIMD(stub)(&cfg)
	nonAdminIsClient(&cfg)
	srv, err := New(context.Background(), cfg, store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	mux := newMockRouter()
	srv.Register(mux)

	code, verifier := catalogueCode(t, mux)
	_, refresh := assertCatalogueResponse(t, catalogueExchange(t, mux, code, verifier))
	assertStoredCatalogue(t, srv, refresh)
	assertCatalogueResponse(t, catalogueRefresh(t, mux, refresh))

	assertNonAdminRefused(t, srv, mux)
	var codes int
	if err := store.DB.QueryRow(`SELECT COUNT(*) FROM oauth_auth_codes`).Scan(&codes); err != nil {
		t.Fatalf("count auth codes: %v", err)
	}
	if codes != 0 {
		t.Fatalf("%d auth codes stored", codes)
	}
}

// Removing the identity from the admin list refuses the pending code.
func TestCatalogue_DemotedAdminExchangeRefused(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	code, verifier := catalogueCode(t, mux)
	srv.cfg.AdminTelegramIDs = map[int64]bool{}
	assertInvalidGrant(t, catalogueExchange(t, mux, code, verifier))
}

// It refuses the family too, on grace replay and on rotation.
func TestCatalogue_DemotedAdminRefreshRefused(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	first := wideFamily(t, srv)
	_, next := assertCatalogueResponse(t, catalogueRefresh(t, mux, first))
	srv.cfg.AdminTelegramIDs = map[int64]bool{}
	assertInvalidGrant(t, catalogueRefresh(t, mux, first))
	assertInvalidGrant(t, catalogueRefresh(t, mux, next))
}

func assertInvalidGrant(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest || tokenErrorCode(t, rec.Body.String()) != "invalid_grant" {
		t.Fatalf("token = %d %s, want 400 invalid_grant", rec.Code, rec.Body.String())
	}
}

// The invariant holds for every spelling of the shared callback a stored
// family could carry, not only the URL that is admitted today.
func TestCatalogue_EverySpellingIsCatalogueOnly(t *testing.T) {
	for _, uri := range []string{
		sharedTenantCallbackURL,
		"https://OAuth-Callbacks.cloudflareaccess.com/cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com./cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com:443/cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com/other?x=1",
	} {
		if !isCatalogueGrant(catalogueClientID, uri) {
			t.Errorf("uri %q is not a catalogue grant", uri)
		}
	}
}

func TestCatalogue_DemoReviewerRefused(t *testing.T) {
	srv, mux := newCatalogueServer(t, withDemoReviewer, func(c *Config) {
		// Even a demo account listed as an admin is refused.
		c.AdminTelegramIDs = map[int64]bool{c.DemoReviewerTGID: true}
	})
	seedSession(t, srv, srv.cfg.DemoReviewerTGID)
	_, challenge := pkceVerifierAndChallenge()
	q := url.Values{"response_type": {"code"}, "client_id": {catalogueClientID}, "redirect_uri": {sharedTenantCallbackURL},
		"state": {"s"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	rec := httptest.NewRecorder()
	mux.serve("GET", "/oauth/authorize", rec, httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil))
	m := demoStateRE.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no chooser: %d %s", rec.Code, rec.Body.String())
	}
	post := postDemoLogin(mux, m[1], srv.cfg.DemoReviewerUsername, srv.cfg.DemoReviewerPassword)
	if !strings.Contains(post.Body.String(), "cannot authorize this client") {
		t.Fatalf("demo login = %d %s", post.Code, post.Body.String())
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.codes) != 0 {
		t.Fatalf("%d auth codes issued", len(srv.codes))
	}
}

// wideFamily stores a refresh-token family on the shared callback that holds
// real scopes, as one issued before catalogue grants existed would.
func wideFamily(t *testing.T, srv *Server) (refreshTok string) {
	t.Helper()
	ctx := context.Background()
	uid, err := srv.store.EnsureUserByTelegramID(ctx, catalogueAdmin, "", "")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := srv.issueRefreshToken(ctx, time.Now().UTC(), db.RefreshToken{
		FamilyID: "wide-family", UserID: uid, ClientID: catalogueClientID, TelegramID: catalogueAdmin,
		Scope: "telegram:messages:read admin:users", RedirectURI: sharedTenantCallbackURL, RedirectURIKnown: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// Turning the variable off never widens an existing family, on refresh or on
// grace replay.
func TestCatalogue_EnvOffDoesNotWiden(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	srv.cfg.CIMDCatalogueClientID = ""
	first := wideFamily(t, srv)

	_, next := assertCatalogueResponse(t, catalogueRefresh(t, mux, first))
	assertStoredCatalogue(t, srv, next)
	assertCatalogueResponse(t, catalogueRefresh(t, mux, first))
	assertCatalogueResponse(t, catalogueRefresh(t, mux, next))
}

// A build without catalogue grants refreshes such a family by bounding it to
// its stored scope. The stored scope makes that path answer invalid_grant.
func TestCatalogue_OldRefreshPathRefuses(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	code, verifier := catalogueCode(t, mux)
	_, refresh := assertCatalogueResponse(t, catalogueExchange(t, mux, code, verifier))
	rt := assertStoredCatalogue(t, srv, refresh)

	ctx := context.Background()
	groups, scopes, err := srv.ResolveScopes(ctx, rt.TelegramID)
	if err != nil {
		t.Fatal(err)
	}
	_, scopes = boundRefreshGrant(groups, scopes, rt.Scope)
	valid, err := srv.refreshGrantStillValid(ctx, scopes, rt.FamilyID, rt.TelegramID)
	if err != nil || valid || len(scopes) != 0 {
		t.Fatalf("old path: scopes=%v valid=%v err=%v, want a refusal", scopes, valid, err)
	}
}

// The code exchange rechecks the redirect against the configuration.
func TestCatalogue_CodeExchangeRechecksClient(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	code, verifier := catalogueCode(t, mux)
	srv.cfg.CIMDCatalogueClientID = ""
	rec := catalogueExchange(t, mux, code, verifier)
	if rec.Code != http.StatusBadRequest || tokenErrorCode(t, rec.Body.String()) != "invalid_client" {
		t.Fatalf("exchange = %d %s, want 400 invalid_client", rec.Code, rec.Body.String())
	}
}

func TestCatalogue_OnlyTheConfiguredClientAndURI(t *testing.T) {
	s := &Server{cfg: Config{CIMDCatalogueClientID: catalogueClientID}}
	if err := s.validateCIMDRedirect(catalogueDoc(catalogueClientID), sharedTenantCallbackURL); err != nil {
		t.Fatalf("catalogue client refused: %v", err)
	}
	// Another client listing the same callback, such as the portal's own.
	for _, id := range []string{otherPortalClientID, catalogueClientID + "/", strings.ToUpper(catalogueClientID)} {
		if err := s.validateCIMDRedirect(catalogueDoc(id), sharedTenantCallbackURL); !errors.Is(err, errCIMDRefused) {
			t.Errorf("client %q: err = %v, want errCIMDRefused", id, err)
		}
	}
	for _, uri := range []string{
		sharedTenantCallbackURL + "/",
		sharedTenantCallbackURL + "?x=1",
		"http://oauth-callbacks.cloudflareaccess.com/cdn-cgi/access/outbound-oauth-callback",
		"https://OAuth-Callbacks.cloudflareaccess.com/cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com./cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com:443/cdn-cgi/access/outbound-oauth-callback",
		"https://oauth-callbacks.cloudflareaccess.com/other",
	} {
		// Listed by the document, and refused all the same.
		doc := catalogueDoc(catalogueClientID)
		doc.RedirectURIs = []string{uri}
		if err := s.validateCIMDRedirect(doc, uri); !errors.Is(err, errCIMDRefused) {
			t.Errorf("uri %q: err = %v, want errCIMDRefused", uri, err)
		}
	}
	doc := catalogueDoc(catalogueClientID)
	doc.RedirectURIs = []string{"https://portal.example.test/cb"}
	if err := s.validateCIMDRedirect(doc, sharedTenantCallbackURL); !errors.Is(err, errCIMDRefused) {
		t.Errorf("unlisted shared callback: err = %v, want errCIMDRefused", err)
	}
	// With the feature off nothing is admitted, an empty client_id included.
	off := &Server{}
	for _, id := range []string{"", catalogueClientID} {
		if err := off.validateCIMDRedirect(catalogueDoc(id), sharedTenantCallbackURL); !errors.Is(err, errCIMDRefused) {
			t.Errorf("feature off, client %q: err = %v", id, err)
		}
	}
	if isCatalogueGrant(catalogueClientID, "") || isCatalogueGrant("tgmcp_x", sharedTenantCallbackURL) {
		t.Error("isCatalogueGrant matched a grant that is not a CIMD grant on the shared callback")
	}
}

func TestCatalogue_ConfigCannotBindTheProfile(t *testing.T) {
	if _, ok := toolprofile.Lookup(toolprofile.CatalogueOnly); ok {
		t.Fatal("catalogue-only is a registered profile")
	}
	for _, raw := range []string{
		`[{"client_id":"` + catalogueClientID + `","profile":"catalogue-only"}]`,
		`[{"redirect_uri":"https://portal.example.test/cb","profile":"catalogue-only"}]`,
	} {
		if _, err := toolprofile.ParseBindings(raw); err == nil || !strings.Contains(err.Error(), "catalogue-only") {
			t.Errorf("ParseBindings(%s) = %v, want a refusal naming the profile", raw, err)
		}
	}
}

// The Info line is written once per admitted catalogue authorization, and
// the grant opens no connect funnel record.
func TestCatalogue_AdmissionLogged(t *testing.T) {
	var buf bytes.Buffer
	funnel := &grantRecorder{}
	srv, mux := newCatalogueServer(t)
	srv.log = slog.New(slog.NewTextHandler(&buf, nil))
	srv.WithConnectFunnel(funnel)
	code, verifier := catalogueCode(t, mux)
	assertCatalogueResponse(t, catalogueExchange(t, mux, code, verifier))
	if n := strings.Count(buf.String(), "oauth: catalogue authorization admitted"); n != 1 {
		t.Fatalf("admission lines = %d, log: %s", n, buf.String())
	}
	if calls := funnel.snapshot(); len(calls) != 0 {
		t.Fatalf("funnel grants = %v, want none", calls)
	}
}

// Under OAUTH_CIMD_UNMAPPED_POLICY=refuse the catalogue client needs no
// MCP_CLIENT_PROFILES record.
func TestCatalogue_UnmappedRefusePolicyAdmits(t *testing.T) {
	_, mux := newCatalogueServer(t, func(c *Config) { c.CIMDUnmappedPolicy = CIMDPolicyRefuse })
	code, verifier := catalogueCode(t, mux)
	assertCatalogueResponse(t, catalogueExchange(t, mux, code, verifier))
}

// A release without catalogue grants may have rotated a wide family just
// before the upgrade. Replaying the spent parent must not hand back that
// successor with its wide stored scope.
func TestCatalogue_GraceReplayOfAWideSuccessorIsRefused(t *testing.T) {
	srv, mux := newCatalogueServer(t)
	parent := wideFamily(t, srv)
	ctx := context.Background()
	rt, err := srv.store.LookupRefreshToken(ctx, parent)
	if err != nil {
		t.Fatal(err)
	}
	successor := deriveSuccessorRefreshToken(srv.cfg.JWTSecret, parent)
	child := *rt
	if err := srv.store.RotateRefreshToken(ctx, parent, successor, child); err != nil {
		t.Fatal(err)
	}

	assertInvalidGrant(t, catalogueRefresh(t, mux, parent))
	// The family survives: the successor itself rotates into a catalogue one.
	_, next := assertCatalogueResponse(t, catalogueRefresh(t, mux, successor))
	assertStoredCatalogue(t, srv, next)
}
