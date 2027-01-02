package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/bridge"
	"github.com/mctlhq/mctl-telegram/internal/config"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
)

// A catalogue-only token (internal/oauth/catalogue.go) is refused by the
// real providers of the /bridge, agent and Workspace surfaces.
func TestCatalogueTokenRefusedOutsideMCP(t *testing.T) {
	const issuerURL = "https://tg.example.test"
	const admin = 500100101
	key := []byte("synthetic-catalogue-signing-key-32b")
	store := openRevocationWiringStore(t, true)
	cfg := &config.Config{AuthMode: "local-jwt", OAUTHJWTSecret: string(key), PublicBaseURL: issuerURL}

	issuer, err := localjwt.NewIssuer(key, issuerURL)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.Mint(localjwt.Claims{
		Subject: "synthetic", TelegramID: admin, Scopes: []string{"catalogue"},
		Profile: toolprofile.CatalogueOnly,
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	request := func(path string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		return req
	}
	reached := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	workspace := &config.Config{ToolFilter: config.TelegramWorkspaceReadOnly, TGLoginClients: []int64{admin}, MCPPath: "/mcp"}
	plain, err := localjwt.NewProvider(store, localjwt.ProviderConfig{Secret: key, ExpectedIssuer: issuerURL})
	if err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]http.Handler{
		"bridge":    bridge.NewBridgeHandlerWithMetrics(bridge.NewHub(), selectBridgeProvider(cfg, store, nil), store, t.Context(), nil),
		"agent":     auth.Middleware(selectAgentProvider(cfg, store, nil), true, nil, auth.ResourceMetadata{})(reached),
		"workspace": auth.MCPMiddleware(workspaceMCPProvider(workspace, plain), true, nil, auth.ResourceMetadata{})(reached),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, request("/"+name))
		if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
			t.Errorf("%s = %d %s, want a refusal", name, rec.Code, rec.Body.String())
		}
	}
}
