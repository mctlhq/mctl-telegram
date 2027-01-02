package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/mctlhq/mctl-telegram/internal/edgectx"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
)

// ResourceMetadata carries the base URL and MCP mount path needed to point a
// 401 at this resource's RFC 9728 Protected Resource Metadata document via
// the WWW-Authenticate resource_metadata parameter. Zero value (BaseURL=="")
// omits resource_metadata entirely — matches prior behavior for any caller
// that doesn't wire one.
type ResourceMetadata struct {
	BaseURL string
	MCPPath string
}

// wwwAuthenticate builds the Bearer challenge for a 401. Extra RFC 6750 §3
// auth-param strings (e.g. `error="invalid_token"`) are appended in order, so
// the whole challenge grammar stays owned by this one function.
func (rm ResourceMetadata) wwwAuthenticate(requestPath string, params ...string) string {
	challenge := `Bearer realm="mctl-telegram"`
	if rm.BaseURL != "" {
		metadataURL := strings.TrimRight(rm.BaseURL, "/") + "/.well-known/oauth-protected-resource"
		if rm.MCPPath != "" && (requestPath == rm.MCPPath || strings.HasPrefix(requestPath, rm.MCPPath+"/")) {
			metadataURL += rm.MCPPath
		}
		challenge += `, resource_metadata="` + metadataURL + `"`
	}
	for _, p := range params {
		challenge += ", " + p
	}
	return challenge
}

// bearerErrorCode maps an authentication failure to its RFC 6750 §3.1 error
// code. A request whose Authorization header does not even use the Bearer
// scheme is a malformed request, not a bad token; everything else reaching
// this point is a token that failed to verify (expired, bad signature, wrong
// audience) and must tell the client to re-run the OAuth flow.
func bearerErrorCode(err error) string {
	if classifyAuthError(err.Error()) == "bearer_scheme_error" {
		return `error="invalid_request"`
	}
	return `error="invalid_token"`
}

// Machine-facing 401 messages. Exported so an UnauthorizedRenderer can
// branch on which rejection it is asked to present without re-matching the
// literal string. Rewording a value here cannot desynchronise producer and
// consumer, because there is only one of it; and renaming or removing a
// constant is a compile error at every renderer, where deleting the branch
// arm of a literal comparison was not.
const (
	// MsgInvalidCredentials is the 401 for a token that failed to verify
	// (expired, bad signature, wrong audience) — the caller had credentials.
	MsgInvalidCredentials = "invalid credentials"
	// MsgAuthRequired is the 401 for a request that carried no credentials.
	MsgAuthRequired = "authentication required"
	// MsgAuthUnavailable is the 503 for a credential that could not be
	// verified (ErrUnverifiable).
	MsgAuthUnavailable = "authentication temporarily unavailable"
	// MsgProfileRestricted is the 403 for a valid credential whose tool
	// profile confines it to the MCP endpoint (Identity.Profile).
	MsgProfileRestricted = "this credential is restricted by its tool profile to the MCP endpoint"
)

// UnauthorizedRenderer writes a non-JSON 401 body for browser navigations.
// The status and machine-facing msg match writeJSONError so HTML and JSON
// callers see the same rejection; only the presentation changes.
type UnauthorizedRenderer func(w http.ResponseWriter, r *http.Request, status int, msg string)

// Middleware authenticates each request through the provider. When required is
// false and the provider returns (nil, nil), the request proceeds with no
// Identity in context (anonymous mode for local-dev).
//
// m is optional (nil-safe): when non-nil, authentication failures are
// classified and counted in mctl_auth_failures_total{reason, provider}.
//
// A credential that carries a tool profile (Identity.Profile) is refused
// with 403: a profile is enforced by internal/mcp on the tool surface only,
// so every other route would hand the restricted client its full scopes
// (account deletion under /api/account, an unprofiled worker token from
// /api/mcp/worker-token). Only MCPMiddleware admits such a credential.
func Middleware(p Provider, required bool, m *metrics.Registry, rm ResourceMetadata) func(http.Handler) http.Handler {
	return middleware(p, required, m, rm, nil, false)
}

// MCPMiddleware is Middleware for the MCP endpoint, the one route that
// enforces tool profiles itself and therefore admits profiled credentials.
func MCPMiddleware(p Provider, required bool, m *metrics.Registry, rm ResourceMetadata) func(http.Handler) http.Handler {
	return middleware(p, required, m, rm, nil, true)
}

// MiddlewareWithHTML is Middleware plus an HTML 401 renderer for browser
// navigations (Accept: text/html without application/json). API clients
// keep the JSON {"error":...} contract: Accept: application/json,
// X-Requested-With: XMLHttpRequest, empty Accept, or */*.
func MiddlewareWithHTML(p Provider, required bool, m *metrics.Registry, rm ResourceMetadata, html UnauthorizedRenderer) func(http.Handler) http.Handler {
	return middleware(p, required, m, rm, html, false)
}

func middleware(p Provider, required bool, m *metrics.Registry, rm ResourceMetadata, html UnauthorizedRenderer, allowProfiled bool) func(http.Handler) http.Handler {
	providerLabel := providerName(p)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := p.Authenticate(r)
			if err != nil {
				// Computed once and shared with the counter below, so the log
				// line and the metric can never disagree about which bucket
				// this failure fell into.
				reason := classifyAuthError(err.Error())
				unverifiable := errors.Is(err, ErrUnverifiable)
				if unverifiable {
					reason = ReasonUnverifiable
				}
				ec := edgectx.FromRequest(r)
				attrs := []any{
					"err", err,
					"provider", providerLabel,
					"reason", reason,
					"edge_request_id", ec.RequestID,
					"edge_route", ec.Route,
				}
				if rc := chi.RouteContext(r.Context()); rc != nil {
					attrs = append(attrs, "route", rc.RoutePattern())
				}
				// Claims are attached only for a post-signature failure (see
				// AttributedError's doc comment) — never for a malformed or
				// signature-failed token, whose payload is unauthenticated
				// attacker-controlled input.
				if a, ok := AttributionOf(err); ok {
					attrs = append(attrs, "sub", a.Subject)
					if a.ClientID != "" {
						attrs = append(attrs, "client_id", a.ClientID)
					}
					if a.Jti != "" {
						attrs = append(attrs, "jti", a.Jti)
					}
					if a.ExpiresAt != 0 {
						attrs = append(attrs, "exp", a.ExpiresAt)
					}
				}
				slog.Warn("auth failed", attrs...)
				if m != nil {
					m.AuthFailuresTotal.WithLabelValues(reason, providerLabel).Inc()
				}
				if unverifiable {
					// No challenge: error="invalid_token" would send the
					// client to discard a credential nothing was decided
					// about.
					writeUnavailable(w, r, html != nil)
					return
				}
				w.Header().Set("WWW-Authenticate", rm.wwwAuthenticate(r.URL.Path, bearerErrorCode(err)))
				writeUnauthorized(w, r, http.StatusUnauthorized, MsgInvalidCredentials, html)
				return
			}
			if id == nil && required {
				if m != nil {
					m.AuthFailuresTotal.WithLabelValues("no_token", providerLabel).Inc()
				}
				w.Header().Set("WWW-Authenticate", rm.wwwAuthenticate(r.URL.Path))
				writeUnauthorized(w, r, http.StatusUnauthorized, MsgAuthRequired, html)
				return
			}
			if id != nil && id.Profile != "" && !allowProfiled {
				slog.Warn("auth refused: profiled credential outside the MCP endpoint",
					"provider", providerLabel,
					"reason", "profile_denied",
					"user_id", id.UserID,
					"client_id", id.ClientID,
					"profile", id.Profile,
					"path", r.URL.Path,
				)
				if m != nil {
					m.AuthFailuresTotal.WithLabelValues("profile_denied", providerLabel).Inc()
				}
				writeUnauthorized(w, r, http.StatusForbidden, MsgProfileRestricted, html)
				return
			}
			if id != nil {
				r = r.WithContext(With(r.Context(), id))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClassifyAuthError is classifyAuthError for callers outside this package
// that authenticate without the middleware (the bridge websocket handler),
// so their failures land in the same mctl_auth_failures_total reason set.
func ClassifyAuthError(msg string) string { return classifyAuthError(msg) }

// classifyAuthError maps a well-known error string to one of the standard
// reason labels. The error strings are stable literals defined in
// sharedhmac/verifier.go and localjwt/issuer.go.
func classifyAuthError(msg string) string {
	switch {
	case strings.Contains(msg, "JWT expired"):
		return "jwt_expired"
	case strings.Contains(msg, "invalid JWT signature"):
		return "jwt_invalid_signature"
	case strings.Contains(msg, "unexpected JWT issuer"):
		return "jwt_invalid_issuer"
	case strings.Contains(msg, "JWT missing required audience"):
		return "jwt_missing_audience"
	case strings.Contains(msg, "JWT audience") && strings.Contains(msg, "does not match"):
		return "jwt_wrong_audience"
	case strings.Contains(msg, "token revoked"):
		// Post-verification: only a token the server signed reaches the
		// revocation check, so this is an operator's eviction, not noise.
		return "token_revoked"
	case strings.Contains(msg, "Bearer"):
		return "bearer_scheme_error"
	default:
		return "other"
	}
}

// Wrapper is a provider that sits in front of another one and delegates most
// requests to it. Metrics label a wrapper by the provider it wraps, so adding a
// narrow front provider does not collapse the per-provider breakdown.
type Wrapper interface {
	Unwrap() Provider
}

// providerName returns a human-readable label for the Provider implementation.
// Used as the "provider" label in auth failure metrics. The result is derived
// from the concrete type name so it stays stable across deployments; only a
// Wrapper implements an extra interface, and it is labelled by what it wraps.
func providerName(p Provider) string {
	if p == nil {
		return "unknown"
	}
	if w, ok := p.(Wrapper); ok {
		return providerName(w.Unwrap())
	}
	// %T yields something like "*localjwt.Provider" or "*sharedhmac.Provider".
	t := strings.ToLower(fmt.Sprintf("%T", p))
	switch {
	case strings.Contains(t, "localjwt"):
		return "local-jwt"
	case strings.Contains(t, "sharedhmac"):
		return "shared-hmac"
	case strings.Contains(t, "localdev"):
		return "local-dev"
	default:
		return t
	}
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func writeUnauthorized(w http.ResponseWriter, r *http.Request, code int, msg string, html UnauthorizedRenderer) {
	// Unconditional: cacheability is not a negotiation property. A /mcp or
	// /api/* 401 varies on Authorization exactly as the manage 401 varies on
	// Cookie, and a proxy told to cache error responses is as free to ignore
	// the status-code table for one as for the other.
	noStore(w)
	if html == nil {
		writeJSONError(w, code, msg)
		return
	}
	// Vary, unlike no-store, genuinely does belong only here: the JSON-only
	// middleware negotiates nothing, so claiming otherwise would fragment
	// caches for no reason. The body for this URL depends on the request
	// headers WantsJSON reads, so a cache must key the two representations
	// apart.
	//
	// The outcome also varies on Cookie — localjwt falls back to the
	// mctl_connect_token cookie — but Vary: Cookie fragments a shared cache
	// per cookie value and buys nothing once the response is no-store.
	AddNegotiationVary(w)
	if !WantsJSON(r) {
		html(w, r, code, msg)
		return
	}
	writeJSONError(w, code, msg)
}

// writeUnavailable answers a request whose credential could not be verified
// (ErrUnverifiable). A browser navigation on an HTML route gets plain text,
// not the UnauthorizedRenderer: that page asks the visitor to sign in again.
func writeUnavailable(w http.ResponseWriter, r *http.Request, negotiate bool) {
	noStore(w)
	w.Header().Set("Retry-After", RetryAfterUnverifiable)
	if negotiate {
		AddNegotiationVary(w)
		if !WantsJSON(r) {
			http.Error(w, MsgAuthUnavailable, http.StatusServiceUnavailable)
			return
		}
	}
	writeJSONError(w, http.StatusServiceUnavailable, MsgAuthUnavailable)
}

// noStore keeps an unauthorized response out of any cache. 401 is not in the
// RFC 9111 §4.2.2 heuristically-cacheable set, so nothing should store one
// anyway — this makes the guarantee explicit rather than resting on a
// status-code table a misconfigured proxy is free to ignore. It applies to
// every 401 this package writes, negotiated or not.
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

// AddNegotiationVary declares the request headers WantsJSON inspects, so a
// cache keys the HTML and JSON representations of the same URL separately.
//
// Idempotent by necessity, not by politeness: an UnauthorizedRenderer such as
// web.ManageServer.WriteUnauthorized repeats the negotiation for its own
// direct handler calls and so must add the header itself, but on the
// middleware path it is invoked *after* writeUnauthorized already added it.
// Appending blindly there shipped "Vary: Accept, X-Requested-With, Accept,
// X-Requested-With".
func AddNegotiationVary(w http.ResponseWriter) {
	present := map[string]bool{}
	for _, v := range w.Header().Values("Vary") {
		// One header line may carry several comma-separated field names.
		for _, tok := range strings.Split(v, ",") {
			present[http.CanonicalHeaderKey(strings.TrimSpace(tok))] = true
		}
	}
	for _, want := range []string{"Accept", "X-Requested-With"} {
		if !present[want] {
			w.Header().Add("Vary", want)
		}
	}
}

// WantsJSON reports whether the caller asked for a JSON error body rather
// than an HTML page. Browser navigations send Accept: text/html and must
// get HTML on human routes such as /telegram/connect/manage. API clients
// keep JSON when they send Accept: application/json, X-Requested-With:
// XMLHttpRequest, omit Accept, or send */* (curl's default).
func WantsJSON(r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("X-Requested-With"), "XMLHttpRequest") {
		return true
	}
	accept := r.Header.Get("Accept")
	if accept == "" {
		return true
	}
	a := strings.ToLower(accept)
	hasHTML := strings.Contains(a, "text/html")
	hasJSON := strings.Contains(a, "application/json")
	if hasHTML && !hasJSON {
		return false
	}
	return true
}
