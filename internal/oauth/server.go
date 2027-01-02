// Package oauth implements an RFC 6749/RFC 8414/RFC 7591 authorization server
// scoped to a single resource (the mctl-telegram MCP endpoint). It replaces
// the cross-service shared-hmac coupling with api.mctl.ai — mctl-telegram is
// now its own issuer.
//
// Identity provider is Telegram's OpenID Connect provider: /oauth/authorize
// redirects the browser to oauth.telegram.org with an Authorization Code +
// PKCE request, and /oauth/telegram/callback exchanges the returned code for a
// JWKS-validated id_token via internal/auth/telegramoidc. The service is thus
// an OIDC federation broker — an OAuth 2.1 Authorization Server to its own
// MCP clients, and an OIDC Relying Party to Telegram.
//
// Tokens are minted by internal/auth/localjwt. PKCE-S256 is mandatory — the
// only supported response_type is "code". Clients are public (no
// client_secret); dynamic registration per RFC 7591 returns an ephemeral
// client_id keyed to a redirect_uri.
//
// Storage is in-memory (codes, registrations, pending OIDC flows). Each
// store has a TTL; a background goroutine sweeps expired entries. For a
// single-replica deployment (current mctl-telegram in `labs`) this is fine;
// horizontal scale-out would need to externalise the code store to Redis or
// Postgres — out of scope for the first cut.
package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mctlhq/mctl-telegram/internal/acquisition"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/auth/telegramoidc"
	"github.com/mctlhq/mctl-telegram/internal/canaryguard"
	"github.com/mctlhq/mctl-telegram/internal/connectfunnel"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/notify"
	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
	"github.com/mctlhq/mctl-telegram/internal/toolprofile"
	"github.com/mctlhq/mctl-telegram/internal/workertoken"
)

// Server wires the OAuth endpoints. Construct with New, mount handlers with
// Register.
type Server struct {
	// log is where the server and its login-flow goroutines write. nil means
	// slog.Default() (see logger); tests set their own so a goroutine that
	// outlives a test cannot write into another test's swapped default.
	log    *slog.Logger
	cfg    Config
	issuer *localjwt.Issuer
	tgoidc telegramoidc.Authenticator
	store  *db.Store
	clock  func() time.Time
	// useDB is true when a Postgres DATABASE_URL is active and the three new
	// OAuth tables have been migrated. When true, pending/codes/clients are
	// persisted to the DB instead of in-memory maps, enabling cross-replica
	// continuity. When false (SQLite or missing DB), the in-memory maps are
	// used unchanged.
	useDB   bool
	metrics metricsIface
	// funnel records every authorization_code grant for the connect
	// first-call funnel (issue #960). nil records nothing.
	funnel connectGrantRecorder
	// dcrRedirectURIs is cfg.DCRRedirectURIs as a set, built once in New and
	// read-only afterwards, so it needs no lock.
	dcrRedirectURIs map[string]struct{}

	mu      sync.Mutex
	pending map[string]*pendingAuth   // keyed by "state" issued at /oauth/authorize
	codes   map[string]*authCode      // keyed by the authorization_code value
	clients map[string]*clientReg     // keyed by client_id
	enables map[string]*enableSession // keyed by the "es" token of an enable_access flow
	// enablesDone holds finished enable_access tokens for CodeTTL, so a
	// stale page re-submitted after success is answered as completed.
	enablesDone map[string]consumedEnable
	// jtis records client assertion jtis already used by private_key_jwt
	// CIMD clients when Postgres is not in use, keyed by client_id NUL jti,
	// with the time the record may be dropped.
	jtis map[string]time.Time

	// Local Bridge self-service device activation (issue #482). Three indexes
	// over the same set of *localBridgeActivation values, mirroring the
	// enables/pending sibling-map shape rather than a fourth, unrelated
	// mechanism. See local_bridge_activate.go.
	activations           map[string]*localBridgeActivation // keyed by device_code
	activationsByState    map[string]*localBridgeActivation // keyed by the Telegram-leg OIDC state
	activationsByUserCode map[string]*localBridgeActivation // keyed by normalizeUserCode(user_code)
	// activationFails is the failed-submission rate limiter shared by the
	// user_code form and the consent endpoint, keyed by the client IP derived
	// via clientIP (trusted-proxy-aware). Read/written under mu, swept
	// alongside the activations. Issue-483 extends this same limiter/budget
	// to a failed PoP verification at the device credential/refresh
	// endpoints (local_bridge_credential.go), sharing one posture across
	// every unauthenticated-but-secret-bearing endpoint in this file.
	activationFails map[string]*activationFailWindow
	// registerHits is the unauthenticated POST /oauth/register rate limiter,
	// keyed the same way as activationFails. Every attempt counts, not only
	// failures — DCR is an abuse surface even when the body is well-formed.
	registerHits map[string]*activationFailWindow

	// deviceNonces is the in-memory, TTL-bounded, capacity-bounded PoP nonce
	// store for self-service Local Bridge device issuance/refresh
	// (issue-483), keyed by device_id -- one live (unconsumed) nonce per
	// device at a time; minting a new one for the same device_id supersedes
	// whatever was pending. See local_bridge_credential.go. Mirrors
	// s.activations's map/eviction-cap/sweep discipline rather than adding a
	// database table -- nonces live for seconds, so a lost nonce on pod
	// restart costs one retried call.
	deviceNonces map[string]*deviceNonce
	// deviceMinter issues self-service Local Bridge device credentials
	// (workertoken.MintForDevice), built once at New() from the same
	// signing secret/issuer/audience as every other token this service
	// mints. Never used for the admin worker-token mint path -- that stays
	// entirely inside internal/workertoken's own admin-gated handler.
	deviceMinter *workertoken.Minter

	// loginFn performs the Telegram MTProto phone -> code -> 2FA login. It is
	// a field (not a direct telegram.Login call) so tests can substitute a
	// stub without dialing real Telegram. New sets it to telegram.Login.
	loginFn LoginFunc
	// qrLoginFn performs the Telegram QR login for the enable_access QR
	// method (#901). Same reason as loginFn; New sets it to telegram.LoginQR.
	qrLoginFn QRLoginFunc
	// qrStallWait overrides qrConnectStallWait when positive; tests only.
	qrStallWait time.Duration

	// loginCfg is forwarded to loginFn on every enable_access login. It carries
	// the shared api_id-wide rate-limit middleware so the interactive login
	// client throttles against the same budget as the pool. Zero value = no
	// extra wiring. Set via WithLoginConfig.
	loginCfg telegram.LoginConfig

	// loginMu serialises enable_access login goroutines per users.id (key
	// int64 -> *sync.Mutex). Two flows for the same uid must not interleave,
	// or a cancelled-but-still-running predecessor could revoke the session a
	// newer flow just provisioned. Entries are created on demand and never
	// removed — one mutex per onboarded user is negligible.
	loginMu sync.Map

	// loginFlows is the live enable_access login goroutine per users.id (key
	// int64 -> *loginFlow). loginMu only serialises the goroutines; on its own
	// it lets an abandoned flow (tab closed at the code screen) hold the
	// mutex for the whole CodeTTL while every later attempt for the same
	// account -- from a new wizard token, so handleEnableStart's own
	// same-session supersede never sees it -- queues behind it, times out at
	// the phone step, and later sends a stray login code when the mutex
	// finally frees. startLoginFlow swaps itself in here and cancels whatever
	// it displaced, so the newest attempt always wins the mutex promptly.
	// The goroutine removes its own entry on exit (mctl-telegram#859).
	loginFlows sync.Map
	// flowWG counts startLoginFlow goroutines still running, so a test can
	// join them before it returns instead of leaking one into the next test.
	flowWG sync.WaitGroup

	// modeCheckFn, when non-nil, replaces the store's HasActiveLocalAccount on
	// both enable_access mode checks. Test seam (nil in production): the store
	// is a real *db.Store in these tests, so this is the only way to reach the
	// failure half of that guard.
	//
	// Assigned before the request that reads it and not mutated while a flow is
	// in flight -- the pre-flight gate reads it on the handler goroutine and
	// the re-check on the flow goroutine, so a mid-flight write would be a
	// race like any other.
	modeCheckFn func(context.Context, int64) (bool, error)
	// logOutSessionFn, when set, replaces telegram.LogOutSession for
	// logging out a held QR session the flow no longer wants (#919).
	logOutSessionFn func(ctx context.Context, data []byte) error
	// evictPooledClient, when set, stops the user's pooled Telegram client
	// (telegram.ClientPool.Close). A sign-in calls it once its row is saved,
	// so no client keeps running on the superseded row and its key (#913).
	// Assigned at startup, before any flow runs.
	evictPooledClient func(uid int64)
	// bgLogOuts tracks the superseded-key logouts a finished sign-in leaves
	// running in the background, so tests can wait for them.
	bgLogOuts sync.WaitGroup
	// beforeSignInSave, when non-nil, runs in the login goroutine right
	// before SaveSessionForSignIn. Test seam (nil in production): it is the
	// only way to land a cancel after the #919 guard. Assigned before the
	// flow starts.
	beforeSignInSave func()

	// loginFlowParked, when non-nil, is invoked by the enable_access login
	// goroutine immediately before it blocks on that uid's loginMu entry.
	// Test seam: it is the only race-free way to observe the window between
	// handleEnableStart's pre-flight mode gate and the re-check under the
	// mutex, which is exactly the window issue-492's race lives in. Polling
	// enableSession.flow from a test instead reads a field handleEnableStart
	// writes under es.lock, which `go test -race` reports (build.yml runs
	// `go test -race ./...`).
	//
	// Assigned before the request that reads it and not mutated while a flow
	// is in flight -- the flow goroutine reads it, so a mid-flight write would
	// be a race like any other. Same contract as modeCheckFn
	// above; the wording is shared deliberately, because the earlier "set once
	// during test construction" claimed more than the only caller practices
	// (it assigns after driveToPhone has already served two requests) and a
	// comment nobody can satisfy stops being the thing that keeps the field
	// race-free. nil in production.
	loginFlowParked func()

	// demoLimiter throttles /oauth/demo/login attempts per client IP so the
	// password-gated reviewer path cannot be brute-forced. Non-nil only when
	// the reviewer/demo auth-mode is enabled.
	demoLimiter *demoRateLimiter
}

// metricsIface is the minimum surface of metrics.Registry used by oauth.Server.
// Defined as an interface so the oauth package does not import the metrics
// package directly (avoiding a circular import if metrics ever needs oauth).
type metricsIface interface {
	SetOAuthPendingAuthSize(float64)
	// ObserveLoginPhoneStep records the duration and outcome of the enable_access
	// phone -> SendCode wait. result is "ok", "timeout", or "error".
	ObserveLoginPhoneStep(result string, seconds float64)
	// CountOAuthClientRegistration increments mctl_oauth_client_registrations_total
	// for one /oauth/register outcome. Both outcome and reason are closed
	// compile-time constants — see regReason in registration_audit.go.
	CountOAuthClientRegistration(outcome, reason string)
	// ObserveLoginFlow records one finished enable_access login flow:
	// method is "code" or "qr", result one of the loginFlowResult values.
	ObserveLoginFlow(method, result string, seconds float64)
	// CountLoginLogOut counts one logout of a session the enable_access flow
	// no longer wants: reason is "unsaved" or "superseded", outcome "ok" or
	// "error".
	CountLoginLogOut(reason, outcome string)
	// CountLoginFlowStarted counts one launched enable_access login flow;
	// method is "code" or "qr".
	CountLoginFlowStarted(method string)
	// CountLoginCallbackRejected counts one rejected OIDC browser return:
	// route is callbackRoute here, reason one of the reason* constants.
	CountLoginCallbackRejected(route, reason string)
	// CountConnectAudienceWriteError records one completed sign-in that the
	// audience counters missed.
	CountConnectAudienceWriteError()
	// CountOAuthCIMDUnavailable counts one retryable (503) refusal of a CIMD
	// client: route is tokenRoute or authorizeRoute, cause (the reason
	// label) one of the cimdCause* constants.
	CountOAuthCIMDUnavailable(route, cause string)
	// CountOAuthCIMDStaleServed counts one request served from a stale CIMD
	// document after a transient refetch failure; where (the stage label) is
	// the resolve site: authorize, display_name, token_code or token_refresh.
	CountOAuthCIMDStaleServed(where string)
	// InitOAuthCIMDSeries exports every route x cause and stage series of
	// the two CIMD counters at zero, so a release that has them is told
	// apart from one that does not: an absent series then means "not
	// observed", never "observed zero".
	InitOAuthCIMDSeries(routes, causes, stages []string)
}

// WithMetrics wires a metrics registry so oauth.Server can update the
// mctl_oauth_pending_auth_size gauge from the sweeper goroutine.
// Returns the receiver for chaining.
func (s *Server) WithMetrics(m metricsIface) *Server {
	s.metrics = m
	if m != nil {
		m.InitOAuthCIMDSeries(cimdCounterRoutes, cimdCauses, cimdStages)
	}
	return s
}

// connectGrantRecorder is the slice of *connectfunnel.Tracker oauth.Server
// uses: it records that a grant happened and never fails it.
type connectGrantRecorder interface {
	Granted(ctx context.Context, userID int64, clientID, clientName, redirectURI string)
}

// WithConnectFunnel wires the connect first-call funnel (issue #960), which
// is told about every successful authorization_code grant. Self-connect
// (ExchangeConnect) is deliberately not recorded: it is the browser's own
// sign-in, not a connector that should follow up with an MCP call.
func (s *Server) WithConnectFunnel(f connectGrantRecorder) *Server {
	s.funnel = f
	return s
}

// WithPooledClientEvictor sets the function a completed sign-in calls to stop
// the user's pooled Telegram client, which still runs on the row the sign-in
// superseded. Returns the receiver for chaining.
func (s *Server) WithPooledClientEvictor(evict func(uid int64)) *Server {
	s.evictPooledClient = evict
	return s
}

// WithLoginConfig sets the telegram.LoginConfig forwarded to every
// enable_access login (e.g. the shared api_id-wide rate-limit middleware).
// Returns the receiver for chaining.
func (s *Server) WithLoginConfig(cfg telegram.LoginConfig) *Server {
	s.loginCfg = cfg
	return s
}

// LoginFunc matches the signature of telegram.Login. The enable_access flow
// drives it from a background goroutine with channel-backed askCode/askPassword
// callbacks.
type LoginFunc func(
	ctx context.Context,
	apiID int,
	apiHash string,
	store *db.Store,
	userID int64,
	phone string,
	askCode func(context.Context) (string, error),
	askPassword func(context.Context) (string, error),
	cfgs ...telegram.LoginConfig,
) (telegramUserID int64, displayName, username string, err error)

// QRLoginFunc matches the signature of telegram.LoginQR, which the
// enable_access QR method (#901) drives the same way as LoginFunc.
type QRLoginFunc func(
	ctx context.Context,
	apiID int,
	apiHash string,
	store *db.Store,
	userID int64,
	show func(ctx context.Context, url, asciiArt string) error,
	askPassword func(context.Context) (string, error),
	cfgs ...telegram.LoginConfig,
) (telegramUserID int64, displayName, username string, err error)

// Config captures everything the OAuth server needs at construction time.
type Config struct {
	// Issuer is the canonical PublicBaseURL of mctl-telegram, e.g.
	// "https://tg.mctl.ai". Used for iss claims and metadata.
	Issuer string
	// JWTSecret signs+verifies access tokens. Same value as the localjwt
	// Provider on the /mcp path.
	JWTSecret []byte
	// Telegram OpenID Connect (Relying Party) configuration. New uses these to
	// build the Authenticator unless TelegramOIDC is injected directly.
	//
	// TelegramOIDCClientID is the OIDC client id — the login bot's numeric id
	// (the part of the bot token before the colon). Not secret.
	TelegramOIDCClientID string
	// TelegramOIDCClientSecret is the OIDC client secret from BotFather; a
	// credential distinct from the bot API token. Sourced from Vault.
	TelegramOIDCClientSecret string
	// TelegramOIDCIssuerURL overrides the OIDC issuer. Empty ⇒ the
	// telegramoidc default (https://oauth.telegram.org).
	TelegramOIDCIssuerURL string
	// TelegramOIDCRedirectURL is the absolute URL of this server's Telegram
	// callback. Empty ⇒ derived as Issuer + "/oauth/telegram/callback". It
	// must match a Redirect URI registered for the bot in BotFather exactly.
	TelegramOIDCRedirectURL string
	// TelegramOIDCSigningAlgs restricts accepted id_token signing algorithms.
	// Empty ⇒ telegramoidc default (RS256).
	TelegramOIDCSigningAlgs []string
	// TelegramOIDCRequestBotAccess adds the telegram:bot_access scope to the
	// Telegram authorization request. Computed by the caller from the rollout
	// flag and the same-bot check.
	TelegramOIDCRequestBotAccess bool
	// BotChatProbe, when non-nil, is called after a sign-in that did not
	// report the telegram:bot_access grant, with the user's Telegram id. nil
	// error means the login bot can see the user's chat, which is recorded
	// as reachable (notify.SourceOIDCGetChat). Wired only while the scope is
	// requested; Telegram never echoes the grant in the token response (#930).
	BotChatProbe func(ctx context.Context, telegramID int64) error
	// TelegramOIDC is an injected Authenticator. When non-nil New uses it and
	// skips OIDC discovery — the seam tests use to avoid a network call.
	TelegramOIDC telegramoidc.Authenticator
	// AdminTelegramIDs is the allowlist of Telegram user ids that get
	// admin/platform-admins scopes — the full telegram:* set plus admin:users.
	AdminTelegramIDs map[int64]bool
	// ClientTelegramIDs is the allowlist of Telegram user ids that get the
	// telegram:* scopes for their OWN account (read/send/pin) but NOT the
	// admin:users platform-admin capability. An id in neither allowlist still
	// authenticates but receives an empty scope set (403 on every MCP tool).
	ClientTelegramIDs map[int64]bool
	// LookupAdminTelegramIDs is the allowlist of Telegram user ids that get
	// ONLY admin:users:read — the two read-only admin lookups
	// (list_telegram_identities, get_user_audit_log) and nothing else. It is
	// deliberately NOT the flat admin:users scope: that one is the only gate
	// on every admin WRITE tool (set_telegram_access, set_account_send,
	// set_account_mode, provision_local_account, revoke_telegram_session,
	// revoke_worker_token, mint_worker_token) and on the three admin mint
	// routes in internal/agentapi and internal/workertoken, so granting it
	// here would have made a "lookup-only" consumer a full platform admin
	// over other people's accounts. mint_worker_token was the sharpest case:
	// it mints for an ARBITRARY telegram_id and purpose "local-bridge" adds
	// send and pin, so the tier could have granted itself exactly the
	// capability it is described as not needing.
	//
	// This is the tier for a lookup-only consumer (e.g. an operator bot
	// answering "who is Telegram user X") that must never need a
	// real/working MTProto session of its own with read/send/pin capability.
	// Checked after AdminTelegramIDs and before the client tier, so
	// full-admin membership always takes precedence over a dual listing.
	LookupAdminTelegramIDs map[int64]bool
	// BroadcastOperatorTelegramIDs (issue-439, BROADCAST_OPERATORS) adds
	// admin:broadcast -- prepare/list/get/cancel of client broadcasts -- to
	// an identity that is ALSO a full platform admin. Membership here alone
	// grants nothing: a broadcast reaches every opted-in client, so it stays
	// inside the admin tier. Like admin:users it is granted by membership,
	// never negotiable via DCR and never in a worker/device mint allowlist.
	// Approval is not a scope at all; see internal/web/broadcasts.go.
	BroadcastOperatorTelegramIDs map[int64]bool
	// AutoApproveClients opens registration: when true, any Telegram-authenticated
	// user whose users.access_tier is unset resolves to the client tier without
	// an operator action. An explicit DB tier of "none" still bans them.
	AutoApproveClients bool
	// AccessTokenTTL is how long the issued access tokens live. Default 1h.
	AccessTokenTTL time.Duration
	// CodeTTL bounds how long an authorization code is valid after issuance.
	// Default 10 minutes (RFC 6749 §4.1.2 recommends "as short as possible").
	CodeTTL time.Duration
	// RefreshTokenTTL is the absolute lifetime of an issued refresh token.
	// Default 720h (30 days). Refresh tokens are long-lived on purpose — they
	// are opaque, stored hashed, and rotated on every use, so a client can
	// renew a short-lived access token across pod restarts without re-running
	// the Telegram OIDC sign-in flow.
	RefreshTokenTTL time.Duration
	// AllowImplicitClient allows /oauth/authorize without prior /oauth/register.
	// Set to true to make Claude.ai onboarding trivial; the redirect_uri is
	// still validated against AllowedImplicitHosts before being accepted.
	AllowImplicitClient bool
	// AllowedImplicitHosts is the hostname allowlist applied to redirect_uri
	// when AllowImplicitClient is true and the client_id has not been
	// registered. Empty list ⇒ a built-in default (claude.ai, claude.com,
	// chatgpt.com, localhost, 127.0.0.1) is used. The check is exact-match
	// on the URL's Host (including any port); never substring-match.
	//
	// In the server binary this is populated from OAUTH_ALLOWED_IMPLICIT_HOSTS
	// (comma-separated), so onboarding a new MCP client is a deployment
	// change rather than a code change. Note that supplying the variable
	// replaces the default outright rather than extending it: a deployment
	// that adds a host must restate the ones it still wants.
	//
	// Loopback redirects are accepted regardless of this list (see
	// isLoopbackHost), so CLI clients binding an ephemeral port need no entry.
	//
	// AllowedImplicitHosts is also applied to redirect_uris supplied at
	// RFC 7591 dynamic registration, so a malicious /oauth/register call
	// cannot smuggle in a phishing destination by bypassing the implicit
	// check via prior registration.
	AllowedImplicitHosts []string
	// PreregisteredClients are static public clients seeded into the client
	// registry at construction, next to the built-in self-connect client.
	// Each is matched by exact client_id and byte-for-byte redirect_uri; the
	// implicit-host allowlist above plays no part, so registering one never
	// widens what an unregistered client_id may redirect to. No secret is
	// carried: the token endpoint remains PKCE-only for every client.
	//
	// In the server binary this comes from OAUTH_PREREGISTERED_CLIENTS. It is
	// the intended path for a counterpart that cannot perform RFC 7591
	// registration (an enterprise MCP gateway with a fixed callback, for
	// example) and whose callback host should not be trusted for anything
	// but this one client.
	PreregisteredClients []PreregisteredClient
	// ClientProfiles binds clients, by exact client_id or by the exact
	// redirect_uri of their authorization, to the restricted tool profile
	// (internal/toolprofile) stamped into every access token minted for
	// them. A client matching no entry gets no profile, which keeps the
	// surface its scopes allow. The profile only narrows that surface; it is
	// not a scope and grants nothing. In the server binary this comes from
	// MCP_CLIENT_PROFILES, validated by toolprofile.ParseBindings.
	//
	// The same table carries per-client scope ceilings
	// (ScopeCeilingByClientID, #1326): an allowlist, keyed by exact
	// client_id, that bounds every token minted for that client on the code
	// exchange and on refresh, membership-granted admin scopes included. A
	// ceiling may also be keyed by a client_id prefix
	// (ScopeCeilingByClientIDPrefix), for a product that registers one
	// client per install, or by redirect_uri (ScopeCeilingByRedirectURI). A
	// client without a ceiling keeps today's grant. New refuses a ceiling
	// that names a scope this server can never grant.
	ClientProfiles toolprofile.Bindings
	// EndpointScopeCeiling bounds all grants when a deployment has a
	// restricted purpose, including clients without a per-client ceiling.
	EndpointScopeCeiling []string
	EndpointTelegramID   int64 // Zero leaves the existing identity policy in place.
	// CIMD resolves an https URL client_id as an OAuth Client ID Metadata
	// Document (mctl-telegram#773). Nil (the default) means CIMD is off and a
	// URL client_id is handled like any other unregistered client_id. When
	// set, every URL-shaped client_id is resolved through it at
	// /oauth/authorize and at both token grants, so removing a host from its
	// allowlist stops that client's refreshes too, within the cache lifetime
	// of a refused document. A document may declare token_endpoint_auth_method
	// none (PKCE alone) or private_key_jwt (RFC 7523; ChatGPT uses it), whose
	// client must send a fresh signed assertion on every token request.
	CIMD CIMDResolver
	// CIMDAdvertise adds client_id_metadata_document_supported, private_key_jwt
	// and its signing algorithms to the authorization server metadata. It is
	// separate from accepting on purpose: a client that prefers CIMD switches
	// to it as soon as it is advertised, and one whose host is off the
	// allowlist then gets a 400 with no DCR fallback (mctl-api#693). Ignored
	// while CIMD is nil.
	CIMDAdvertise bool
	// CIMDUnmappedPolicy decides what an admitted CIMD client does when no
	// MCP_CLIENT_PROFILES record names its client_id: CIMDPolicyRefuse
	// refuses it at /oauth/authorize, anything else (including empty) keeps
	// the unprofiled scope surface. Membership scopes are withheld from an
	// unmapped CIMD client under either value (#1414).
	CIMDUnmappedPolicy string
	// CIMDCatalogueClientID is the one CIMD client_id that may be
	// authorized to the Cloudflare callback shared between accounts, for a
	// catalogue-only grant (OAUTH_CIMD_CATALOGUE_CLIENT_ID, catalogue.go).
	// Empty (the default) means none.
	CIMDCatalogueClientID string
	// DCRRedirectURIs is an exact-match allowlist of redirect URIs that an
	// RFC 7591 registration may claim WITHOUT passing AllowedImplicitHosts.
	// It exists for the Cloudflare MCP portal in automatic (DCR) mode
	// (mctlhq/.github#137): the portal registers its own callbacks, whose
	// hosts must not join the implicit-host list because that list also
	// governs every unregistered client_id (see #585).
	//
	// A registration is accepted through this path only when EVERY one of
	// its redirect_uris is on the list, compared byte for byte (no prefix,
	// no host or path normalisation). A registration that names at least one
	// listed URI and anything else is refused with invalid_redirect_uri, even
	// if the other URI would pass the implicit-host check: a portal-class
	// registration never picks up a second destination. A registration naming
	// no listed URI takes the unchanged AllowedImplicitHosts path.
	//
	// Such a registration is "pinned": its client_id is derived from its
	// redirect set (so repeating it is idempotent and the rows it can create
	// are bounded by subsets of this list), it is exempt from the
	// ClientRegistrationTTL sweep and the MaxRegisteredClients cap, and at
	// /oauth/authorize each redirect_uri must still be on the CURRENT list,
	// so removing a URI here revokes it without touching the database.
	//
	// Empty (the default) ⇒ no registration is pinned and /oauth/register
	// behaves exactly as before. In the server binary this comes from
	// OAUTH_DCR_REDIRECT_URIS (comma-separated). Entries are validated at
	// construction with the same rules as PreregisteredClients' redirect_uris.
	DCRRedirectURIs []string
	// ClientRegistrationTTL bounds how long a dynamically-registered client
	// is kept in memory before the sweeper evicts it. Defaults to 24h.
	// Set to a negative duration to disable eviction (not recommended in
	// production — /oauth/register is unauthenticated).
	ClientRegistrationTTL time.Duration
	// MaxRegisteredClients caps how many dynamic client registrations are
	// kept simultaneously. When exceeded, the oldest entry is evicted on
	// the next /oauth/register call. Defaults to 1000.
	MaxRegisteredClients int
	// MaxPendingAuth caps the size of the in-memory pending-authorize state
	// map. /oauth/authorize is unauthenticated, so without this bound an
	// attacker could push valid-looking requests and grow process memory
	// until OOM. When exceeded, the oldest entry is evicted on the next
	// /oauth/authorize call. Defaults to 5000.
	MaxPendingAuth int
	// MaxAuthCodes caps the size of the issued-authorization-code map.
	// Each successful Telegram callback inserts an entry; without a bound
	// an attacker who replays valid callbacks can mint codes without ever
	// redeeming them and grow process memory. Defaults to 10000.
	MaxAuthCodes int
	// MaxRegisterBodyBytes caps how many bytes /oauth/register will read
	// from r.Body before bailing out. Default 64 KiB — generous for the
	// RFC 7591 metadata fields we accept, tiny next to anything an
	// attacker could send to OOM the JSON decoder.
	MaxRegisterBodyBytes int64
	// MaxRedirectURIs caps how many entries the registration endpoint
	// accepts under redirect_uris. Default 16.
	MaxRedirectURIs int
	// MaxRedirectURILength caps each individual redirect URI string.
	// Default 2048.
	MaxRedirectURILength int
	// RegisterRatePerMin is the number of POST /oauth/register attempts a
	// single client-IP key may make inside RegisterRateWindow. The endpoint
	// is unauthenticated; without this bound a scanner can fill the
	// registration map (up to MaxRegisteredClients) and the audit log.
	// Defaults to 10.
	RegisterRatePerMin int
	// RegisterRateWindow is the sliding window RegisterRatePerMin is
	// measured over. Defaults to 1 minute.
	RegisterRateWindow time.Duration
	// MaxRegisterKeys caps the in-memory register-rate map. Defaults to
	// MaxRegisteredClients so a spread-out source cannot grow it without
	// bound between sweeps.
	MaxRegisterKeys int
	// JWTAudience overrides the aud claim emitted into newly minted access
	// tokens. When empty (default), the access token has no aud — keeping
	// token-side audience policy aligned with the localjwt verifier's
	// transitional defaults. When set, every minted token carries this
	// aud value, which lets operators run OAUTH_JWT_AUDIENCE_REQUIRED=true
	// without breaking the in-band token flow.
	JWTAudience string
	// TGAPIID / TGAPIHash are the Telegram MTProto application credentials
	// (my.telegram.org). The in-browser enable_access flow needs them to run
	// the phone -> code -> 2FA login. When unset, enable_access reports a
	// configuration error instead of dialing Telegram; the rest of the OAuth
	// flow still works for users who already have a session.
	TGAPIID   int
	TGAPIHash string
	// MaxPendingEnable caps the in-memory enable_access session map. Each
	// admin who lands on the enable_access flow without a session inserts an
	// entry; oldest-evict on insert keeps the public surface bounded.
	// Defaults to 256.
	MaxPendingEnable int
	// UseDBForOAuth routes pending-auth, auth-codes, and client-registrations
	// through the Postgres-backed store methods (InsertOAuthPending, etc.)
	// instead of the in-memory maps. Set to true when DATABASE_URL starts with
	// "postgres://" or "postgresql://". Has no effect when the store is nil.
	UseDBForOAuth bool

	// MaxPendingActivations caps the in-memory Local Bridge activation map.
	// /api/local-bridge/activate/start is unauthenticated, so without this
	// bound an attacker could grow process memory by calling it repeatedly.
	// Oldest-evict on insert, mirroring MaxPendingAuth/MaxPendingEnable.
	// Defaults to 5000.
	MaxPendingActivations int
	// MaxActivationsPerIP caps how many live activations a single
	// rate-limiter key (see TrustedProxyCIDRs) may hold at once. It is what
	// keeps MaxPendingActivations from becoming an eviction weapon: without
	// it, an unauthenticated flood from one address fills the map and pushes
	// other users' in-flight activations out mid-sign-in. Asking for one more
	// than this recycles the requester's own oldest activation. Defaults
	// to 16 -- far above any real CLI, which holds one at a time and retries.
	MaxActivationsPerIP int
	// MaxActivationFailKeys caps the failed-submission rate-limiter map.
	// Entries are created for whatever key clientIP derives, from an
	// unauthenticated path, so a spread-out source would otherwise grow it
	// unboundedly between sweeps. Defaults to MaxPendingActivations.
	MaxActivationFailKeys int
	// ActivationTTL bounds how long a Local Bridge activation (device_code,
	// user_code, and — once resolved — its outcome) stays reachable before
	// the sweeper drops it. Measured from the activation's createdAt, so a
	// resolved activation is swept on the same schedule as an abandoned one;
	// this must be long enough for the CLI's next poll to observe the
	// outcome. Defaults to 10 minutes, matching RFC 8628's expires_in
	// convention for a short-lived device code.
	ActivationTTL time.Duration
	// ActivationFailBudget is the number of failed user_code / consent
	// submissions a single rate-limiter key (see TrustedProxyCIDRs) may make
	// within ActivationFailWindow before further submissions are refused with
	// the same generic message as a wrong code, without a lookup. Defaults
	// to 10.
	ActivationFailBudget int
	// ActivationFailWindow is the sliding window ActivationFailBudget is
	// measured over. Defaults to 10 minutes.
	ActivationFailWindow time.Duration

	// DeviceNonceTTL bounds how long a self-service Local Bridge PoP nonce
	// (issue-483) stays valid after minting. Short and single-use by design
	// -- a device mints one, signs it immediately, and presents it once.
	// Defaults to 30 seconds.
	DeviceNonceTTL time.Duration
	// MaxPendingDeviceNonces caps the in-memory device-nonce map. The nonce
	// mint endpoint is unauthenticated (possession of an unguessable
	// device_id, not identity), so without a bound a flood of distinct
	// device_id values could grow process memory. Oldest-evict on insert
	// when full, mirroring MaxPendingActivations. Defaults to 5000.
	MaxPendingDeviceNonces int
	// TrustedProxyCIDRs is the trust boundary the Local Bridge activation
	// rate limiter's client-IP derivation depends on (see clientIP in
	// local_bridge_activate.go): a forwarding header (X-Forwarded-For) is
	// only consulted when the immediate transport peer (r.RemoteAddr) falls
	// inside one of these prefixes; otherwise the peer address itself is the
	// key and the header is ignored outright. Evaluating trust in that order
	// — peer first, header second — is the whole guarantee: checking the
	// header before the peer lets a directly-connected attacker choose their
	// own limiter key.
	//
	// Nil (the caller never set it) is defaulted in New from the
	// TRUSTED_PROXY_CIDRS env var: unset ⇒ the cluster's own ranges,
	// 10.42.0.0/16 (pods) and 10.43.0.0/16 (services); set but empty or
	// entirely unparseable ⇒ an empty, non-nil slice, meaning "trust
	// nothing" — the safe direction. A caller that explicitly wants to
	// trust nothing should pass a non-nil empty slice directly, which New
	// leaves untouched.
	TrustedProxyCIDRs []netip.Prefix

	// Reviewer/demo auth-mode for the ChatGPT App Directory review.
	//
	// When DemoReviewerEnabled is true, /oauth/authorize renders a chooser page
	// offering both the normal "Sign in with Telegram" path and a password-gated
	// "reviewer access" form. A correct DemoReviewerUsername/DemoReviewerPassword
	// posted to /oauth/demo/login authenticates as DemoReviewerTGID directly,
	// bypassing the live Telegram OIDC login (no phone/SMS). The demo account is
	// expected to be a throwaway with a pre-seeded MTProto session and
	// send_enabled=false, so every send stays a dry-run preview. Off by default.
	DemoReviewerEnabled  bool
	DemoReviewerUsername string
	DemoReviewerPassword string // compared in constant time, never logged
	DemoReviewerTGID     int64

	// CanaryTelegramIDs are the monitoring canary accounts. Their sign-ins
	// are left out of the connect audience counters.
	CanaryTelegramIDs canaryguard.Set

	// EnableAccessQREnabled turns on the web QR login in enable_access
	// (#901): a "Sign in with a QR code" button on the phone step for desktop
	// browsers, and the /oauth/telegram/enable_access/qr routes behind it.
	// Off by default; with it off those routes answer 404, so the QR flow
	// cannot be reached by a direct request either.
	EnableAccessQREnabled bool
	// TelegramAppName is the name of the Telegram API app this server logs
	// in as, which Telegram shows when it asks the user to confirm a QR
	// login. The QR page tells the user to expect it. Empty keeps the
	// wording generic.
	TelegramAppName string
}

// pendingAuth is the state captured between /oauth/authorize and the Telegram
// OIDC callback. Survives 10 minutes by default.
//
// Two PKCE pairs are in play and must never be confused:
//   - CodeChallenge is the MCP *client's* PKCE challenge, verified later in
//     handleToken against the client-supplied code_verifier.
//   - TGCodeVerifier is the *Telegram-leg* PKCE verifier this server generated
//     for its own RP request to oauth.telegram.org; it is replayed to
//     telegramoidc.Exchange and never leaves the server.
type pendingAuth struct {
	ClientID            string
	RedirectURI         string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	Scope               string
	Nonce               string
	TGCodeVerifier      string
	// Acquisition is the JSON acquisition snapshot taken at authorize.
	Acquisition string
	CreatedAt   time.Time
}

// authCode is the redeemable authorization_code returned via the redirect.
type authCode struct {
	ClientID            string
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	TelegramID          int64
	TelegramUsername    string
	Scope               string
	CreatedAt           time.Time
}

// clientReg is the persisted shape of a RFC 7591 dynamic client registration.
type clientReg struct {
	ClientID     string
	ClientName   string
	RedirectURIs []string
	CreatedAt    time.Time
}

// New constructs a Server. The caller is responsible for wiring the handlers
// onto a chi router via Register.
//
// Unless cfg.TelegramOIDC is injected, New performs OIDC discovery against
// Telegram — a network call. It must therefore be invoked at startup and is
// fail-closed: a discovery failure returns an error rather than booting a
// server that cannot authenticate anyone.
func New(ctx context.Context, cfg Config, store *db.Store) (*Server, error) {
	if cfg.Issuer == "" {
		return nil, errors.New("oauth: issuer required")
	}
	if len(cfg.JWTSecret) == 0 {
		return nil, errors.New("oauth: JWTSecret required")
	}
	if cfg.AccessTokenTTL <= 0 {
		cfg.AccessTokenTTL = 1 * time.Hour
	}
	if cfg.CodeTTL <= 0 {
		cfg.CodeTTL = 10 * time.Minute
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = 720 * time.Hour
	}
	if cfg.AdminTelegramIDs == nil {
		cfg.AdminTelegramIDs = map[int64]bool{}
	}
	if cfg.ClientTelegramIDs == nil {
		cfg.ClientTelegramIDs = map[int64]bool{}
	}
	if cfg.LookupAdminTelegramIDs == nil {
		cfg.LookupAdminTelegramIDs = map[int64]bool{}
	}
	if len(cfg.AllowedImplicitHosts) == 0 {
		cfg.AllowedImplicitHosts = []string{
			"claude.ai",
			"claude.com",
			"chatgpt.com",
			"localhost",
			"127.0.0.1",
		}
	}
	if cfg.ClientRegistrationTTL == 0 {
		cfg.ClientRegistrationTTL = 24 * time.Hour
	}
	if cfg.MaxRegisteredClients == 0 {
		cfg.MaxRegisteredClients = 1000
	}
	if cfg.MaxPendingAuth == 0 {
		cfg.MaxPendingAuth = 5000
	}
	if cfg.MaxAuthCodes == 0 {
		cfg.MaxAuthCodes = 10000
	}
	if cfg.MaxRegisterBodyBytes == 0 {
		cfg.MaxRegisterBodyBytes = 64 * 1024
	}
	if cfg.MaxRedirectURIs == 0 {
		cfg.MaxRedirectURIs = 16
	}
	if cfg.MaxRedirectURILength == 0 {
		cfg.MaxRedirectURILength = 2048
	}
	if cfg.RegisterRatePerMin == 0 {
		cfg.RegisterRatePerMin = 10
	}
	if cfg.RegisterRateWindow <= 0 {
		cfg.RegisterRateWindow = time.Minute
	}
	if cfg.MaxRegisterKeys == 0 {
		cfg.MaxRegisterKeys = cfg.MaxRegisteredClients
	}
	if cfg.MaxPendingEnable == 0 {
		cfg.MaxPendingEnable = 256
	}
	if cfg.MaxPendingActivations == 0 {
		cfg.MaxPendingActivations = 5000
	}
	if cfg.MaxActivationsPerIP == 0 {
		cfg.MaxActivationsPerIP = 16
	}
	if cfg.MaxActivationFailKeys == 0 {
		cfg.MaxActivationFailKeys = cfg.MaxPendingActivations
	}
	if cfg.ActivationTTL <= 0 {
		cfg.ActivationTTL = 10 * time.Minute
	}
	if cfg.ActivationFailBudget == 0 {
		cfg.ActivationFailBudget = 10
	}
	if cfg.ActivationFailWindow <= 0 {
		cfg.ActivationFailWindow = 10 * time.Minute
	}
	if cfg.DeviceNonceTTL <= 0 {
		cfg.DeviceNonceTTL = 30 * time.Second
	}
	if cfg.MaxPendingDeviceNonces == 0 {
		cfg.MaxPendingDeviceNonces = 5000
	}
	if cfg.TrustedProxyCIDRs == nil {
		cfg.TrustedProxyCIDRs = trustedProxyCIDRsFromEnv()
	}
	issuer, err := localjwt.NewIssuer(cfg.JWTSecret, cfg.Issuer)
	if err != nil {
		return nil, err
	}
	// Identity provider: Telegram's OIDC. A test injects cfg.TelegramOIDC to
	// skip the network discovery New would otherwise perform at boot.
	auth := cfg.TelegramOIDC
	if auth == nil {
		if cfg.TelegramOIDCClientID == "" {
			return nil, errors.New("oauth: TelegramOIDCClientID required")
		}
		if cfg.TelegramOIDCClientSecret == "" {
			return nil, errors.New("oauth: TelegramOIDCClientSecret required")
		}
		redirectURL := cfg.TelegramOIDCRedirectURL
		if redirectURL == "" {
			redirectURL = cfg.Issuer + "/oauth/telegram/callback"
		}
		auth, err = telegramoidc.New(ctx, telegramoidc.Config{
			IssuerURL:    cfg.TelegramOIDCIssuerURL,
			ClientID:     cfg.TelegramOIDCClientID,
			ClientSecret: cfg.TelegramOIDCClientSecret,
			RedirectURL:  redirectURL,
			SigningAlgs:  cfg.TelegramOIDCSigningAlgs,

			RequestBotAccess: cfg.TelegramOIDCRequestBotAccess,
		})
		if err != nil {
			return nil, err
		}
	}
	// deviceMinter shares this service's own signing secret/issuer/audience
	// with every other locally-issued token (mintAccessToken, the bridge
	// token handler, etc.) -- issue-483's device credentials are minted by
	// the same server that mints everything else, just through a narrower,
	// PoP-gated policy (workertoken.MintForDevice) instead of the admin-only
	// HTTP mint path. NewMinter's own validation (non-empty secret/issuer)
	// can only fail here if cfg.JWTSecret/cfg.Issuer were empty, both of
	// which are already rejected above.
	deviceMinter, err := workertoken.NewMinter(cfg.JWTSecret, cfg.Issuer, cfg.JWTAudience)
	if err != nil {
		return nil, fmt.Errorf("oauth: device credential minter: %w", err)
	}
	s := &Server{
		cfg:                   cfg,
		issuer:                issuer,
		tgoidc:                auth,
		store:                 store,
		clock:                 time.Now,
		useDB:                 cfg.UseDBForOAuth && store != nil,
		pending:               map[string]*pendingAuth{},
		codes:                 map[string]*authCode{},
		clients:               map[string]*clientReg{},
		enables:               map[string]*enableSession{},
		enablesDone:           map[string]consumedEnable{},
		jtis:                  map[string]time.Time{},
		activations:           map[string]*localBridgeActivation{},
		activationsByState:    map[string]*localBridgeActivation{},
		activationsByUserCode: map[string]*localBridgeActivation{},
		activationFails:       map[string]*activationFailWindow{},
		registerHits:          map[string]*activationFailWindow{},
		deviceNonces:          map[string]*deviceNonce{},
		deviceMinter:          deviceMinter,
		loginFn:               telegram.Login,
		qrLoginFn:             telegram.LoginQR,
	}
	if cfg.DemoReviewerEnabled {
		s.demoLimiter = newDemoRateLimiter(s.clock)
	}
	// Pre-register the built-in self-connect client. Zero CreatedAt ensures the
	// background sweeper never evicts it (the sweep condition
	// now.Sub(c.CreatedAt) > ClientRegistrationTTL is never true for zero time
	// with a positive TTL). No /oauth/register call is needed for this client.
	s.clients[ConnectClientID] = &clientReg{
		ClientID:     ConnectClientID,
		ClientName:   "MCTL connect",
		RedirectURIs: []string{connectRedirectURI(cfg.Issuer)},
		CreatedAt:    time.Time{}, // zero — never swept
	}
	// Operator-supplied static clients share the built-in client's
	// zero-CreatedAt semantics: they are never swept and never count toward
	// the dynamic registration cap. Validation is fail-closed because the
	// operator who configured the record is relying on it existing.
	for i, c := range cfg.PreregisteredClients {
		if err := validatePreregisteredClient(c); err != nil {
			return nil, fmt.Errorf("oauth: preregistered client %d: %w", i, err)
		}
		if _, exists := s.clients[c.ClientID]; exists {
			return nil, fmt.Errorf("oauth: preregistered client %d: client_id %q is already registered", i, c.ClientID)
		}
		s.clients[c.ClientID] = &clientReg{
			ClientID:     c.ClientID,
			ClientName:   c.ClientName,
			RedirectURIs: append([]string(nil), c.RedirectURIs...),
			CreatedAt:    time.Time{}, // zero — never swept
		}
	}
	// Fail closed on a malformed DCR allowlist entry, for the same reason as
	// a malformed preregistered client: the operator is relying on it.
	s.dcrRedirectURIs = make(map[string]struct{}, len(cfg.DCRRedirectURIs))
	for i, raw := range cfg.DCRRedirectURIs {
		if err := validateExactRedirectURI(raw); err != nil {
			return nil, fmt.Errorf("oauth: DCR redirect URI %d: %w", i, err)
		}
		s.dcrRedirectURIs[raw] = struct{}{}
	}
	// The self-connect client is reserved from client_id bindings by
	// toolprofile; its redirect_uri is derived from the issuer, so only this
	// package can refuse a redirect_uri binding that would catch it and lock
	// every user out of the manage page.
	if connect := connectRedirectURI(cfg.Issuer); cfg.ClientProfiles.ByRedirectURI[connect] != "" {
		return nil, fmt.Errorf("oauth: tool profile binding for redirect_uri %q: it is the built-in self-connect client's callback, behind the manage page, which a profiled credential cannot open", connect)
	}
	// A redirect_uri binding this server could never accept at
	// /oauth/authorize (another scheme, http off loopback, userinfo, a
	// backslash) would match no authorization and leave the client the
	// operator meant to restrict unrestricted, so it fails startup too.
	for uri := range cfg.ClientProfiles.ByRedirectURI {
		if err := validateExactRedirectURI(uri); err != nil {
			return nil, fmt.Errorf("oauth: tool profile binding for redirect_uri %q can never match an authorization: %w", uri, err)
		}
	}
	// A scope ceiling is an allowlist the operator relies on to keep a
	// client's tokens narrow. An entry this server never grants matches
	// nothing, so it is almost certainly a typo of a scope the operator
	// meant to allow; refuse to start rather than run on a guess (#1326).
	// An empty ceiling cannot reach here through ParseBindings; one built
	// in code is refused too, since "no scopes at all" is not what an
	// absent ceiling means.
	for id, ceiling := range cfg.ClientProfiles.ScopeCeilingByClientID {
		if len(ceiling) == 0 {
			return nil, fmt.Errorf("oauth: scope ceiling for client_id %q is empty", id)
		}
		for _, sc := range ceiling {
			if !grantableScope(sc) {
				return nil, fmt.Errorf("oauth: scope ceiling for client_id %q names %q, which this server never grants", id, sc)
			}
		}
	}
	// The same checks for ceilings keyed by a client_id prefix. Whether any
	// client can be below the prefix depends on OAUTH_CIMD_ALLOWED_HOSTS,
	// which the server binary checks in config.Load: here CIMD may be off on
	// purpose (OAUTH_CIMD_ACCEPT is the switch that cuts every CIMD client
	// off), and that must not stop the server from starting.
	for prefix, ceiling := range cfg.ClientProfiles.ScopeCeilingByClientIDPrefix {
		if err := toolprofile.ValidateClientIDPrefix(prefix); err != nil {
			return nil, fmt.Errorf("oauth: scope ceiling for client_id_prefix %q: %w", prefix, err)
		}
		if len(ceiling) == 0 {
			return nil, fmt.Errorf("oauth: scope ceiling for client_id_prefix %q is empty", prefix)
		}
		for _, sc := range ceiling {
			if !grantableScope(sc) {
				return nil, fmt.Errorf("oauth: scope ceiling for client_id_prefix %q names %q, which this server never grants", prefix, sc)
			}
		}
	}
	// The same checks for ceilings keyed by redirect_uri, plus the two that
	// apply to redirect_uri bindings: the callback must be one this server
	// could ever accept, and must not be the self-connect client's, whose
	// token the manage page needs unbounded.
	for uri, ceiling := range cfg.ClientProfiles.ScopeCeilingByRedirectURI {
		if uri == connectRedirectURI(cfg.Issuer) {
			return nil, fmt.Errorf("oauth: scope ceiling for redirect_uri %q: it is the built-in self-connect client's callback, which a bounded credential cannot use to open the manage page", uri)
		}
		if err := validateExactRedirectURI(uri); err != nil {
			return nil, fmt.Errorf("oauth: scope ceiling for redirect_uri %q can never match an authorization: %w", uri, err)
		}
		if len(ceiling) == 0 {
			return nil, fmt.Errorf("oauth: scope ceiling for redirect_uri %q is empty", uri)
		}
		for _, sc := range ceiling {
			if !grantableScope(sc) {
				return nil, fmt.Errorf("oauth: scope ceiling for redirect_uri %q names %q, which this server never grants", uri, sc)
			}
		}
	}
	return s, nil
}

// connectRedirectURI is the built-in self-connect client's one callback.
func connectRedirectURI(issuer string) string { return issuer + "/telegram/connect/done" }

// PreregisteredClient is a static public OAuth client seeded at construction.
// See Config.PreregisteredClients.
type PreregisteredClient struct {
	ClientID     string
	ClientName   string
	RedirectURIs []string
}

// validatePreregisteredClient applies the redirect_uri shape rules shared with
// dynamic registration (scheme, userinfo, backslash) to a static record. The
// host allowlist deliberately does not apply — exact registration is the
// boundary for these clients — but a fragment is rejected because RFC 6749
// §3.1.2 forbids it and an exact-match comparison would otherwise carry it
// into the redirect.
func validatePreregisteredClient(c PreregisteredClient) error {
	if strings.TrimSpace(c.ClientID) == "" {
		return errors.New("client_id is required")
	}
	// The prefix marks a pinned DCR registration, whose redirect_uri is
	// re-checked against DCRRedirectURIs at /oauth/authorize; a static client
	// carrying it would fail every login with a confusing error.
	if strings.HasPrefix(c.ClientID, db.PinnedClientIDPrefix) {
		return fmt.Errorf("client %q: client_id must not use the reserved %q prefix", c.ClientID, db.PinnedClientIDPrefix)
	}
	if len(c.RedirectURIs) == 0 {
		return fmt.Errorf("client %q: at least one redirect_uri is required", c.ClientID)
	}
	for _, raw := range c.RedirectURIs {
		if err := validateExactRedirectURI(raw); err != nil {
			return fmt.Errorf("client %q: %w", c.ClientID, err)
		}
	}
	return nil
}

// defaultTrustedProxyCIDRs are the cluster's own pod and service ranges —
// where the ingress that terminates every inbound request actually sits.
var defaultTrustedProxyCIDRs = []netip.Prefix{
	netip.MustParsePrefix("10.42.0.0/16"),
	netip.MustParsePrefix("10.43.0.0/16"),
}

// trustedProxyCIDRsFromEnv parses TRUSTED_PROXY_CIDRS: a comma-separated
// list of CIDRs. Called from New only when the caller left
// Config.TrustedProxyCIDRs nil.
//
// The env var being genuinely UNSET (not present in the environment) is
// what selects the safe cluster-default. Once it is present at all, an
// empty value or one whose entries all fail to parse degrades to an empty,
// non-nil slice — "trust nothing" — rather than silently falling back to
// the permissive default: a typo in the deployment manifest must not
// re-admit the header-spoofing hole this trust boundary exists to close.
func trustedProxyCIDRsFromEnv() []netip.Prefix {
	raw, present := os.LookupEnv("TRUSTED_PROXY_CIDRS")
	if !present {
		out := make([]netip.Prefix, len(defaultTrustedProxyCIDRs))
		copy(out, defaultTrustedProxyCIDRs)
		return out
	}
	out := []netip.Prefix{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			slog.Warn("oauth: TRUSTED_PROXY_CIDRS entry could not be parsed; ignoring it", "entry", part, "err", err)
			continue
		}
		out = append(out, p)
	}
	return out
}

// ConnectClientID is the client_id for the built-in self-connect OAuth client.
// It is pre-registered in oauth.New and used by internal/web/connect.go.
const ConnectClientID = "mctl_self_connect"

// ExchangeConnect redeems a one-time PKCE-bound authorization code on behalf
// of the built-in mctl_self_connect client. It mirrors the PKCE verification
// and scope resolution in handleTokenAuthCode but is callable in-process from
// the /telegram/connect/done handler, avoiding a loopback HTTP round-trip.
//
// The returned access token becomes the browser's mctl_connect_token cookie
// (internal/web/connect.go) and carries client_id=ConnectClientID. This is
// the only place such a token is minted: the token endpoint refuses this
// client's codes and refresh tokens. An error signals that the code was
// invalid, expired, or the PKCE verifier did not match.
func (s *Server) ExchangeConnect(ctx context.Context, code, verifier, clientID, redirectURI string) (string, error) {
	if code == "" || verifier == "" || clientID == "" || redirectURI == "" {
		return "", errors.New("invalid_request: code, verifier, client_id, redirect_uri are required")
	}
	if clientID != ConnectClientID {
		return "", fmt.Errorf("invalid_request: client_id must be %s", ConnectClientID)
	}
	if err := validPKCEString(verifier); err != nil {
		return "", fmt.Errorf("invalid_request: code_verifier %w", err)
	}

	var entry *authCode
	if s.useDB {
		dbCode, err := s.store.ConsumeOAuthCode(ctx, code, s.cfg.CodeTTL)
		if errors.Is(err, db.ErrOAuthNotFound) {
			return "", errors.New("invalid_grant: code not found, expired, or already used")
		}
		if err != nil {
			return "", fmt.Errorf("server_error: could not redeem code: %w", err)
		}
		entry = &authCode{
			ClientID:            dbCode.ClientID,
			RedirectURI:         dbCode.RedirectURI,
			CodeChallenge:       dbCode.CodeChallenge,
			CodeChallengeMethod: dbCode.ChallengeMethod,
			TelegramID:          dbCode.TelegramID,
			TelegramUsername:    dbCode.TelegramUsername,
			Scope:               dbCode.Scope,
			CreatedAt:           dbCode.CreatedAt,
		}
	} else {
		s.mu.Lock()
		var ok bool
		entry, ok = s.codes[code]
		if ok {
			if s.clock().Sub(entry.CreatedAt) > s.cfg.CodeTTL {
				delete(s.codes, code)
				ok = false
			} else {
				delete(s.codes, code)
			}
		}
		s.mu.Unlock()
		if !ok {
			return "", errors.New("invalid_grant: code not found, expired, or already used")
		}
	}
	if entry.ClientID != clientID {
		return "", errors.New("invalid_grant: client_id mismatch")
	}
	if entry.RedirectURI != redirectURI {
		return "", errors.New("invalid_grant: redirect_uri mismatch")
	}
	if !pkceVerify(verifier, entry.CodeChallenge) {
		return "", errors.New("invalid_grant: code_verifier does not match code_challenge")
	}

	groups, scopes, err := s.ResolveScopes(ctx, entry.TelegramID)
	if err != nil {
		return "", fmt.Errorf("server_error: could not resolve scopes: %w", err)
	}
	// Same bound as handleTokenAuthCode, so the two exchange paths mint the
	// same token for the same code even though this one is discarded.
	scopes = narrowGrant(scopes, entry.Scope)
	// The self-connect client cannot be given a ceiling through
	// MCP_CLIENT_PROFILES (its client_id is reserved), so this is a no-op
	// in any deployed configuration. It is here so that every exchange
	// path applies the ceiling in the same place, and mintAccessToken
	// refuses a token that skipped it.
	groups, scopes, ceilingApplied := s.applyClientScopeCeiling(clientID, entry.RedirectURI, groups, scopes)
	if ceilingApplied && len(scopes) == 0 {
		return "", errors.New("invalid_scope: " + ceilingLeavesNoScopeDescription)
	}
	tok, err := s.mintAccessToken(tokenOrigin{ClientID: clientID, RedirectURI: entry.RedirectURI, RedirectURIKnown: true},
		entry.TelegramID, entry.TelegramUsername, groups, scopes)
	if err != nil {
		return "", fmt.Errorf("server_error: could not mint token: %w", err)
	}
	return tok, nil
}

// StartSweeper runs a background loop that drops expired in-memory state.
// When useDB is true it also sweeps the DB OAuth tables and samples the
// OAuthPendingAuthSize gauge. Caller controls the lifetime via the stop channel.
func (s *Server) StartSweeper(stop <-chan struct{}, interval time.Duration) {
	if interval <= 0 {
		interval = 1 * time.Minute
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case now := <-t.C:
				s.sweep(now)
				s.sweepJTIs(now)
				s.sweepDB(now)
				s.samplePendingAuthGauge()
			}
		}
	}()
}

// sweepDB deletes expired rows from the Postgres OAuth tables. No-op when
// useDB is false. Errors are logged and not propagated — the in-memory sweeper
// is the authoritative gate; DB sweeping is a bounded-growth safety net.
func (s *Server) sweepDB(_ time.Time) {
	if !s.useDB || s.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, _, err := s.store.DeleteExpiredOAuthRows(ctx, s.cfg.CodeTTL); err != nil {
		s.logger().Warn("oauth db sweep failed", "err", err)
	}
	if _, err := s.store.DeleteExpiredClientAssertionJTIs(ctx); err != nil {
		s.logger().Warn("oauth db client assertion jti sweep failed", "err", err)
	}
	if s.cfg.ClientRegistrationTTL > 0 {
		if _, err := s.store.DeleteExpiredClientRegs(ctx, s.cfg.ClientRegistrationTTL); err != nil {
			s.logger().Warn("oauth db client_reg sweep failed", "err", err)
		}
	}
}

// samplePendingAuthGauge refreshes the mctl_oauth_pending_auth_size gauge.
// When useDB is true the count comes from the DB; otherwise from the in-memory
// map. No-op when no metrics registry is wired.
func (s *Server) samplePendingAuthGauge() {
	if s.metrics == nil {
		return
	}
	if s.useDB && s.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		n, err := s.store.CountOAuthPending(ctx, s.cfg.CodeTTL)
		if err != nil {
			s.logger().Warn("oauth pending_auth gauge sample failed", "err", err)
			return
		}
		s.metrics.SetOAuthPendingAuthSize(float64(n))
		return
	}
	// In-memory path.
	s.mu.Lock()
	n := len(s.pending)
	s.mu.Unlock()
	s.metrics.SetOAuthPendingAuthSize(float64(n))
}

func (s *Server) sweep(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.pending {
		if now.Sub(p.CreatedAt) > s.cfg.CodeTTL {
			delete(s.pending, k)
		}
	}
	for k, c := range s.codes {
		if now.Sub(c.CreatedAt) > s.cfg.CodeTTL {
			delete(s.codes, k)
		}
	}
	// Dynamic client registrations are kept for ClientRegistrationTTL.
	// Without this sweep the map grows unbounded because /oauth/register is
	// unauthenticated — a trivial public-API DoS vector.
	// Entries with a zero CreatedAt are built-in (pre-registered) clients that
	// must never be evicted.
	if s.cfg.ClientRegistrationTTL > 0 {
		for k, c := range s.clients {
			if c.CreatedAt.IsZero() || isPinnedClientID(k) {
				continue // built-in or pinned DCR client — never sweep
			}
			if now.Sub(c.CreatedAt) > s.cfg.ClientRegistrationTTL {
				delete(s.clients, k)
			}
		}
	}
	// Abandoned enable_access flows. Drop the entry only once the goroutine
	// could be cancelled; if a handler is mid-step (holds e.lock) keep the
	// entry so the user's in-flight flow is not silently invalidated — the
	// next sweep tick retries after the handler releases the lock.
	for k, e := range s.enables {
		if now.Sub(e.createdAt) > s.cfg.CodeTTL {
			if cancelEnableFlow(e) {
				delete(s.enables, k)
			}
		}
	}
	for k, d := range s.enablesDone {
		if now.Sub(d.at) > s.cfg.CodeTTL {
			delete(s.enablesDone, k)
		}
	}
	// Local Bridge activations. ActivationTTL is measured from createdAt for
	// both abandoned and resolved activations — dropActivation (not
	// unindexActivation) is correct here because the activation is genuinely
	// gone at this point, not merely finished; resolution itself already
	// unindexed it from the browser-reachable maps while keeping it pollable.
	for k, act := range s.activations {
		if now.Sub(act.createdAt) > s.cfg.ActivationTTL {
			s.dropActivation(act)
			_ = k // dropActivation removes by act.deviceCode, which is k here
		}
	}
	// Failed-submission rate-limiter entries, swept in the same pass.
	for k, w := range s.activationFails {
		if now.Sub(w.startedAt) > s.cfg.ActivationFailWindow {
			delete(s.activationFails, k)
		}
	}
	// /oauth/register attempt windows. Expired keys are dropped here so the
	// request path can evict in O(1) when the cap is hit instead of walking
	// the map under s.mu.
	for k, w := range s.registerHits {
		if now.Sub(w.startedAt) > s.cfg.RegisterRateWindow {
			delete(s.registerHits, k)
		}
	}
	// Device PoP nonces (issue-483). expiresAt is set at mint time from
	// DeviceNonceTTL, so this is a plain expiry check, not a createdAt/TTL
	// recomputation.
	for k, n := range s.deviceNonces {
		if now.After(n.expiresAt) {
			delete(s.deviceNonces, k)
		}
	}
}

// cancelEnableFlow best-effort cancels the background login goroutine of an
// enable_access session that is being dropped (swept or evicted). It runs
// under s.mu; the TryLock keeps it free of a lock-ordering hazard against the
// handler path (a handler holds e.lock, then may take s.mu).
//
// Returns true when it acquired e.lock (cancel applied, nothing left to do)
// and false when a handler currently holds e.lock. A false result means the
// caller must NOT drop the entry yet — a handler is mid-step and dropping it
// would silently invalidate the user's in-flight flow.
func cancelEnableFlow(e *enableSession) bool {
	if e.lock.TryLock() {
		if e.flow != nil && e.flow.cancel != nil {
			e.flow.cancel()
		}
		e.lock.Unlock()
		return true
	}
	return false
}

func (s *Server) endpointIdentityAllowed(tgID int64) bool {
	return s.cfg.EndpointTelegramID == 0 || tgID == s.cfg.EndpointTelegramID
}

// ResolveScopes maps a Telegram identity to a scope set. Four tiers, checked
// in this order:
//   - admins (TG_LOGIN_ADMINS env) → platform-admins: full telegram:* plus
//     admin:users.
//   - lookup-admins (TG_LOGIN_LOOKUP_ADMINS env) → admin-lookup:
//     admin:users:read only — the two read-only admin lookups, no telegram:*
//     messaging scopes and none of the admin write tools the flat
//     admin:users scope gates. For a lookup-only consumer (e.g. an operator
//     bot answering "who is Telegram user X") that must never need a
//     real/working MTProto session of its own. Checked after the full-admin
//     tier, so an id listed in both always resolves via the full-admin
//     branch above, unchanged.
//   - clients → clients: telegram:* for the user's own account (read/send/
//     pin), without admin:users. The client allowlist is the union of the
//     TG_LOGIN_CLIENTS env (bootstrap) and the runtime-managed
//     users.access_tier='client' column (set via the admin MCP tools).
//   - anyone else → no scopes; authenticates but fails the per-tool gate.
//
// telegram:messages:send is granted to clients too, but a real send stays
// gated by the per-account send_enabled flag — the scope alone does not let a
// client send. A DB error resolving the client tier is returned so the caller
// fails the token issuance rather than silently under-granting.
func (s *Server) ResolveScopes(ctx context.Context, tgID int64) (groups, scopes []string, err error) {
	if !s.endpointIdentityAllowed(tgID) {
		return nil, nil, nil
	}
	if s.cfg.AdminTelegramIDs[tgID] {
		granted := []string{
			"telegram:dialogs:read",
			"telegram:messages:read",
			"telegram:messages:send",
			"telegram:messages:pin",
			"admin:users",
			// account:manage (issue-483): an admin is also a Local Bridge
			// owner of their own account, so they get the same self-service
			// consent/revocation tools a client-tier owner gets -- on top
			// of, not instead of, admin:users's operator-recovery path
			// (set_account_send / revoke_local_bridge_device-for-any-user
			// stays admin:users-only; see design.md's open question on
			// admin-initiated device revocation).
			"account:manage",
		}
		if s.cfg.BroadcastOperatorTelegramIDs[tgID] {
			granted = append(granted, "admin:broadcast")
		}
		return []string{"platform-admins", "admins"}, granted, nil
	}
	// The lookup tier's scope is admin:users:read, NOT admin:users. That
	// distinction is the whole tier: admin:users is a single flat scope
	// gating nine MCP tools, only two of which are the read-only lookups
	// this tier exists for (list_telegram_identities, get_user_audit_log).
	// The other seven are writes -- set_telegram_access, set_account_send,
	// set_account_mode, provision_local_account, revoke_telegram_session,
	// revoke_worker_token and mint_worker_token -- plus three admin HTTP
	// mint routes (internal/agentapi's two handlers and
	// internal/workertoken's). Granting admin:users here would have handed
	// a "lookup-only" consumer every one of them, and mint_worker_token in
	// particular would have defeated this tier's own reason to exist: it
	// mints a credential for an ARBITRARY target account, and purpose
	// "local-bridge" adds send and pin. Withholding telegram:* from an
	// identity that can mint itself a sending credential for anyone is a
	// decorative restriction, not a boundary.
	//
	// admin:users:read is implicit-privileged the same way admin:users is:
	// granted here, never in DCRNegotiableScopes, and absent from both of
	// internal/workertoken's mint allowlists (which are subset-validated
	// against fixed literals), so no worker or device credential can ever
	// carry it.
	//
	// Checked before the client tier, so lookup-admin membership WINS over
	// it: an id in both LookupAdminTelegramIDs and the client allowlist (env
	// TG_LOGIN_CLIENTS or a DB access_tier) resolves to admin:users:read
	// alone and keeps none of the telegram:* scopes. That is deliberate --
	// the two are meant to be disjoint populations, a lookup admin being an
	// operator bot rather than a messaging account -- and listing an id in
	// both is a configuration mistake, not a way to combine the bundles. It
	// resolves quietly rather than erroring because the alternative is
	// failing a login over a config typo; the precedence is pinned by
	// TestResolveScopes_Tiers so it cannot be swapped unnoticed. The
	// background executor's agentSendGate mirrors this precedence
	// explicitly (cmd/server/agentsendgate.go) -- it reconstructs send
	// capability from the same tier inputs without calling this function,
	// so a tier added here and not there is a silent divergence.
	//
	// It is also checked before isClientTier's database call, so THIS
	// FUNCTION resolves a statically-listed lookup admin without touching the
	// DB, the same way an AdminTelegramIDs entry above does. That is a
	// property of scope resolution only -- it is NOT a login-wide guarantee
	// that static tiers survive a database outage. handleTelegramCallback
	// needs the database well before it reaches any tier logic
	// (EnsureUserByTelegramID for the user row, GetAccessTier in the
	// auto-approve block, and CheckSessionValid, whose default branch is an
	// explicit 500), so a DB outage fails the callback for every tier
	// including env-only admins.
	if s.cfg.LookupAdminTelegramIDs[tgID] {
		return []string{"admin-lookup"}, []string{"admin:users:read"}, nil
	}
	isClient, err := s.isClientTier(ctx, tgID)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve client tier: %w", err)
	}
	if isClient {
		return []string{"clients"}, []string{
			"telegram:dialogs:read",
			"telegram:messages:read",
			"telegram:messages:send",
			"telegram:messages:pin",
			// account:manage (issue-483): lets a client-tier owner call
			// set_send_consent / revoke_local_bridge_device for their OWN
			// account without admin:users. Deliberately never granted to a
			// worker or device credential -- see scopes.go's comment on
			// this scope and internal/workertoken's allowlists.
			"account:manage",
		}, nil
	}
	return nil, nil, nil
}

// isClientTier reports whether tgID is in the client tier. The DB
// users.access_tier column is authoritative when set explicitly; when it is
// unset (NULL / no row) the TG_LOGIN_CLIENTS env allowlist is the bootstrap
// fallback. This ordering lets set_telegram_access(tier="none") revoke even an
// env-listed client. Both ResolveScopes and the handleTelegramCallback
// enable_access gate use it, so the two stay consistent.
func (s *Server) isClientTier(ctx context.Context, tgID int64) (bool, error) {
	tier, err := s.store.GetAccessTier(ctx, tgID)
	if err != nil {
		return false, err
	}
	switch tier {
	case db.TierClient:
		return true, nil
	case db.TierNone:
		return false, nil
	default: // unset
		// Open registration: an un-tiered user is a client by default.
		// An explicit DB "none" (above) still bans them.
		if s.cfg.AutoApproveClients {
			return true, nil
		}
		// Otherwise fall back to the env bootstrap allowlist.
		return s.cfg.ClientTelegramIDs[tgID], nil
	}
}

// Register mounts the OAuth handlers onto the supplied router. Each route is
// idempotent — Register may be called once at server boot.
func (s *Server) Register(mux Router) {
	mux.Get("/.well-known/oauth-authorization-server", s.handleAuthorizationServerMetadata)
	mux.Get("/oauth/authorize", s.handleAuthorize)
	// /oauth/telegram/callback is GET: Telegram's OIDC provider 302-redirects
	// the browser here with ?code=&state=. The unguessable server-side `state`
	// bound to a pending entry, plus the Telegram-leg PKCE verifier replayed at
	// the token exchange, are what tie the callback to a real authorize request.
	mux.Get("/oauth/telegram/callback", s.handleTelegramCallback)
	mux.Post("/oauth/token", s.handleToken)
	mux.Post("/oauth/revoke", s.handleRevoke)
	mux.Post("/oauth/register", s.handleClientRegistration)
	// In-browser "enable message access" flow. Public (no auth gate): the
	// caller's identity is carried by the unguessable "es" token minted at
	// the Telegram callback, which also serves as the CSRF token.
	mux.Post("/oauth/telegram/enable_access/permissions", s.handleEnablePermissions)
	mux.Post("/oauth/telegram/enable_access/start", s.handleEnableStart)
	mux.Post("/oauth/telegram/enable_access/code", s.handleEnableCode)
	mux.Post("/oauth/telegram/enable_access/password", s.handleEnablePassword)
	// Web QR login (#901). Registered unconditionally like /oauth/demo/login;
	// every handler answers 404 unless EnableAccessQREnabled is set. The
	// status page is a GET for its meta refresh and carries the "es" token
	// in a path-scoped cookie, never in its URL.
	mux.Post("/oauth/telegram/enable_access/qr", s.handleEnableQRStart)
	mux.Get(enableQRStatusPath, s.handleEnableQRStatus)
	mux.Post("/oauth/telegram/enable_access/qr/cancel", s.handleEnableQRCancel)
	// Reviewer/demo auth-mode. Registered unconditionally; the handler is a
	// no-op (404-equivalent) unless DemoReviewerEnabled is set, so a route
	// table is stable across config. CSRF/state is carried by the server-side
	// "state" token minted at /oauth/authorize.
	mux.Post("/oauth/demo/login", s.handleDemoLogin)
	// Local Bridge self-service device activation (issue #482). /start and
	// /poll are unauthenticated API endpoints for the CLI; the GET/POST pair
	// at /local-bridge/activate is the browser-driven user_code + Telegram
	// OIDC leg; /consent is the explicit, CSRF-protected approval that alone
	// authorises the database writes. See local_bridge_activate.go.
	mux.Post("/api/local-bridge/activate/start", s.handleActivateStart)
	mux.Get("/local-bridge/activate", s.handleActivateForm)
	mux.Post("/local-bridge/activate", s.handleActivateVerify)
	mux.Post("/local-bridge/activate/consent", s.handleActivateConsent)
	mux.Post("/api/local-bridge/activate/poll", s.handleActivatePoll)
	// Self-service device credential issuance/refresh (issue-483). All three
	// are unauthenticated-but-device_id-scoped, like /activate/start: the
	// device_id is a 128-bit crypto/rand value, so this is "possession of
	// the id" gated further by Ed25519 proof of possession, not "no auth at
	// all". See local_bridge_credential.go.
	mux.Post("/api/local-bridge/devices/{device_id}/nonce", s.handleDeviceNonce)
	mux.Post("/api/local-bridge/devices/{device_id}/credential", s.handleDeviceCredential)
	mux.Post("/api/local-bridge/devices/{device_id}/refresh", s.handleDeviceRefresh)
}

// Router is the minimum chi.Router surface we depend on. Lets us write
// handler tests without pulling chi into the test deps.
type Router interface {
	Get(pattern string, h http.HandlerFunc)
	Post(pattern string, h http.HandlerFunc)
}

// ----- /.well-known/oauth-authorization-server -----

// MetadataDocument is the RFC 8414 document this authorization server
// publishes for issuer at /.well-known/oauth-authorization-server, without
// the fields that depend on CIMD advertising. The handler serves exactly this
// map plus those fields, so a caller in the same process that needs the
// document (the PA's tg server, whose issuer is this server: #1318 G6) reads
// it here instead of fetching its own public URL, which no pod answers while
// a Recreate rollout is starting the only one.
func MetadataDocument(issuer string) map[string]any {
	return map[string]any{
		"issuer":                                     issuer,
		"authorization_endpoint":                     issuer + "/oauth/authorize",
		"token_endpoint":                             issuer + "/oauth/token",
		"registration_endpoint":                      issuer + "/oauth/register",
		"revocation_endpoint":                        issuer + "/oauth/revoke",
		"response_types_supported":                   []string{"code"},
		"grant_types_supported":                      []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":           []string{"S256"},
		"token_endpoint_auth_methods_supported":      []string{"none"},
		"revocation_endpoint_auth_methods_supported": []string{"none"},
		// scopes_supported intentionally omits admin:users — that scope is
		// implicit-privileged (granted by ResolveScopes based on
		// TG_LOGIN_ADMINS membership, not negotiable via DCR). Advertising
		// it would cause DCR clients (ChatGPT, claude.ai) to request it
		// for every user; client-tier users would then see "not all
		// requested permissions were granted" warnings even though the
		// token works correctly. Admins still receive admin:users in the
		// JWT scopes claim; MCP per-tool gates check the claim, not this
		// metadata field.
		"scopes_supported": DCRNegotiableScopes,
	}
}

func (s *Server) handleAuthorizationServerMetadata(w http.ResponseWriter, _ *http.Request) {
	body := MetadataDocument(s.cfg.Issuer)
	// CIMD and private_key_jwt are announced together and only when
	// advertising is on: announcing private_key_jwt alone could steer a DCR
	// client toward a method /oauth/register never grants.
	if s.cimdAdvertised() {
		body["client_id_metadata_document_supported"] = true
		body["token_endpoint_auth_methods_supported"] = []string{cimd.AuthMethodNone, cimd.AuthMethodPrivateKeyJWT}
		body["token_endpoint_auth_signing_alg_values_supported"] = cimd.SigningAlgs()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_ = json.NewEncoder(w).Encode(body)
}

// ----- /oauth/authorize -----

// handleAuthorize validates the client params, persists pending state, and
// 302-redirects the browser to Telegram's OIDC authorization endpoint. The
// authorization code is delivered back to the MCP client only later, by
// handleTelegramCallback, once Telegram has authenticated the user.
func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	clientID := q.Get("client_id")
	redirectURI := q.Get("redirect_uri")
	state := q.Get("state")
	codeChallenge := q.Get("code_challenge")
	codeChallengeMethod := q.Get("code_challenge_method")
	responseType := q.Get("response_type")
	scope := q.Get("scope")

	if responseType != "code" {
		s.writeAuthorizeError(w, "unsupported_response_type", "only response_type=code is supported")
		return
	}
	if clientID == "" || redirectURI == "" {
		s.writeAuthorizeError(w, "invalid_request", "client_id and redirect_uri are required")
		return
	}
	if codeChallenge == "" || codeChallengeMethod != "S256" {
		s.writeAuthorizeError(w, "invalid_request", "PKCE S256 is required (code_challenge + code_challenge_method=S256)")
		return
	}
	if err := validPKCEString(codeChallenge); err != nil {
		s.writeAuthorizeError(w, "invalid_request", "code_challenge "+err.Error())
		return
	}
	// Bound client-controlled strings. /oauth/authorize is unauthenticated and
	// stores each request in the in-memory pending map; without length limits an
	// attacker can fill entries with near-header-limit strings and drive the
	// process to OOM before TTL eviction fires.
	if len(clientID) > maxClientIDBytes {
		s.writeAuthorizeError(w, "invalid_request", "client_id exceeds 256 bytes")
		return
	}
	if len(redirectURI) > 2048 {
		s.writeAuthorizeError(w, "invalid_request", "redirect_uri exceeds 2048 bytes")
		return
	}
	// state is an opaque pass-through the client echoes back on redirect. The
	// OpenAI Apps platform packs a base64 relay blob (oauth_id, app_id,
	// version_id, org_id, target_uri) into it that already runs ~525 bytes, and
	// can grow with longer target URIs, so the cap must clear that with headroom
	// while still bounding the in-memory pending entry against OOM abuse.
	if len(state) > 4096 {
		s.writeAuthorizeError(w, "invalid_request", "state exceeds 4096 bytes")
		return
	}
	if len(scope) > 1024 {
		s.writeAuthorizeError(w, "invalid_request", "scope exceeds 1024 bytes")
		return
	}
	if err := s.validateClient(r.Context(), clientID, redirectURI); err != nil {
		if errors.Is(err, errCIMDUnavailable) {
			// Retryable, like the token endpoint's answer to the same
			// condition: nothing about the client was observed.
			s.countCIMDUnavailable(authorizeRoute, err)
			w.Header().Set("Retry-After", "30")
			s.writeAuthorizeErrorStatus(w, "temporarily_unavailable", err.Error(), http.StatusServiceUnavailable)
			return
		}
		s.writeAuthorizeError(w, "invalid_client", err.Error())
		return
	}

	// Diagnostic: capture exactly what the MCP client requests, so we can
	// reconcile scope mismatches surfaced by DCR clients' UI. Emitted only
	// after the length-bounded + validateClient gates — an unauthenticated
	// caller cannot drive log volume past 4 KB per accepted request. PII-
	// safe: scope is opaque OAuth strings, state/code_challenge are random
	// tokens (len-only), redirect_uri is observed at the host level.
	{
		ru, _ := url.Parse(redirectURI)
		host := ""
		if ru != nil {
			host = ru.Host
		}
		extraParams := make([]string, 0, len(q))
		for k := range q {
			switch k {
			case "client_id", "redirect_uri", "state", "code_challenge",
				"code_challenge_method", "response_type", "scope":
			default:
				extraParams = append(extraParams, k)
			}
		}
		sort.Strings(extraParams)
		s.logger().Info("oauth: authorize request",
			"user_agent", r.Header.Get("User-Agent"),
			"client_id", clientID,
			"redirect_uri_host", host,
			"redirect_uri", redirectForLog(redirectURI),
			"response_type", responseType,
			"scope", scope,
			"state_len", len(state),
			"code_challenge_method", codeChallengeMethod,
			"extra_query_params", strings.Join(extraParams, ","),
		)
	}

	// Persist pending state, indexed by a fresh random server-side state token.
	// We DO NOT trust the client-supplied state — that survives only as a
	// pass-through value the OIDC callback echoes back on redirect.
	//
	// nonce binds the id_token Telegram returns to this request; tgVerifier is
	// the Telegram-leg PKCE verifier (its challenge goes to Telegram, the
	// verifier is replayed at the token exchange). Both are kept server-side.
	serverState := randomToken(32)
	nonce := randomToken(16)
	acq := s.acquisitionFromRequest(redirectURI)
	tgVerifier, tgChallenge := pkceChallenge()
	now := s.clock()
	if s.useDB {
		// Persist to Postgres; skip the in-memory map so reads on other replicas
		// resolve the same entry.
		// Cap enforcement is best-effort under concurrent load: evict and insert
		// are separate round-trips with no transaction between them, so N
		// concurrent requests near the cap boundary can each skip eviction and
		// all insert, temporarily exceeding MaxPendingAuth by at most N. The
		// sweeper converges the count back below the cap within its next tick.
		if err := s.store.EvictOldestOAuthPendingIfOver(r.Context(), s.cfg.MaxPendingAuth, s.cfg.CodeTTL); err != nil {
			s.logger().Warn("oauth: pending_auth eviction failed", "err", err)
		}
		if err := s.store.InsertOAuthPending(r.Context(), db.OAuthPendingAuth{
			State:           serverState,
			ClientID:        clientID,
			RedirectURI:     redirectURI,
			ClientState:     state,
			CodeChallenge:   codeChallenge,
			ChallengeMethod: codeChallengeMethod,
			Scope:           scope,
			Nonce:           nonce,
			TGCodeVerifier:  tgVerifier,
			Acquisition:     acq,
			CreatedAt:       now,
		}); err != nil {
			s.logger().Error("oauth: persist pending_auth failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	} else {
		s.mu.Lock()
		// Bound the pending map. /oauth/authorize is unauthenticated; without a
		// cap an attacker could push enough authorize requests to OOM the
		// process before any individual entry hits its TTL. The eviction is a
		// linear scan but only fires when we are at the limit, and we are
		// already under the mutex.
		if s.cfg.MaxPendingAuth > 0 && len(s.pending) >= s.cfg.MaxPendingAuth {
			var oldestKey string
			var oldestAt time.Time
			for k, p := range s.pending {
				if oldestKey == "" || p.CreatedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = p.CreatedAt
				}
			}
			if oldestKey != "" {
				delete(s.pending, oldestKey)
			}
		}
		s.pending[serverState] = &pendingAuth{
			ClientID:            clientID,
			RedirectURI:         redirectURI,
			State:               state,
			CodeChallenge:       codeChallenge,
			CodeChallengeMethod: codeChallengeMethod,
			Scope:               scope,
			Nonce:               nonce,
			TGCodeVerifier:      tgVerifier,
			Acquisition:         acq,
			CreatedAt:           now,
		}
		s.mu.Unlock()
	}

	tgURL := s.tgoidc.AuthCodeURL(serverState, nonce, tgChallenge)

	// Reviewer/demo auth-mode: instead of redirecting straight to Telegram,
	// render a chooser offering both the normal Telegram sign-in and a
	// password-gated reviewer path. The reviewer form posts the server-side
	// state to /oauth/demo/login, which authenticates as the pre-provisioned
	// demo identity without the live Telegram OIDC login. Off by default, so
	// the normal redirect below is unchanged for every other deployment.
	if s.cfg.DemoReviewerEnabled {
		renderDemoChooser(w, demoChooserPage{
			Issuer:      s.cfg.Issuer,
			TelegramURL: tgURL,
			State:       serverState,
		})
		return
	}

	// Hand the browser to Telegram's OIDC authorization endpoint. Telegram
	// renders its own account-selection and consent screen, then 302s back to
	// /oauth/telegram/callback with ?code=&state=serverState. tgChallenge is
	// the Telegram-leg PKCE challenge — independent of the MCP client's
	// codeChallenge held in pending and verified later at /oauth/token.
	http.Redirect(w, r, tgURL, http.StatusFound)
}

func (s *Server) writeAuthorizeError(w http.ResponseWriter, code, desc string) {
	s.writeAuthorizeErrorStatus(w, code, desc, http.StatusBadRequest)
}

func (s *Server) writeAuthorizeErrorStatus(w http.ResponseWriter, code, desc string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

// ----- /oauth/telegram/callback -----

// Reason vocabulary for logCallbackReject / the prefetch-refusal log line.
// Duplicated (not shared) from internal/web/connect.go: that package must not
// import this one, so the shared values are kept in sync by the per-branch
// regression tests in both packages rather than by a shared import.
//
// Both the in-memory and the DB-backed pending store distinguish
// expired_state from unknown_state: db.Store.ConsumeOAuthPending returns
// db.ErrOAuthExpired (wrapping db.ErrOAuthNotFound) for a row that existed
// but was past its TTL, checked below before the plain ErrOAuthNotFound case.
const (
	reasonMissingState    = "missing_state"
	reasonMissingCode     = "missing_code"
	reasonOIDCError       = "oidc_error"
	reasonUnknownState    = "unknown_state"
	reasonExpiredState    = "expired_state"
	reasonExchangeFailed  = "exchange_failed"
	reasonPrefetchRefused = "prefetch_refused"
)

// callbackRoute is the route label mctl_login_callback_rejected_total carries
// for /oauth/telegram/callback.
const callbackRoute = "oauth_callback"

// countCallbackReject counts one rejected callback. No-op when no metrics
// registry is wired.
func (s *Server) countCallbackReject(reason string) {
	if s.metrics != nil {
		s.metrics.CountLoginCallbackRejected(callbackRoute, reason)
	}
}

// isPrefetch reports whether r looks like a browser or crawler prefetch
// rather than a real navigation, per the Sec-Purpose / legacy Purpose
// request headers. See internal/web/connect.go's identical helper.
//
// Best-effort. Safari sends no prefetch-purpose header at all, and Firefox's
// legacy X-moz: prefetch is not matched, so a 204 here proves a prefetch but
// a 200 does not prove a real navigation.
func isPrefetch(r *http.Request) bool {
	if strings.Contains(strings.ToLower(r.Header.Get("Sec-Purpose")), "prefetch") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Purpose")), "prefetch")
}

// canaryStatePrefix is the prefix the monitoring canary puts on the state of
// its deliberate unknown_state probe (cmd/canary/loginpath.go).
const canaryStatePrefix = "canary-"

// logUnknownStateReject records an unknown_state rejection. The canary probes
// this path on purpose every ten minutes, so its rejection is expected and is
// logged at Info; a Warn line for it was indistinguishable from a real user's
// failed sign-in and was about all the callback Warn lines there were. The
// rejection is still counted, so the metric is unchanged, and the prefix only
// lowers a log level: anyone can send it, and doing so gains nothing but a
// quieter log line for a request that was refused anyway.
func (s *Server) logUnknownStateReject(r *http.Request, serverState string) {
	if !strings.HasPrefix(serverState, canaryStatePrefix) {
		s.logCallbackReject(r, reasonUnknownState)
		return
	}
	s.countCallbackReject(reasonUnknownState)
	s.logger().Info("oauth: callback request rejected",
		"route", "/oauth/telegram/callback",
		"reason", reasonUnknownState,
		"prefetch", isPrefetch(r),
		"probe", "canary")
}

// logCallbackReject emits one WARN line for a rejected /oauth/telegram/callback
// request. Attributes are deliberately limited to route, reason and the
// prefetch boolean — never code, state, or a cookie value. prefetch is always
// false here — the guard above returns 204 before any reject path — and is
// retained deliberately so one prefetch= query matches every line both
// routes emit. It also counts the rejection.
func (s *Server) logCallbackReject(r *http.Request, reason string) {
	s.countCallbackReject(reason)
	s.logger().Warn("oauth: callback request rejected",
		"route", "/oauth/telegram/callback",
		"reason", reason,
		"prefetch", isPrefetch(r))
}

// handleTelegramCallback receives Telegram's OIDC redirect: ?code=&state= on
// success, or ?error=&state= when the user cancelled or Telegram refused. It
// consumes the pending entry, exchanges the code for a JWKS-verified id_token,
// resolves the Telegram identity, issues an authorization_code, and redirects
// the browser to the MCP client's redirect_uri.
func (s *Server) handleTelegramCallback(w http.ResponseWriter, r *http.Request) {
	// Prefetch refusal comes before anything else, including the Local Bridge
	// activation dispatch below: a browser or crawler prefetch of this
	// single-use URL must not consume any pending state a real click still
	// needs.
	if isPrefetch(r) {
		s.countCallbackReject(reasonPrefetchRefused)
		s.logger().Info("oauth: callback request rejected",
			"route", "/oauth/telegram/callback",
			"reason", reasonPrefetchRefused,
			"prefetch", true)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Vary", "Sec-Purpose, Purpose")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	q := r.URL.Query()
	serverState := q.Get("state")
	if serverState == "" {
		s.logCallbackReject(r, reasonMissingState)
		http.Error(w, "missing state", http.StatusBadRequest)
		return
	}

	// Local Bridge activation dispatch. Must run BEFORE the pendingAuth
	// lookup below and BEFORE any other check: a state minted by
	// handleActivateVerify never appears in s.pending, so this is a pure
	// addition with no behavioral change for any state /oauth/authorize
	// minted. isActivation false falls straight through unchanged.
	s.mu.Lock()
	act, isActivation := s.activationsByState[serverState]
	var actVerifier, actNonce string
	if isActivation {
		delete(s.activationsByState, serverState)
		// Copy under the lock — never read act.oidcVerifier/act.oidcNonce
		// again after Unlock, including inside finishActivation: a concurrent
		// form submission for the same activation can rewrite those fields
		// while the exchange is in flight, which in Go is a genuine data
		// race, not merely a stale read.
		actVerifier, actNonce = act.oidcVerifier, act.oidcNonce
	}
	s.mu.Unlock()
	if isActivation {
		// Login-CSRF binding: this callback is only honoured for the browser
		// that submitted the user_code on this activation. Without this check
		// the user_code step is bypassable — the attacker can type their own
		// code in their own browser, capture the resulting Telegram
		// authorization URL, and forward that URL to the victim, whose
		// sign-in would otherwise land on the attacker's activation having
		// never seen the code entry form. Refuse before doing anything else;
		// never fall through to the pendingAuth path below.
		c, cerr := r.Cookie(activationStateCookieName)
		if cerr != nil || !hmac.Equal([]byte(hashActivationState(serverState)), []byte(c.Value)) {
			s.denyActivation(act, "verification link was opened in a different browser or has expired")
			clearActivationStateCookie(w)
			renderActivationError(w, "That sign-in link is no longer valid. Return to your terminal and run the activation command again.")
			return
		}
		clearActivationStateCookie(w) // single use
		s.finishActivation(w, r, act, q, actVerifier, actNonce)
		return
	}

	// Consume the pending entry up front — state is single-use whatever the
	// outcome, so an error redirect cannot be replayed against a fresh code.
	var pending *pendingAuth
	if s.useDB {
		dbPA, err := s.store.ConsumeOAuthPending(r.Context(), serverState, s.cfg.CodeTTL)
		if errors.Is(err, db.ErrOAuthExpired) {
			s.logCallbackReject(r, reasonExpiredState)
			renderEnableReused(w, "That sign-in link was already used or has expired. Close this page and start connecting again from your MCP client.")
			return
		}
		if errors.Is(err, db.ErrOAuthNotFound) {
			s.logUnknownStateReject(r, serverState)
			renderEnableReused(w, "That sign-in link was already used or has expired. Close this page and start connecting again from your MCP client.")
			return
		}
		if err != nil {
			s.logger().Error("oauth: consume pending_auth failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		pending = &pendingAuth{
			ClientID:            dbPA.ClientID,
			RedirectURI:         dbPA.RedirectURI,
			State:               dbPA.ClientState,
			CodeChallenge:       dbPA.CodeChallenge,
			CodeChallengeMethod: dbPA.ChallengeMethod,
			Scope:               dbPA.Scope,
			Nonce:               dbPA.Nonce,
			TGCodeVerifier:      dbPA.TGCodeVerifier,
			Acquisition:         dbPA.Acquisition,
			CreatedAt:           dbPA.CreatedAt,
		}
	} else {
		s.mu.Lock()
		var ok bool
		pending, ok = s.pending[serverState]
		delete(s.pending, serverState)
		s.mu.Unlock()
		if !ok {
			s.logUnknownStateReject(r, serverState)
			renderEnableReused(w, "That sign-in link was already used or has expired. Close this page and start connecting again from your MCP client.")
			return
		}
		// Defensive TTL check: the background sweeper drops stale entries on a
		// timer, but a callback arriving in the gap between expiry and the next
		// sweep tick would still be served if we only relied on map presence.
		// CodeTTL bounds how long we trust serverState; reject if exceeded.
		if s.clock().Sub(pending.CreatedAt) > s.cfg.CodeTTL {
			s.logCallbackReject(r, reasonExpiredState)
			renderEnableReused(w, "That sign-in link was already used or has expired. Close this page and start connecting again from your MCP client.")
			return
		}
	}

	// The user cancelled at oauth.telegram.org, or Telegram refused the
	// request. The pending entry is already consumed above; show a friendly
	// page rather than a 500 or a blank screen.
	if oidcErr := q.Get("error"); oidcErr != "" {
		s.logCallbackReject(r, reasonOIDCError)
		renderEnableError(w, "Telegram sign-in was not completed ("+sanitizeOIDCError(oidcErr)+"). Close this page and try connecting again from your MCP client.")
		return
	}
	code := q.Get("code")
	if code == "" {
		s.logCallbackReject(r, reasonMissingCode)
		renderEnableError(w, "Telegram sign-in did not return an authorization code. Close this page and try again.")
		return
	}

	// Server-to-server token exchange + id_token verification. The Telegram-leg
	// PKCE verifier and the nonce are replayed from the pending entry; neither
	// was ever exposed to the browser.
	identity, err := s.tgoidc.Exchange(r.Context(), code, pending.TGCodeVerifier, pending.Nonce)
	if err != nil {
		// The raw error may embed Telegram's token-endpoint response body
		// (oauth2.RetrieveError), which can carry a Telegram user id — log it
		// server-side, return an opaque message to the browser.
		s.countCallbackReject(reasonExchangeFailed)
		s.logger().Error("telegram OIDC token exchange failed",
			"route", "/oauth/telegram/callback",
			"reason", reasonExchangeFailed,
			"prefetch", isPrefetch(r),
			"err", err)
		http.Error(w, "telegram authentication failed", http.StatusUnauthorized)
		return
	}
	if identity.TelegramID <= 0 {
		// The primary migration path keys on the numeric `id` claim (#48). An
		// id_token carrying only an opaque `sub` is the documented contingency
		// and is not handled here — fail loudly rather than mint a token for an
		// unresolved identity.
		http.Error(w, "telegram id_token carried no usable Telegram user id", http.StatusUnauthorized)
		return
	}

	if !s.endpointIdentityAllowed(identity.TelegramID) {
		http.Error(w, "Telegram account is not permitted on this endpoint", http.StatusForbidden)
		return
	}

	// A catalogue authorization goes to the callback every Cloudflare account
	// shares, so only an admin may complete one. Checked before any user row
	// is created.
	catalogue := isCatalogueGrant(pending.ClientID, pending.RedirectURI)
	if catalogue && !s.cfg.AdminTelegramIDs[identity.TelegramID] {
		s.logger().Warn("oauth: catalogue authorization refused: not an admin", "client_id", pending.ClientID)
		http.Error(w, "Telegram account is not permitted for this client", http.StatusForbidden)
		return
	}

	// Bind the Telegram identity to an internal users row. EnsureUserByTelegramCapture
	// is keyed by telegram_login_id (same as EnsureUserByTelegramID), so the
	// MTProto session the enable_access flow provisions below lands on the
	// SAME users.id this token resolves to on later /mcp calls — closing the
	// duplicate-identity gap the old CLI (github_login-keyed) login left
	// open. Unlike EnsureUserByTelegramID this also captures first/last name
	// into their own columns with explicit provenance (identity_source =
	// telegram_oidc) — see internal/db.TelegramIdentityCapture.
	uid, err := s.store.EnsureUserByTelegramCapture(r.Context(), db.TelegramIdentityCapture{
		TelegramID:  identity.TelegramID,
		Username:    identity.Username,
		FirstName:   identity.FirstName,
		LastName:    identity.LastName,
		Source:      "telegram_oidc",
		CapturedAt:  time.Now().UTC(),
		Acquisition: toDBAcquisition(acquisitionForCallback(pending, s.clock())),
	})
	if err != nil {
		s.logger().Error("ensure user failed", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// A catalogue grant calls nothing, so it needs no Telegram session, no
	// access tier and no bot probe: issue the code now.
	if catalogue {
		s.logger().Info("oauth: catalogue authorization admitted", "client_id", pending.ClientID, "user_id", uid)
		s.issueAuthCode(w, r, oauthCtx{
			ClientID:      pending.ClientID,
			RedirectURI:   pending.RedirectURI,
			CodeChallenge: pending.CodeChallenge,
			ClientState:   pending.State,
			Scope:         pending.Scope,
			TelegramID:    identity.TelegramID,
			Username:      identity.Username,

			UserID:          uid,
			SignInStartedAt: pending.CreatedAt,
		})
		return
	}

	// telegram:bot_access signal. Only an observed grant is recorded; unknown
	// writes nothing. Best-effort: never fails the sign-in. reported_scope is
	// what Telegram returned, kept so the signal can be checked against it.
	signal := string(identity.BotAccess)
	if signal == "" {
		signal = string(telegramoidc.BotAccessUnknown)
	}
	s.logger().Info("telegram oidc sign-in", "bot_access_signal", signal, "reported_scope", identity.ReportedScope)
	if identity.BotAccess == telegramoidc.BotAccessGranted {
		if _, err := s.store.RecordOIDCBotAccessGrant(r.Context(), uid, time.Now().UTC(), notify.SourceOIDCBotAccess); err != nil {
			s.logger().Error("record oidc bot access grant failed", "err", err)
		}
	} else if s.cfg.BotChatProbe != nil {
		s.probeBotChat(r.Context(), uid, identity.TelegramID)
	}

	// When open registration is on (AutoApproveClients), materialize the
	// transient client grant to DB so admin tools reflect the real tier and
	// revokes stay unambiguous. Only writes on first sign-in (dbTier=="");
	// an explicit "none" set by an admin is never overwritten. The whole
	// block is best-effort: the transient grant in isClientTier already
	// covers the user regardless, so a DB read/write hiccup here must not
	// turn an otherwise-valid sign-in into an HTTP 500.
	//
	// A statically-listed lookup admin is exempt. Without the exemption its
	// first sign-in finds dbTier=="" and persists access_tier='client' --
	// harmless while the id stays in TG_LOGIN_LOOKUP_ADMINS, since both
	// ResolveScopes and agentSendGate.hasSendScope check that allowlist
	// BEFORE the client tier, but a trap on removal: taking the bot out of
	// the allowlist when it is rotated out would PROMOTE it to the full
	// client tier off the persisted row (telegram:* plus account:manage)
	// instead of dropping it to no scopes. Operators reasonably read
	// "remove from the allowlist" as de-provisioning, so removal has to mean
	// removal. It also keeps the bot from showing up as a client in
	// list_telegram_identities and in the new-client digest.
	//
	// Guarded with !AdminTelegramIDs for the same reason every other tier
	// site is (ResolveScopes' branch order, the enable_access routing below
	// that reuses this same isLookupOnly, agentSendGate.hasSendScope):
	// full-admin membership wins over a dual listing everywhere, so a full
	// admin who is also listed as a lookup admin keeps the normal
	// materialization. Nothing about their scopes changes either way --
	// those come from the env allowlist -- but letting the exemption fire
	// for them would leave one site disagreeing with the rest about what a
	// dual listing means.
	isLookupOnly := s.cfg.LookupAdminTelegramIDs[identity.TelegramID] &&
		!s.cfg.AdminTelegramIDs[identity.TelegramID]
	if s.cfg.AutoApproveClients && !isLookupOnly {
		dbTier, err := s.store.GetAccessTier(r.Context(), identity.TelegramID)
		if err != nil {
			s.logger().Error("get access tier for auto-grant failed", "err", err)
			// non-fatal: skip the write, transient grant in isClientTier still covers this user
		}
		if err == nil && dbTier == "" {
			if err := s.store.SetAccessTier(r.Context(), identity.TelegramID, db.TierClient); err != nil {
				s.logger().Error("auto-set client tier failed", "telegram_id", identity.TelegramID, "err", err)
				// non-fatal: transient grant in isClientTier still covers this user
			} else {
				s.logger().Info("auto-granted client tier on sign-in", "telegram_id", identity.TelegramID)
			}
		}
	}

	oc := oauthCtx{
		ClientID:      pending.ClientID,
		RedirectURI:   pending.RedirectURI,
		CodeChallenge: pending.CodeChallenge,
		ClientState:   pending.State,
		Scope:         pending.Scope,
		TelegramID:    identity.TelegramID,
		Username:      identity.Username,

		UserID:          uid,
		SignInStartedAt: pending.CreatedAt,
	}

	// If the user already has a usable MTProto session, hand back the
	// authorization code immediately. Otherwise walk admins and clients
	// through the in-browser enable_access flow to provision one. A user who
	// will receive no scopes gets the code regardless: an MTProto session
	// would be unusable for them — no point collecting their phone number.
	_, sessErr := s.store.CheckSessionValid(r.Context(), uid)
	switch {
	case sessErr == nil:
		// A valid session exists — issue the code directly.
		s.issueAuthCode(w, r, oc)
		return
	case errors.Is(sessErr, db.ErrNoActiveSession), errors.Is(sessErr, db.ErrSessionExpired),
		errors.Is(sessErr, db.ErrSessionUnauthorized), errors.Is(sessErr, db.ErrSessionRevoked):
		// Expected: no usable session. ErrSessionUnauthorized/ErrSessionRevoked
		// mean a prior session was unfinished or killed server-side;
		// CheckSessionValid has already revoked that row, so the user
		// self-recovers by falling through to enable_access here.
	default:
		// An unexpected storage error must not be silently treated as
		// "no session" — that would divert the user into re-login (and a
		// possible session overwrite) on a transient DB blip.
		s.logger().Error("session check failed", "err", sessErr)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	// enable_access provisions an MTProto session, which is only useful to a
	// user who will actually receive scopes. Offer it to admins and clients;
	// anyone who will get no scopes just receives the (scopeless) code. The
	// client check must mirror ResolveScopes (env ∪ DB) — otherwise a
	// DB-granted client would be 302'd past enable_access, get a scoped token,
	// and then fail every tool call for lack of a session.
	isClient, err := s.isClientTier(r.Context(), identity.TelegramID)
	if err != nil {
		s.logger().Error("resolve client tier failed", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	// A lookup-admin-only identity (in LookupAdminTelegramIDs but not
	// AdminTelegramIDs) resolves to admin:users:read alone, per ResolveScopes —
	// no telegram:* messaging scopes, so an MTProto session would be as
	// unusable for them as for the no-scopes case above. Route them straight
	// to the code, skipping the phone/SMS/2FA enable_access flow entirely.
	// isLookupOnly is bound once above, at the auto-approve block: the two
	// sites need the identical "lookup admin, and not also a full admin"
	// predicate, and recomputing it is how the two would drift apart.
	if (!s.cfg.AdminTelegramIDs[identity.TelegramID] && !isClient) || isLookupOnly {
		s.issueAuthCodeWithoutSession(w, r, oc, isLookupOnly)
		return
	}

	es := &enableSession{
		oc:        oc,
		uid:       uid,
		tgID:      identity.TelegramID,
		createdAt: s.clock(),
		step:      stepPhone,
		qrOffered: s.cfg.EnableAccessQREnabled && isDesktopBrowser(r.UserAgent()),
	}
	es.askHeardFrom = s.shouldAskHeardFrom(r.Context(), uid)
	esTok := randomToken(32)
	s.mu.Lock()
	if s.cfg.MaxPendingEnable > 0 && len(s.enables) >= s.cfg.MaxPendingEnable {
		var oldestKey string
		var oldestAt time.Time
		for k, e := range s.enables {
			if oldestKey == "" || e.createdAt.Before(oldestAt) {
				oldestKey = k
				oldestAt = e.createdAt
			}
		}
		if oldestKey != "" {
			// Eviction must enforce the map cap, so the entry is dropped
			// regardless of whether the goroutine could be cancelled now; a
			// best-effort cancel still fires and, failing that, the
			// goroutine's CodeTTL-bounded context terminates it.
			if old := s.enables[oldestKey]; old != nil {
				_ = cancelEnableFlow(old)
			}
			delete(s.enables, oldestKey)
		}
	}
	s.enables[esTok] = es
	s.mu.Unlock()
	s.store.LogToolCall(r.Context(), db.ToolCall{UserID: uid, Tool: "connect:oidc_callback", Status: "ok"})
	es.step = stepPhone
	// SendOptIn defaults false so the send checkbox renders unchecked:
	// sending is opt-in. A new account starts read-only, matching the
	// published "preview by default" promise; the owner enables sending
	// later on the manage page (set_send_consent can only turn it off). The self-connect
	// wizard shows the same screen as an external client, as step 2 of 3.
	renderEnablePhone(w, enablePhonePage{
		Issuer:       s.cfg.Issuer,
		EnableToken:  esTok,
		WizardMode:   es.isWizardMode(),
		WizardStep:   wizardPhoneStep,
		QROffered:    es.qrOffered,
		AskHeardFrom: es.askHeardFrom,
	})
}

// oauthCtx bundles the per-flow OAuth parameters needed to mint and deliver an
// authorization code, independent of how the user's identity was established
// (direct Telegram callback when a session exists, or after the enable_access
// detour when one had to be provisioned).
type oauthCtx struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	ClientState   string
	Scope         string
	TelegramID    int64
	Username      string
	// UserID and SignInStartedAt (the authorize request's time) let the
	// code store refuse a sign-in that raced an account delete. Both are
	// required on the database-backed path.
	UserID          int64
	SignInStartedAt time.Time
}

// renderAccountDeletedDuringSignIn is the page for a sign-in that started
// before the account was deleted: it gets no code (#817).
func (s *Server) renderAccountDeletedDuringSignIn(w http.ResponseWriter, oc oauthCtx) {
	s.renderEnableDenied(w, oc, accountDeletedDuringSignInMsg, deniedDescription(db.ErrAccountDeletedSinceGrant))
}

// deniedReturn builds the error response of RFC 6749 section 4.1.2.1 for a
// sign-in refused after authorize: the client's redirect_uri with
// error=access_denied, error_description and the client's state echoed
// verbatim. The redirect_uri is the one authorize already validated, the same
// one issueAuthCode sends a code to. It returns "" for the self-hosted wizard's
// same-host redirect, which has no client waiting on it, and for a
// redirect_uri that no longer parses.
func (s *Server) deniedReturn(oc oauthCtx, desc string) (returnURL, appName string) {
	if oc.RedirectURI == "" {
		return "", ""
	}
	u, err := url.Parse(oc.RedirectURI)
	if err != nil || !s.isExternalRedirect(u) {
		return "", ""
	}
	q := u.Query()
	q.Set("error", "access_denied")
	if desc != "" {
		q.Set("error_description", desc)
	}
	if oc.ClientState != "" {
		q.Set("state", oc.ClientState)
	}
	u.RawQuery = q.Encode()
	return u.String(), connectAppName(u.Host)
}

// deniedDescription is the error_description sent to the client for a
// refused sign-in. RFC 6749 limits it to printable ASCII without '"' and
// '\', so it is a fixed string per cause rather than the page's wording.
func deniedDescription(err error) string {
	switch {
	case errors.Is(err, db.ErrAccountModeConflict):
		return "The account is in Local Bridge mode and cannot be connected here."
	case errors.Is(err, db.ErrAccountDeletedSinceGrant):
		return "The account was deleted while the sign-in was in progress."
	default:
		return "The sign-in was refused."
	}
}

// accountDeletedDuringSignInMsg is shown, on the error page or the
// enable_access step, to a sign-in that raced an account delete.
const accountDeletedDuringSignInMsg = "This account was deleted while the sign-in was in progress. Close this page and start connecting again from your MCP client."

// issueAuthCode mints an authorization_code for oc and 302-redirects the
// browser to the client's redirect_uri with ?code=&state=. Shared by the
// has-session Telegram-callback path and the enable_access success path. State
// is echoed verbatim per RFC 6749 §4.1.2.
func (s *Server) issueAuthCode(w http.ResponseWriter, r *http.Request, oc oauthCtx) {
	u, ok := s.mintAuthCode(w, r, oc)
	if !ok {
		return
	}

	// For external OAuth clients (claude.ai / chatgpt.com) render a success
	// interstitial instead of a bare 302. The final claude.ai -> Desktop-app
	// hand-off is Anthropic-side and can silently fail to refocus the
	// backgrounded app, leaving the user unsure the connection worked (they then
	// retry, each retry a fresh dynamic registration). The interstitial gives a
	// visible confirmation + an explicit return control while still
	// auto-redirecting so the web flow stays near-seamless. The self-hosted
	// wizard's own same-host redirect keeps the 302 — it renders its own page.
	if s.isExternalRedirect(u) {
		renderConnectSuccess(w, connectSuccessPage{
			RedirectURL: u.String(),
			AppName:     connectAppName(u.Host),
		})
		return
	}
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// issueAuthCodeWithoutSession is issueAuthCode for a sign-in that gets a code
// but no MTProto login: the identity will receive no telegram:* scope (no
// access tier, or lookup admin only), so the callback never offered the
// phone/QR step. Before #1127 this path ended on the same "Telegram
// connected" page as a full connect, so the MCP client reported success
// while every Telegram tool refused. The page now names what is missing
// and the exact next step, and the code is still issued so the client flow
// completes: the four self-service tools work on a scopeless token, and
// get_my_send_status repeats the same next step. No auto-redirect: the user
// has to read this one.
func (s *Server) issueAuthCodeWithoutSession(w http.ResponseWriter, r *http.Request, oc oauthCtx, lookupOnly bool) {
	u, ok := s.mintAuthCode(w, r, oc)
	if !ok {
		return
	}
	s.store.LogToolCall(r.Context(), db.ToolCall{UserID: oc.UserID, Tool: "connect:no_session", Status: "ok"})
	// The browser's own /telegram/connect flow keeps its 302, as in
	// issueAuthCode: its completion page is /telegram/connect/done, and the
	// wording below (a connector to remove, an app to return to) belongs to
	// an external MCP client only.
	if !s.isExternalRedirect(u) {
		http.Redirect(w, r, u.String(), http.StatusFound)
		return
	}
	renderEnableNoSession(w, enableNoSessionPage{
		RedirectURL: u.String(),
		AppName:     connectAppName(u.Host),
		ManageURL:   strings.TrimRight(s.cfg.Issuer, "/") + "/telegram/connect/manage",
		LookupOnly:  lookupOnly,
	})
}

// mintAuthCode persists a fresh authorization_code for oc and returns the
// client's redirect_uri carrying ?code=&state=. On failure it has already
// written the error response and returns ok=false.
func (s *Server) mintAuthCode(w http.ResponseWriter, r *http.Request, oc oauthCtx) (u *url.URL, ok bool) {
	code := randomToken(32)
	now := s.clock()
	if s.useDB {
		// Best-effort cap enforcement — see same comment in handleAuthorize.
		if err := s.store.EvictOldestOAuthCodeIfOver(r.Context(), s.cfg.MaxAuthCodes, s.cfg.CodeTTL); err != nil {
			s.logger().Warn("oauth: auth_code eviction failed", "err", err)
		}
		if err := s.store.InsertOAuthCode(r.Context(), db.OAuthCode{
			Code:             code,
			ClientID:         oc.ClientID,
			RedirectURI:      oc.RedirectURI,
			CodeChallenge:    oc.CodeChallenge,
			ChallengeMethod:  "S256",
			TelegramID:       oc.TelegramID,
			TelegramUsername: oc.Username,
			Scope:            oc.Scope,
			CreatedAt:        now,
		}, oc.UserID, oc.SignInStartedAt); err != nil {
			if errors.Is(err, db.ErrAccountDeletedSinceGrant) {
				s.renderAccountDeletedDuringSignIn(w, oc)
				return nil, false
			}
			s.logger().Error("oauth: persist auth_code failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return nil, false
		}
	} else {
		deleted, err := s.store.AccountDeletedSince(r.Context(), oc.UserID, oc.SignInStartedAt)
		if err != nil {
			s.logger().Error("oauth: read account deletion failed", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return nil, false
		}
		if deleted {
			s.renderAccountDeletedDuringSignIn(w, oc)
			return nil, false
		}
		s.mu.Lock()
		// Cap the authorization-code map. Oldest-evict on insert mirrors the
		// pending/clients pattern and keeps the sweeper as a backstop.
		if s.cfg.MaxAuthCodes > 0 && len(s.codes) >= s.cfg.MaxAuthCodes {
			var oldestKey string
			var oldestAt time.Time
			for k, c := range s.codes {
				if oldestKey == "" || c.CreatedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = c.CreatedAt
				}
			}
			if oldestKey != "" {
				delete(s.codes, oldestKey)
			}
		}
		s.codes[code] = &authCode{
			ClientID:            oc.ClientID,
			RedirectURI:         oc.RedirectURI,
			CodeChallenge:       oc.CodeChallenge,
			CodeChallengeMethod: "S256",
			TelegramID:          oc.TelegramID,
			TelegramUsername:    oc.Username,
			Scope:               oc.Scope,
			CreatedAt:           now,
		}
		s.mu.Unlock()
	}

	var err error
	u, err = url.Parse(oc.RedirectURI)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusInternalServerError)
		return nil, false
	}
	q := u.Query()
	q.Set("code", code)
	if oc.ClientState != "" {
		q.Set("state", oc.ClientState)
	}
	u.RawQuery = q.Encode()
	s.countAudience(r, oc.TelegramID)
	return u, true
}

// isExternalRedirect reports whether u targets a different host than the issuer.
// Same-host redirects are the self-hosted connect wizard
// (Issuer + "/telegram/connect/done"), which renders its own completion page;
// only genuinely external clients get the success interstitial.
func (s *Server) isExternalRedirect(u *url.URL) bool {
	iss, err := url.Parse(s.cfg.Issuer)
	if err != nil {
		// Issuer is validated non-empty at startup, so this should never fire;
		// log it so a future misconfiguration is discoverable rather than
		// silently routing every redirect (including same-host) through the
		// interstitial.
		s.logger().Warn("oauth: issuer parse failed; treating redirect as external", "issuer", s.cfg.Issuer, "err", err)
		return true
	}
	return !strings.EqualFold(u.Host, iss.Host)
}

// connectAppName maps a redirect_uri host to a human label for the success page.
func connectAppName(host string) string {
	h := strings.ToLower(host)
	switch {
	case hostMatches(h, "claude.ai", "anthropic.com"):
		return "Claude"
	case hostMatches(h, "chatgpt.com", "openai.com"):
		return "ChatGPT"
	default:
		return "your app"
	}
}

// hostMatches reports whether host equals one of domains or is a subdomain of
// one. Exact/suffix matching avoids the substring trap where an unrelated host
// such as "claude-shim.example.com" would be mislabelled.
func hostMatches(host string, domains ...string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// ----- /oauth/token -----

// handleToken dispatches the RFC 6749 token endpoint by grant_type. Two grants
// are supported: authorization_code (the PKCE exchange after the Telegram
// OIDC sign-in flow) and refresh_token (silent renewal of a short-lived access
// token, with no Telegram interaction).
func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeTokenError(w, "invalid_request", "could not parse form", http.StatusBadRequest)
		return
	}
	// RFC 7521 section 4.2: a request authenticated by a client assertion
	// may omit client_id, and the assertion names the client. This only picks
	// the document to verify against; verification still requires
	// iss == sub == that document's client_id.
	if r.Form.Get("client_id") == "" && r.PostForm.Get("client_assertion") != "" && s.cimdEnabled() {
		if id := cimd.UnverifiedClientID(r.PostForm.Get("client_assertion")); cimd.IsCIMDURL(id) {
			r.PostForm.Set("client_id", id)
			r.Form.Set("client_id", id)
		}
	}
	switch r.FormValue("grant_type") {
	case "authorization_code":
		s.handleTokenAuthCode(w, r)
	case "refresh_token":
		s.handleTokenRefresh(w, r)
	default:
		writeTokenError(w, "unsupported_grant_type",
			"only authorization_code and refresh_token are supported", http.StatusBadRequest)
	}
}

// handleTokenAuthCode implements grant_type=authorization_code: it redeems a
// one-time PKCE-bound code for an access token plus a fresh refresh token.
func (s *Server) handleTokenAuthCode(w http.ResponseWriter, r *http.Request) {
	code := r.FormValue("code")
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	codeVerifier := r.FormValue("code_verifier")

	if code == "" || clientID == "" || codeVerifier == "" {
		writeTokenError(w, "invalid_request", "code, client_id, code_verifier are required", http.StatusBadRequest)
		return
	}
	// The self-connect client's codes are redeemed only in-process, by
	// ExchangeConnect with the verifier the /telegram/connect handler holds
	// server-side. Refusing them here keeps a token whose client_id is
	// ConnectClientID mintable ONLY by the browser Telegram login -- the
	// property the broadcast approval page relies on (issue-439). Without
	// this, whoever started an authorize request for that client with their
	// own PKCE pair and got hold of the resulting code could mint one here.
	if clientID == ConnectClientID {
		writeTokenError(w, "unauthorized_client", "this client's codes are not redeemable at the token endpoint", http.StatusBadRequest)
		return
	}
	if err := validPKCEString(codeVerifier); err != nil {
		writeTokenError(w, "invalid_request", "code_verifier "+err.Error(), http.StatusBadRequest)
		return
	}
	// Re-resolve a CIMD client before the code is consumed: a host taken off
	// the allowlist, a document that no longer resolves, or one that stopped
	// listing this redirect_uri ends the flow here rather than after the
	// code is gone. An omitted redirect_uri is left to the comparison with
	// the code's own redirect_uri below.
	if doc, isCIMD, err := s.authenticateCIMDClient(r, clientID, "token_code"); isCIMD {
		if err == nil && redirectURI != "" {
			err = s.validateCIMDRedirect(doc, redirectURI)
		}
		if err != nil {
			s.writeCIMDTokenError(w, err)
			return
		}
	}

	var entry *authCode
	if s.useDB {
		dbCode, err := s.store.ConsumeOAuthCode(r.Context(), code, s.cfg.CodeTTL)
		if errors.Is(err, db.ErrOAuthNotFound) {
			writeTokenError(w, "invalid_grant", "code not found, expired, or already used", http.StatusBadRequest)
			return
		}
		if err != nil {
			s.logger().Error("oauth: consume auth_code failed", "err", err)
			writeTokenError(w, "server_error", "could not redeem code", http.StatusInternalServerError)
			return
		}
		entry = &authCode{
			ClientID:            dbCode.ClientID,
			RedirectURI:         dbCode.RedirectURI,
			CodeChallenge:       dbCode.CodeChallenge,
			CodeChallengeMethod: dbCode.ChallengeMethod,
			TelegramID:          dbCode.TelegramID,
			TelegramUsername:    dbCode.TelegramUsername,
			Scope:               dbCode.Scope,
			CreatedAt:           dbCode.CreatedAt,
		}
	} else {
		s.mu.Lock()
		var ok bool
		entry, ok = s.codes[code]
		if ok {
			delete(s.codes, code)
		}
		s.mu.Unlock()
		if !ok {
			writeTokenError(w, "invalid_grant", "code not found, expired, or already used", http.StatusBadRequest)
			return
		}
		if s.clock().Sub(entry.CreatedAt) > s.cfg.CodeTTL {
			writeTokenError(w, "invalid_grant", "code expired", http.StatusBadRequest)
			return
		}
	}
	if entry.ClientID != clientID {
		writeTokenError(w, "invalid_grant", "client_id mismatch", http.StatusBadRequest)
		return
	}
	if entry.RedirectURI != redirectURI {
		writeTokenError(w, "invalid_grant", "redirect_uri mismatch", http.StatusBadRequest)
		return
	}
	if !pkceVerify(codeVerifier, entry.CodeChallenge) {
		writeTokenError(w, "invalid_grant", "code_verifier does not match code_challenge", http.StatusBadRequest)
		return
	}

	var groups, scopes []string
	var ceilingApplied bool
	if isCatalogueGrant(clientID, entry.RedirectURI) {
		// Fixed, whatever the identity holds: no narrowing, ceiling or
		// invalid_scope applies (catalogue.go).
		if !s.cfg.AdminTelegramIDs[entry.TelegramID] {
			s.logger().Warn("oauth: token authorization_code grant refused: catalogue grant for a non-admin",
				"client_id", clientID)
			writeTokenError(w, "invalid_grant", catalogueNotAdminDescription, http.StatusBadRequest)
			return
		}
		groups, scopes = catalogueGrant()
	} else {
		var err error
		groups, scopes, err = s.ResolveScopes(r.Context(), entry.TelegramID)
		if err != nil {
			writeTokenError(w, "server_error", "could not resolve scopes", http.StatusInternalServerError)
			return
		}
		// Bound the grant to what the client asked for at /oauth/authorize. The
		// refresh path already does this against the original grant
		// (boundRefreshGrant); without it here, the original grant itself was the
		// identity's entire entitlement and the log line below was the only place
		// the difference showed (#607).
		scopes = narrowGrant(scopes, entry.Scope)
		// Then the client's scope ceiling, if it has one (#1326). It is the
		// only bound that also strips membership-granted scopes and groups.
		groups, scopes, ceilingApplied = s.applyClientScopeCeiling(clientID, entry.RedirectURI, groups, scopes)
		// A ceiling client whose bounded grant is empty gets no token at all.
		// Elsewhere an empty grant is a deliberate, working state (#584), but
		// a ceiling client exists to hold exactly its ceiling, and a scopeless
		// token would only fail later at the first tool call, or pass an
		// executor check that forgot the empty case.
		if ceilingApplied && len(scopes) == 0 {
			s.logger().Warn("oauth: token authorization_code grant refused: nothing within the client's scope ceiling",
				"client_id", clientID, "requested_scope", entry.Scope)
			writeTokenError(w, "invalid_scope", ceilingLeavesNoScopeDescription, http.StatusBadRequest)
			return
		}
	}
	tok, err := s.mintAccessToken(tokenOrigin{ClientID: clientID, RedirectURI: entry.RedirectURI, RedirectURIKnown: true},
		entry.TelegramID, entry.TelegramUsername, groups, scopes)
	if err != nil {
		// The grant log line comes after user resolution, so each failure
		// before it logs its own line; a 500 must not leave no trace.
		s.logger().Warn("oauth: token authorization_code grant failed",
			"client_id", clientID, "stage", "mint_access_token", "err", err)
		writeTokenError(w, "server_error", "could not mint token", http.StatusInternalServerError)
		return
	}
	// Bind the refresh token to the internal users.id so a later refresh —
	// and operator-facing tooling — resolves the same identity the access
	// token authenticates as. EnsureUserByTelegramID is idempotent; the empty
	// displayName is safe because its metadata refresh is NULLIF-guarded and
	// will not clobber a name the Telegram callback already stored.
	uid, err := s.store.EnsureUserByTelegramID(r.Context(), entry.TelegramID, entry.TelegramUsername, "")
	if err != nil {
		s.logger().Warn("oauth: token authorization_code grant failed",
			"client_id", clientID, "stage", "resolve_user", "err", err)
		writeTokenError(w, "server_error", "could not resolve user", http.StatusInternalServerError)
		return
	}
	// Diagnostic: requested-vs-granted scope reconciliation, and which user a
	// client grant belongs to; without user_id a grant could be tied to a
	// user only through the database (#749).
	s.logger().Info("oauth: token authorization_code grant",
		"user_agent", r.Header.Get("User-Agent"),
		"client_id", clientID,
		"user_id", uid,
		"redirect_uri", redirectForLog(entry.RedirectURI),
		"requested_scope", entry.Scope,
		"granted_scope", strings.Join(scopes, " "),
		"groups", strings.Join(groups, ","),
		"scope_ceiling_applied", ceilingApplied,
	)
	clientName := s.clientDisplayName(r.Context(), clientID)
	refreshTok, err := s.issueRefreshToken(r.Context(), entry.CreatedAt, db.RefreshToken{
		FamilyID:         randomToken(16),
		UserID:           uid,
		ClientID:         clientID,
		ClientName:       clientName,
		TelegramID:       entry.TelegramID,
		TelegramUsername: entry.TelegramUsername,
		Scope:            strings.Join(scopes, " "),
		RedirectURI:      entry.RedirectURI,
		RedirectURIKnown: true,
	})
	if errors.Is(err, db.ErrAccountDeletedSinceGrant) {
		// The access token minted above is dropped unsent: the account was
		// deleted after this code was issued, so the code grants nothing.
		s.logger().Warn("oauth: code exchange refused, account deleted since the grant",
			"client_id", clientID, "user_id", uid)
		writeTokenError(w, "invalid_grant", "the account was deleted after this code was issued", http.StatusBadRequest)
		return
	}
	if err != nil {
		writeTokenError(w, "server_error", "could not issue refresh token", http.StatusInternalServerError)
		return
	}
	// A catalogue grant is not a user connecting, so it opens no funnel grant.
	if s.funnel != nil && !isCatalogueGrant(clientID, entry.RedirectURI) {
		// Before the response, so the client's first call, which may follow
		// it within milliseconds, finds the row already written.
		s.funnel.Granted(context.WithoutCancel(r.Context()), uid, clientID, clientName, entry.RedirectURI)
	}
	writeTokenJSON(w, tok, refreshTok, int(s.cfg.AccessTokenTTL.Seconds()), scopes)
}

// rotationGraceWindow is how long after a rotation a replay of the
// predecessor token is treated as a possible lost-response retry (see
// handleTokenRefresh) rather than reuse. A package-level var, not a const,
// so tests can advance the server clock past the window without sleeping
// real wall-clock time.
//
// Originally, and deliberately kept at, 30s-to-1m: sized only for
// concurrent-request races and lost HTTP responses (PR #343). 2026-08-19:
// briefly widened to 5m, then 24h, to tolerate a client (OpenAI Codex, via
// the MCP OAuth client registered on mctl-telegram) that presented an
// already-rotated token ~70 minutes after rotation and had its whole
// refresh-token family killed as reuse. Reverted after review (agy pilot
// finding, confirmed correct): rotation-based reuse detection exists
// specifically to bound how long a stolen predecessor refresh token is
// redeemable via attemptGraceRecovery's grace-recovery path. A 70-minute
// gap is a client bug — it failed to persist its rotated token and kept
// presenting the stale one — not a network race, and the fix for that is
// forcing the client to re-authenticate, not widening the server's
// tolerance for stale (and, if stolen, already-compromised) credentials
// to hours. Set to 1m: the top of PR #343's original network-race
// justification, no wider.
var rotationGraceWindow = time.Minute

// graceRecoveryOutcome distinguishes what handleTokenRefresh should do next
// after attemptGraceRecovery runs.
type graceRecoveryOutcome int

const (
	// graceRecovered: a live successor was found and re-issued; response
	// already written.
	graceRecovered graceRecoveryOutcome = iota
	// graceRejectedSoft: no eligible successor, but this is NOT trusted as
	// proof of theft (wrong client, expired successor, or no match at all);
	// response already written as invalid_grant WITHOUT revoking anything.
	graceRejectedSoft
	// graceServerError: an internal failure occurred verifying or minting;
	// response already written as a 500. Must not be treated as reuse — a
	// transient failure must not kill a live token family.
	graceServerError
	// graceNotEligible: the presented token was not revoked by a recent
	// normal rotation (outside the window, or revoked for a different
	// reason). Nothing written yet; caller should proceed to hard-revoke
	// the family as genuine reuse.
	graceNotEligible
)

// attemptGraceRecovery checks whether refreshTok's predecessor was revoked
// by a normal rotation within rotationGraceWindow, and if so, recovers the
// live, unexpired successor a deterministic-derivation caller would have
// recomputed and mints a fresh access token for it instead of treating the
// replay as reuse. Shared by both places handleTokenRefresh discovers a
// revoked predecessor: the direct case (LookupRefreshToken already showed it
// revoked) and the concurrent-race case (RotateRefreshToken lost the race
// against another request rotating the same token first) — both need
// identical grace-window bounding, expiry checking, and error propagation,
// so recovery logic lives in exactly one place.
func (s *Server) attemptGraceRecovery(w http.ResponseWriter, r *http.Request, refreshTok, revokedReason string, revokedAt time.Time, familyID, clientID string) graceRecoveryOutcome {
	if revokedReason != "rotated" || s.clock().Sub(revokedAt) >= rotationGraceWindow {
		return graceNotEligible
	}
	candidate := deriveSuccessorRefreshToken(s.cfg.JWTSecret, refreshTok)
	child, lookupErr := s.store.LookupRefreshTokenByHashPair(r.Context(), refreshTok, candidate, familyID, clientID)
	if lookupErr != nil {
		if !errors.Is(lookupErr, db.ErrRefreshTokenNotFound) {
			// A transient failure verifying the candidate must not be
			// mistaken for "no match" — that would let a DB blip fall
			// through to family revocation in the caller.
			s.logRefreshFailed("grace_lookup_failed", s.presentedClientID(r.Context(), clientID, false), familyID, 0, lookupErr)
			writeTokenError(w, "server_error", "could not verify grace-window replay", http.StatusInternalServerError)
			return graceServerError
		}
		s.logRefreshRefused("grace_no_successor", s.presentedClientID(r.Context(), clientID, false), familyID, 0)
		writeTokenError(w, "invalid_grant", "refresh token already used", http.StatusBadRequest)
		return graceRejectedSoft
	}
	if child.Expired(s.clock()) {
		// A successor minted just before the family's absolute expiry could
		// otherwise be recovered and used to mint a fresh access token after
		// that expiry — the same window that made the original token
		// unusable must also close this recovery path.
		s.logRefreshRefused("grace_successor_expired", child.ClientID, familyID, child.UserID)
		writeTokenError(w, "invalid_grant", "refresh token already used", http.StatusBadRequest)
		return graceRejectedSoft
	}
	var groups, scopes []string
	var ceilingApplied bool
	if isCatalogueGrant(child.ClientID, child.RedirectURI) {
		if !s.cfg.AdminTelegramIDs[child.TelegramID] {
			s.logRefreshRefused("catalogue_not_admin", child.ClientID, familyID, child.UserID)
			writeTokenError(w, "invalid_grant", catalogueNotAdminDescription, http.StatusBadRequest)
			return graceRejectedSoft
		}
		// A successor rotated by a release without catalogue grants still
		// stores wider scopes, and a replay would hand it back unchanged.
		// Refuse; presenting the successor itself rotates it to catalogue.
		if child.Scope != catalogueScope {
			s.logRefreshRefused("catalogue_wide_successor", child.ClientID, familyID, child.UserID)
			writeTokenError(w, "invalid_grant", "refresh token already used", http.StatusBadRequest)
			return graceRejectedSoft
		}
		groups, scopes = catalogueGrant()
	} else {
		var sErr error
		groups, scopes, sErr = s.ResolveScopes(r.Context(), child.TelegramID)
		if sErr != nil {
			s.logRefreshFailed("resolve_scopes_failed", child.ClientID, familyID, child.UserID, sErr)
			writeTokenError(w, "server_error", "could not resolve scopes", http.StatusInternalServerError)
			return graceServerError
		}
		groups, scopes = boundRefreshGrant(groups, scopes, child.Scope)
		groups, scopes, ceilingApplied = s.applyClientScopeCeiling(child.ClientID, child.RedirectURI, groups, scopes)
		if ceilingApplied && len(scopes) == 0 {
			s.logger().Warn("oauth: refresh refused: nothing within the client's scope ceiling",
				"reason", "scope_ceiling",
				"client_id", logClientID(child.ClientID), "family_id", familyID, "path", "grace_replay")
			writeTokenError(w, "invalid_grant", ceilingLeavesNoScopeDescription, http.StatusBadRequest)
			return graceRejectedSoft
		}
		stillValid, vErr := s.refreshGrantStillValid(r.Context(), scopes, child.FamilyID, child.TelegramID)
		if vErr != nil {
			s.logRefreshFailed("authorization_check_failed", child.ClientID, familyID, child.UserID, vErr)
			writeTokenError(w, "server_error", "could not verify refresh authorization", http.StatusInternalServerError)
			return graceServerError
		}
		if !stillValid {
			s.logRefreshRefused("authorization_unavailable", child.ClientID, familyID, child.UserID)
			writeTokenError(w, "invalid_grant", "refresh authorization no longer available", http.StatusBadRequest)
			return graceRejectedSoft
		}
	}
	tok, mErr := s.mintAccessToken(tokenOrigin{ClientID: child.ClientID, RedirectURI: child.RedirectURI, RedirectURIKnown: child.RedirectURIKnown},
		child.TelegramID, child.TelegramUsername, groups, scopes)
	if errors.Is(mErr, errProfileUnresolvable) {
		s.logger().Warn("oauth refresh refused: family predates redirect_uri storage and a redirect_uri profile binding may apply",
			"reason", "profile_unresolvable",
			"family_id", familyID, "client_id", logClientID(child.ClientID), "path", "grace_replay")
		writeTokenError(w, "invalid_grant", profileUnresolvableDescription, http.StatusBadRequest)
		return graceRejectedSoft
	}
	if mErr != nil {
		s.logRefreshFailed("mint_failed", child.ClientID, familyID, child.UserID, mErr)
		writeTokenError(w, "server_error", "could not mint token", http.StatusInternalServerError)
		return graceServerError
	}
	s.logger().Info("oauth refresh token grace-window replay: re-issuing existing successor", "family_id", familyID,
		"scope_ceiling_applied", ceilingApplied)
	writeTokenJSON(w, tok, candidate, int(s.cfg.AccessTokenTTL.Seconds()), scopes)
	return graceRecovered
}

// handleTokenRefresh implements grant_type=refresh_token: it renews a
// (typically expired) access token from a stored, rotating refresh token with
// no Telegram interaction. This is what stops MCP clients losing access
// once an access token's short TTL elapses. The presented refresh token is
// rotated — the old one revoked, a new one returned. Presenting an
// already-rotated token within rotationGraceWindow is treated as a possible
// lost-response retry and recovers the existing successor; past the window
// it's treated as reuse and revokes the whole family.
func (s *Server) handleTokenRefresh(w http.ResponseWriter, r *http.Request) {
	refreshTok := r.FormValue("refresh_token")
	clientID := r.FormValue("client_id")
	if refreshTok == "" || clientID == "" {
		s.logRefreshRefused("missing_parameters", s.presentedClientID(r.Context(), clientID, false), "", 0)
		writeTokenError(w, "invalid_request", "refresh_token and client_id are required", http.StatusBadRequest)
		return
	}
	// ExchangeConnect never issues a refresh token, and the token endpoint
	// refuses the self-connect client's codes (see handleTokenAuthCode), so
	// no legitimate refresh for it exists; refuse one outright rather than
	// mint a self-connect access token from it.
	if clientID == ConnectClientID {
		s.logRefreshRefused("client_cannot_refresh", s.presentedClientID(r.Context(), clientID, false), "", 0)
		writeTokenError(w, "unauthorized_client", "this client cannot refresh", http.StatusBadRequest)
		return
	}
	// A CIMD client is re-resolved on every refresh, so removing its host
	// from OAUTH_CIMD_ALLOWED_HOSTS cuts off its existing refresh-token
	// families without touching the database. Turning OAUTH_CIMD_ACCEPT off
	// does not: with no resolver nothing is consulted here, so the families
	// rotate until their absolute lifetime (SECURITY.md says which lever to
	// use). Checked before the token is looked up, so a refused client
	// cannot trigger reuse detection either.
	//
	// A private_key_jwt client's jti is spent here, before the grace-window
	// recovery below. A retry that resends a byte-identical POST after a
	// dropped response therefore replays its own assertion and is refused;
	// RFC 7523 requires a fresh jti per assertion, and a conformant client
	// that mints one per attempt still reaches the grace path.
	_, isCIMD, err := s.authenticateCIMDClient(r, clientID, "token_refresh")
	if isCIMD && err != nil {
		s.logRefreshRefused("client_authentication_failed", s.presentedClientID(r.Context(), clientID, false), "", 0)
		s.writeCIMDTokenError(w, err)
		return
	}
	rt, err := s.store.LookupRefreshToken(r.Context(), refreshTok)
	if errors.Is(err, db.ErrRefreshTokenNotFound) {
		// An expired family is swept from the table, so it lands here too.
		s.logRefreshRefused("unknown_token", s.presentedClientID(r.Context(), clientID, isCIMD), "", 0)
		writeTokenError(w, "invalid_grant", "refresh token not found, expired, or already used", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.logRefreshFailed("lookup_failed", s.presentedClientID(r.Context(), clientID, isCIMD), "", 0, err)
		writeTokenError(w, "server_error", "could not look up refresh token", http.StatusInternalServerError)
		return
	}
	// Reuse detection: an already-rotated (revoked) token is presented again.
	if rt.Revoked() {
		// Grace window: if this row was superseded by a normal rotation very
		// recently, the caller may be legitimately retrying after a dropped
		// response. attemptGraceRecovery proves the caller already held
		// refreshTok before it was rotated (by recomputing the deterministic
		// successor and matching it against the live child) before re-issuing
		// anything. A non-eligible outcome (wrong client, expired successor,
		// or no match) is NOT treated as proof of theft: it soft-fails with
		// invalid_grant WITHOUT revoking the family, so a wrong client_id or
		// an unlucky lost race can't be used to kill a legitimate concurrent
		// session. Only a replay outside the grace window (or of a token
		// already revoked for a different reason) escalates to a full family
		// revocation, below.
		switch s.attemptGraceRecovery(w, r, refreshTok, rt.RevokedReason, rt.RevokedAt, rt.FamilyID, clientID) {
		case graceRecovered, graceRejectedSoft, graceServerError:
			return
		case graceNotEligible:
			// fall through to hard revoke
		}
		// Either an honest client double-submitted outside the grace window
		// or a stolen token is in play — kill the family and force a fresh
		// login. If the revoke itself fails we must NOT fall through to a
		// plain invalid_grant: that would leave the family's still-live
		// token usable after a detected theft. Fail closed with a 500 so the
		// incident surfaces and the caller retries.
		if _, revErr := s.store.RevokeRefreshTokenFamily(r.Context(), rt.FamilyID, "reuse_detected"); revErr != nil {
			s.logRefreshFailed("reuse_revoke_failed", rt.ClientID, rt.FamilyID, rt.UserID, revErr)
			writeTokenError(w, "server_error", "could not complete reuse detection", http.StatusInternalServerError)
			return
		}
		s.logRefreshRefused("reuse_detected", rt.ClientID, rt.FamilyID, rt.UserID)
		writeTokenError(w, "invalid_grant", "refresh token already used", http.StatusBadRequest)
		return
	}
	if rt.Expired(s.clock()) {
		s.logRefreshRefused("expired", rt.ClientID, rt.FamilyID, rt.UserID)
		writeTokenError(w, "invalid_grant", "refresh token expired", http.StatusBadRequest)
		return
	}
	if rt.ClientID != clientID {
		s.logRefreshRefused("client_id_mismatch", rt.ClientID, rt.FamilyID, rt.UserID,
			"presented_client_id", logClientID(s.presentedClientID(r.Context(), clientID, isCIMD)))
		writeTokenError(w, "invalid_grant", "client_id mismatch", http.StatusBadRequest)
		return
	}
	var groups, scopes []string
	var ceilingApplied bool
	if isCatalogueGrant(rt.ClientID, rt.RedirectURI) {
		// A catalogue family, including one issued with wider scopes before
		// catalogue grants existed, holds only the catalogue scope, and that
		// is what gets stored below.
		if !s.cfg.AdminTelegramIDs[rt.TelegramID] {
			s.logRefreshRefused("catalogue_not_admin", rt.ClientID, rt.FamilyID, rt.UserID)
			writeTokenError(w, "invalid_grant", catalogueNotAdminDescription, http.StatusBadRequest)
			return
		}
		groups, scopes = catalogueGrant()
	} else {
		// Re-resolve scopes from the current identity state, then intersect them
		// with the predecessor's grant. Demotions therefore take effect on refresh,
		// while promotions require a fresh authorization-code flow instead of
		// silently broadening an existing refresh-token family.
		groups, scopes, err = s.ResolveScopes(r.Context(), rt.TelegramID)
		if err != nil {
			s.logRefreshFailed("resolve_scopes_failed", rt.ClientID, rt.FamilyID, rt.UserID, err)
			writeTokenError(w, "server_error", "could not resolve scopes", http.StatusInternalServerError)
			return
		}
		groups, scopes = boundRefreshGrant(groups, scopes, rt.Scope)
		// The ceiling is re-applied on every refresh, not only frozen into the
		// family at the code exchange: a family issued before the ceiling was
		// configured, or before it was tightened, is bounded by the current
		// ceiling from its next refresh on (#1326).
		groups, scopes, ceilingApplied = s.applyClientScopeCeiling(rt.ClientID, rt.RedirectURI, groups, scopes)
		if ceilingApplied && len(scopes) == 0 {
			// Refused before refreshGrantStillValid: that check lets a family
			// that never held a grant keep refreshing scopeless (#584), which a
			// ceiling client must not do. The family is left intact, so a
			// later change to the ceiling or the principal's tier needs no
			// fresh sign-in.
			s.logger().Warn("oauth: refresh refused: nothing within the client's scope ceiling",
				"reason", "scope_ceiling",
				"client_id", logClientID(rt.ClientID), "family_id", rt.FamilyID)
			writeTokenError(w, "invalid_grant", ceilingLeavesNoScopeDescription, http.StatusBadRequest)
			return
		}
		stillValid, err := s.refreshGrantStillValid(r.Context(), scopes, rt.FamilyID, rt.TelegramID)
		if err != nil {
			s.logRefreshFailed("authorization_check_failed", rt.ClientID, rt.FamilyID, rt.UserID, err)
			writeTokenError(w, "server_error", "could not verify refresh authorization", http.StatusInternalServerError)
			return
		}
		if !stillValid {
			s.logRefreshRefused("authorization_unavailable", rt.ClientID, rt.FamilyID, rt.UserID)
			writeTokenError(w, "invalid_grant", "refresh authorization no longer available", http.StatusBadRequest)
			return
		}
	}
	tok, err := s.mintAccessToken(tokenOrigin{ClientID: rt.ClientID, RedirectURI: rt.RedirectURI, RedirectURIKnown: rt.RedirectURIKnown},
		rt.TelegramID, rt.TelegramUsername, groups, scopes)
	if errors.Is(err, errProfileUnresolvable) {
		s.logger().Warn("oauth refresh refused: family predates redirect_uri storage and a redirect_uri profile binding may apply",
			"reason", "profile_unresolvable",
			"family_id", rt.FamilyID, "client_id", logClientID(rt.ClientID))
		writeTokenError(w, "invalid_grant", profileUnresolvableDescription, http.StatusBadRequest)
		return
	}
	if err != nil {
		s.logRefreshFailed("mint_failed", rt.ClientID, rt.FamilyID, rt.UserID, err)
		writeTokenError(w, "server_error", "could not mint token", http.StatusInternalServerError)
		return
	}
	newRefresh := deriveSuccessorRefreshToken(s.cfg.JWTSecret, refreshTok)
	if err := s.store.RotateRefreshToken(r.Context(), refreshTok, newRefresh, db.RefreshToken{
		FamilyID:         rt.FamilyID,
		UserID:           rt.UserID,
		ClientID:         rt.ClientID,
		ClientName:       rt.ClientName,
		TelegramID:       rt.TelegramID,
		TelegramUsername: rt.TelegramUsername,
		Scope:            strings.Join(scopes, " "),
		RedirectURI:      rt.RedirectURI,
		RedirectURIKnown: rt.RedirectURIKnown,
		// Carry the original expiry forward — RefreshTokenTTL is an *absolute*
		// lifetime, not a sliding window. Re-stamping now+TTL on every
		// rotation would let a client that refreshes hourly hold a token that
		// never expires; instead the whole family dies TTL after first issue.
		ExpiresAt: rt.ExpiresAt,
	}); err != nil {
		if errors.Is(err, db.ErrRefreshTokenNotFound) {
			// The token was revoked between LookupRefreshToken and the
			// rotation — a concurrent request rotated the same token first.
			// This is the exact race deterministic derivation exists to
			// recover from: since both requests derive the same candidate
			// successor from refreshTok, the loser can recover the winner's
			// already-committed row instead of treating it as reuse. Re-read
			// the predecessor to learn how/when the winner revoked it, and
			// run it through the SAME grace-window-bounded, expiry-checked,
			// error-propagating recovery as a direct replay gets — an
			// unbounded recovery here (no time check at all) would let an
			// arbitrarily stalled request bypass the reuse-detection
			// boundary entirely.
			reRead, reErr := s.store.LookupRefreshToken(r.Context(), refreshTok)
			if reErr != nil && !errors.Is(reErr, db.ErrRefreshTokenNotFound) {
				// A transient failure re-reading the predecessor must not be
				// mistaken for "nothing to recover" — that would let a DB
				// blip fall through to family revocation, same class of bug
				// attemptGraceRecovery itself already guards against.
				s.logRefreshFailed("rotation_race_reread_failed", rt.ClientID, rt.FamilyID, rt.UserID, reErr)
				writeTokenError(w, "server_error", "could not verify rotation race", http.StatusInternalServerError)
				return
			}
			if reErr == nil && reRead.Revoked() {
				switch s.attemptGraceRecovery(w, r, refreshTok, reRead.RevokedReason, reRead.RevokedAt, reRead.FamilyID, clientID) {
				case graceRecovered, graceRejectedSoft, graceServerError:
					return
				case graceNotEligible:
					// fall through to hard revoke
				}
			}
			// reErr being ErrRefreshTokenNotFound here means the
			// predecessor row was somehow deleted between the race and this
			// re-read — falls through to hard revoke below, correctly:
			// there is nothing left to verify or recover.
			// No recoverable successor: either a genuinely stolen token is
			// in play, or the race happened outside recovery range (e.g. the
			// winner's row was itself already superseded, or too much time
			// passed). Kill the family. Without this, the request that won
			// the race would keep a live rotated token while the family
			// stays intact. A revoke failure here is logged but not turned
			// into a 500: the loser's token is already definitively gone
			// (the winner revoked it), so invalid_grant is the correct
			// client-facing answer regardless, and the family will still be
			// caught if the now-revoked token is replayed.
			if _, revErr := s.store.RevokeRefreshTokenFamily(r.Context(), rt.FamilyID, "reuse_detected"); revErr != nil {
				s.logger().Error("refresh token family revoke failed after rotation race",
					"err", revErr, "family_id", rt.FamilyID)
			}
			s.logRefreshRefused("rotation_race_reuse_detected", rt.ClientID, rt.FamilyID, rt.UserID)
			writeTokenError(w, "invalid_grant", "refresh token already used", http.StatusBadRequest)
			return
		}
		s.logRefreshFailed("rotate_failed", rt.ClientID, rt.FamilyID, rt.UserID, err)
		writeTokenError(w, "server_error", "could not rotate refresh token", http.StatusInternalServerError)
		return
	}
	// Logged only once the token is minted and the family rotated, like the
	// code-exchange grant line: an audit line saying "grant" must mean a
	// token was issued, so a refused or failed refresh never writes one.
	// Written for every client, not only ones with a scope ceiling: a refresh
	// by a DCR or unmapped CIMD client was silent, so what such a client held
	// after a refresh could be read only from the database (#1414 follow-up).
	s.logger().Info("oauth: token refresh_token grant",
		"client_id", rt.ClientID,
		"user_id", rt.UserID,
		"redirect_uri", redirectForLog(rt.RedirectURI),
		"granted_scope", strings.Join(scopes, " "),
		"groups", strings.Join(groups, ","),
		"scope_ceiling_applied", ceilingApplied,
	)
	writeTokenJSON(w, tok, newRefresh, int(s.cfg.AccessTokenTTL.Seconds()), scopes)
}

// refreshLogClientIDMax bounds a client_id written to a refresh log line.
const refreshLogClientIDMax = 256

// presentedClientID makes a caller-supplied client_id safe to log. The token
// endpoint is unauthenticated and a confused client can send its refresh token,
// or anything else, in this field. So the text is written only when this server
// knows the client itself: it is registered, or its metadata document was just
// verified. Everything else is "unrecognized", or "unverified" when the
// registration could not be read. The result still goes through logClientID.
func (s *Server) presentedClientID(ctx context.Context, clientID string, cimdVerified bool) string {
	if clientID == "" {
		return ""
	}
	if cimdVerified {
		return clientID
	}
	s.mu.Lock()
	_, known := s.clients[clientID]
	s.mu.Unlock()
	if !known && s.useDB {
		_, err := s.store.GetClientReg(ctx, clientID)
		if err != nil && !errors.Is(err, db.ErrOAuthNotFound) {
			// A failed read says nothing about whether the client exists.
			return "unverified"
		}
		known = err == nil
	}
	if !known {
		return "unrecognized"
	}
	return clientID
}

// logClientID is the form of a client_id a refresh log line carries, applied
// once, where the line is written. A URL client_id keeps its host only: path
// and query are the client's own text. The fingerprint (the first four bytes of
// SHA-256 of the whole client_id) still tells two clients on a host apart and
// matches a line that names the client_id in full.
func logClientID(clientID string) string {
	if strings.HasPrefix(clientID, "https://") {
		sum := sha256.Sum256([]byte(clientID))
		host := ""
		if u, err := url.Parse(clientID); err == nil {
			host = u.Host
		}
		clientID = fmt.Sprintf("https://%s#%x", host, sum[:4])
	}
	if len(clientID) > refreshLogClientIDMax {
		return clientID[:refreshLogClientIDMax]
	}
	return clientID
}

// logRefreshRefused records why a refresh_token grant was turned down. The
// response tells the client little and a swept token leaves no row behind, so
// this line is the only record. It never carries a token or its hash.
// clientID is the stored value or the result of presentedClientID. familyID and
// userID are empty or zero when no stored token was matched.
func (s *Server) logRefreshRefused(reason, clientID, familyID string, userID int64, extra ...any) {
	s.logger().Warn("oauth: refresh refused", append(refreshLogAttrs(reason, clientID, familyID, userID), extra...)...)
}

// logRefreshFailed is logRefreshRefused for a fault on the server's side. err
// comes from a database call (a pgx message carries no parameter values) or from
// minting, which returns policy and signing errors; neither holds a credential.
func (s *Server) logRefreshFailed(reason, clientID, familyID string, userID int64, err error) {
	s.logger().Error("oauth: refresh failed", append(refreshLogAttrs(reason, clientID, familyID, userID), "err", err)...)
}

func refreshLogAttrs(reason, clientID, familyID string, userID int64) []any {
	attrs := []any{"reason", reason, "client_id", logClientID(clientID)}
	if familyID != "" {
		attrs = append(attrs, "family_id", familyID)
	}
	if userID != 0 {
		attrs = append(attrs, "user_id", userID)
	}
	return attrs
}

// boundRefreshGrant enforces monotonic OAuth refresh privileges. The current
// identity state may remove scopes from the original grant, but it may never
// add scopes to that refresh-token family. A completely disjoint transition
// also drops groups so a scopeless access token carries no newly resolved tier
// label. Fresh authorization is the only path that can acquire a wider grant.
func boundRefreshGrant(currentGroups, currentScopes []string, originalScope string) ([]string, []string) {
	original := make(map[string]struct{})
	for _, scope := range strings.Fields(originalScope) {
		original[scope] = struct{}{}
	}
	bounded := make([]string, 0, len(currentScopes))
	for _, scope := range currentScopes {
		if _, ok := original[scope]; ok {
			bounded = append(bounded, scope)
		}
	}
	if len(bounded) == 0 {
		return nil, nil
	}
	return currentGroups, bounded
}

// refreshGrantStillValid decides whether a refresh may proceed for an identity
// that has just been re-resolved and bounded. It separates cases the raw length
// comparison it replaces conflated, because boundRefreshGrant returns
// (nil, nil) both when the intersection is empty and when there was nothing to
// intersect:
//
//   - A promotion — the identity now resolves to scopes this family never held
//     — proceeds with the bounded grant. Those scopes are already gone from
//     bounded, which is the whole of #572's guarantee: a refresh can preserve
//     or shrink a grant, never widen it. Until #607 this case was refused
//     outright, detected as "bounded shorter than resolved"; that test cannot
//     survive narrowed grants, where the entitlement is wider than the grant
//     from the first exchange onward, and it was never what kept the token
//     from widening. A promoted identity keeps its old scopes until it runs
//     a fresh authorization-code flow, which it needs for the new ones anyway.
//   - A degradation to nothing is refused, but only when the family EVER
//     held a grant. Previously both sides were empty, "0 < 0" was false, and
//     the handler fell through: it minted a scopeless access token at HTTP 200
//     and told an operator who had just de-provisioned the identity that the
//     credential still worked. The failure surfaced only at the next tool call.
//
// A family that never held a grant still refreshes. That is not a degenerate
// state: handleTelegramCallback deliberately issues an authorization code to an
// identity that will receive no scopes, so refusing every scopeless refresh
// would break a working flow rather than fix this one. See #584.
//
// "Ever held" is answered from the family's own history rather than from the
// grant in hand, because the pre-#584 handler rotated degraded successors with
// Scope: "" — so a family de-provisioned back then is indistinguishable from a
// never-granted one by its live row alone, whatever route de-provisioned it.
// An explicit access_tier of "none" also refuses, covering an operator
// revoking an identity that genuinely never held scopes.
//
// Errors are returned, never folded into "revoked": a transient storage
// failure must produce server_error, not invalid_grant, or a client will treat
// a recoverable blip as terminal and discard a valid refresh token.
func (s *Server) refreshGrantStillValid(ctx context.Context, bounded []string, familyID string, tgID int64) (bool, error) {
	if len(bounded) > 0 {
		return true, nil
	}
	everHeld, err := s.store.FamilyEverHeldScope(ctx, familyID)
	if err != nil {
		return false, err
	}
	if everHeld {
		return false, nil
	}
	tier, err := s.store.GetAccessTier(ctx, tgID)
	if err != nil {
		return false, err
	}
	return tier != db.TierNone, nil
}

// handleRevoke implements RFC 7009 token revocation for refresh tokens.
// Access tokens are not revocable by this endpoint or by any other means
// short of rotating OAUTH_JWT_SIGNING_KEY — see SECURITY.md. Presenting an
// access token (or any other unrecognized value) as `token` here simply
// falls into the "unknown token" branch below and is a no-op.
//
// Response shape deliberately makes "unknown token" and "known token
// belonging to a different client_id" indistinguishable (both 200, empty
// body): RFC 7009 SS2.1 requires that this endpoint not let a caller who
// cannot prove ownership of a token learn whether it exists at all. Only a
// genuine store error (lookup or revoke) maps to a non-200 response — a
// false 200 on a failed revoke would be worse than a visible error, since
// the caller would believe a leaked token was cut off when it was not.
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeTokenError(w, "invalid_request", "could not parse form", http.StatusBadRequest)
		return
	}
	token := r.FormValue("token")
	clientID := r.FormValue("client_id")
	if token == "" || clientID == "" {
		writeTokenError(w, "invalid_request", "token and client_id are required", http.StatusBadRequest)
		return
	}
	// token_type_hint (RFC 7009 SS2.1) is accepted but not required or
	// validated: only refresh tokens are revocable here, so any hint value
	// — including "access_token" — still routes through the same
	// refresh-token lookup and correctly falls into the "unknown token"
	// branch if the presented value isn't one.
	rt, err := s.store.LookupRefreshToken(r.Context(), token)
	if errors.Is(err, db.ErrRefreshTokenNotFound) {
		// Unknown token is success per RFC 7009 SS2.2.
		writeRevokeSuccess(w)
		return
	}
	if err != nil {
		writeTokenError(w, "server_error", "could not look up token", http.StatusInternalServerError)
		return
	}
	if rt.ClientID != clientID {
		// Same response as "unknown" so this endpoint cannot be used to
		// fingerprint another client's tokens (RFC 7009 SS2.1).
		writeRevokeSuccess(w)
		return
	}
	// Revoking an already-revoked family is a no-op inside
	// RevokeRefreshTokenFamily (it only touches rows WHERE revoked_at IS
	// NULL), so a repeat revoke of the same token is naturally idempotent.
	if _, err := s.store.RevokeRefreshTokenFamily(r.Context(), rt.FamilyID, "explicit_revoke"); err != nil {
		writeTokenError(w, "server_error", "could not revoke token", http.StatusInternalServerError)
		return
	}
	writeRevokeSuccess(w)
}

// writeRevokeSuccess writes the RFC 7009 SS2.2 success response: HTTP 200
// with an empty body.
func writeRevokeSuccess(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// mintAccessToken signs a localjwt access token for the given Telegram
// identity and resolved scope set.
//
// aud policy: when the deployment configures OAUTH_JWT_AUDIENCE, every minted
// token MUST carry exactly that value so the localjwt verifier on /mcp accepts
// it. When unconfigured, no aud is emitted (the verifier tolerates absent aud
// per RFC 7519). Binding aud to client_id like an earlier default would have
// failed /mcp authentication whenever an operator set OAUTH_JWT_AUDIENCE — a
// misconfiguration trap codex flagged.
//
// Profile policy: this is the only place an OAuth access token is minted, for
// the authorization-code exchange and for every refresh alike. That is what
// makes the client's tool profile (Config.ClientProfiles) follow the
// binding table: a binding added or removed takes effect at the client's
// next refresh, and no grant path can mint around it. It returns
// errProfileUnresolvable, and mints nothing, when the profile cannot be
// determined (see profileFor).
//
// Scope-ceiling policy: for the same reason, this is where the ceiling is
// asserted rather than applied. Every grant path applies it itself
// (applyClientScopeCeiling) so that the token response, the log line and
// the stored refresh scope all show the bounded grant; a path that forgot
// would mint a token wider than its client's ceiling, so the mint refuses
// it with errScopeCeilingViolated instead (#1326).
func (s *Server) mintAccessToken(origin tokenOrigin, tgID int64, tgUsername string, groups, scopes []string) (string, error) {
	if !s.endpointIdentityAllowed(tgID) {
		return "", errors.New("oauth: Telegram account is not permitted on this endpoint")
	}
	var profile string
	if isCatalogueGrant(origin.ClientID, origin.RedirectURI) {
		// Overrides every profile binding and is not subject to any scope
		// ceiling: the grant can call nothing (catalogue.go).
		groups, scopes = catalogueGrant()
		profile = toolprofile.CatalogueOnly
	} else {
		ceiling, hasClientCeiling := s.cfg.ClientProfiles.ScopeCeilingFor(origin.ClientID, origin.RedirectURI)
		if (hasClientCeiling && !withinScopeCeiling(ceiling, groups, scopes)) ||
			(s.cfg.EndpointScopeCeiling != nil && !withinScopeCeiling(s.cfg.EndpointScopeCeiling, groups, scopes)) {
			s.logger().Error("oauth: refusing to mint a token wider than its client's scope ceiling",
				"client_id", origin.ClientID, "scopes", strings.Join(scopes, " "), "groups", len(groups))
			return "", errScopeCeilingViolated
		}
		var err error
		profile, err = s.profileFor(origin)
		if err != nil {
			return "", err
		}
	}
	var audience []string
	if s.cfg.JWTAudience != "" {
		audience = []string{s.cfg.JWTAudience}
	}
	return s.issuer.Mint(localjwt.Claims{
		Subject:          fmt.Sprintf("tg:%d", tgID),
		TelegramID:       tgID,
		TelegramUsername: tgUsername,
		Groups:           groups,
		Scopes:           scopes,
		Audience:         audience,
		ClientID:         origin.ClientID,
		Profile:          profile,
	}, s.cfg.AccessTokenTTL)
}

// errScopeCeilingViolated: a grant path reached the mint without applying
// its client's scope ceiling. It is a bug, never a client error.
var errScopeCeilingViolated = errors.New("access token exceeds the client's scope ceiling")

// ceilingLeavesNoScopeDescription is the token-endpoint error a ceiling
// client gets when its bounded grant is empty.
const ceilingLeavesNoScopeDescription = "this account holds no scope within this client's scope ceiling"

// applyClientScopeCeiling applies clientID's scope ceiling, if it has one,
// to a grant that ResolveScopes and narrowGrant or boundRefreshGrant have
// already settled. applied reports whether a ceiling was configured, not
// whether it removed anything, so the log shows every bounded grant.
func (s *Server) applyClientScopeCeiling(clientID, redirectURI string, groups, scopes []string) (outGroups, outScopes []string, applied bool) {
	ceiling, ok := s.cfg.ClientProfiles.ScopeCeilingFor(clientID, redirectURI)
	outGroups, outScopes = applyScopeCeiling(ceiling, ok, groups, scopes)
	if !ok && ((s.cimdEnabled() && cimd.IsCIMDURL(clientID)) ||
		(isDynamicClientID(clientID) && !isLoopbackRedirectURI(redirectURI))) {
		// A CIMD client reaches this server on the strength of a document
		// the operator did not author, and a dynamically registered client
		// (RFC 7591: tgmcp_ random, tgdcr_ pinned) on a registration anyone
		// can make. Neither is a client the operator vetted, so membership
		// scopes (admin:users, admin:users:read, admin:broadcast) and tier
		// groups reach it only through a scope_ceiling that names them
		// (#1414). narrowGrant keeps those scopes because a client cannot
		// ask for them; without this a client that requested one read scope
		// still held admin:users, and a DCR client signed in by an admin
		// inherited the admin's whole entitlement. A loopback redirect (RFC
		// 8252 §7.3) is the one exception: the client is a program on the
		// signed-in user's own machine, such as the admin CLI or a coding
		// agent, whose port changes on every run so no record can name it.
		// The built-in self-connect
		// client and preregistered clients are neither CIMD nor dynamic, so
		// they are untouched.
		outGroups, outScopes = withoutMembership(scopes)
	}
	endpointCeiling := s.cfg.EndpointScopeCeiling
	outGroups, outScopes = applyScopeCeiling(endpointCeiling, endpointCeiling != nil, outGroups, outScopes)
	return outGroups, outScopes, ok || endpointCeiling != nil
}

// dynamicClientIDPrefix starts every client_id the server draws for a
// random RFC 7591 registration; a pinned registration starts
// db.PinnedClientIDPrefix instead.
const dynamicClientIDPrefix = "tgmcp_"

// isDynamicClientID reports whether clientID was issued by /oauth/register.
// internal/oauth refuses a preregistered client_id with the pinned prefix, so
// neither prefix can be carried by a static client or by mctl_self_connect.
func isDynamicClientID(clientID string) bool {
	return strings.HasPrefix(clientID, dynamicClientIDPrefix) ||
		strings.HasPrefix(clientID, db.PinnedClientIDPrefix)
}

// isLoopbackRedirectURI reports whether raw is an http redirect to a loopback
// host (RFC 8252 section 7.3) with no userinfo, the only shape a program on the
// user's own machine uses. A redirect that does not parse, or that is not
// plainly loopback, is not: "could not tell" must never read as "local".
func isLoopbackRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

// cimdClientMapped reports whether MCP_CLIENT_PROFILES names this CIMD client:
// a client_id or redirect_uri profile binding, or a scope ceiling (by
// client_id, client_id prefix or redirect_uri).
func (s *Server) cimdClientMapped(clientID, redirectURI string) bool {
	if _, ok := s.cfg.ClientProfiles.ScopeCeilingFor(clientID, redirectURI); ok {
		return true
	}
	return s.cfg.ClientProfiles.Resolve(clientID, redirectURI) != ""
}

// tokenOrigin is what a token's tool profile is resolved from: the client it
// is minted for and the redirect_uri of the authorization it descends from.
// RedirectURIKnown is false for a refresh-token family issued before the
// redirect_uri was stored.
type tokenOrigin struct {
	ClientID         string
	RedirectURI      string
	RedirectURIKnown bool
}

// errProfileUnresolvable: the redirect_uri a binding would be matched
// against is unknown, so whether the token must carry a profile is unknown.
var errProfileUnresolvable = errors.New("tool profile cannot be resolved: the grant's redirect_uri is unknown")

// profileUnresolvableDescription is the token-endpoint error a client gets
// for errProfileUnresolvable. A fresh authorization stores the redirect_uri.
const profileUnresolvableDescription = "this grant predates redirect_uri tool-profile binding; authorize again"

// profileFor resolves origin against the binding table. With the
// redirect_uri known, Bindings.Resolve decides, and it alone holds the
// precedence (a client_id binding wins). With it unknown, only a client_id
// binding can decide; otherwise the family is refused while any
// redirect_uri binding exists: "could not read the redirect_uri" must not
// become "matched no binding", which would mint an unprofiled token for a
// client the operator restricted. With no redirect_uri bindings an unknown
// redirect_uri cannot matter, so such families keep refreshing exactly as
// before.
func (s *Server) profileFor(origin tokenOrigin) (string, error) {
	b := s.cfg.ClientProfiles
	if origin.RedirectURIKnown {
		return b.Resolve(origin.ClientID, origin.RedirectURI), nil
	}
	// A redirect_uri scope ceiling may bound this client, and without the
	// redirect_uri whether it does is unknown: a token minted without it would
	// be wider than the operator allowed. This is checked before the client_id
	// profile is returned, or a client with a profile and no client_id ceiling
	// would skip it. A ceiling the client_id selects, exact or by prefix, wins
	// over a redirect_uri one, so a client holding its own keeps refreshing.
	if len(b.ScopeCeilingByRedirectURI) > 0 {
		if _, own := b.ClientIDScopeCeiling(origin.ClientID); !own {
			return "", errProfileUnresolvable
		}
	}
	if p, ok := b.ByClientID[origin.ClientID]; ok {
		return p, nil
	}
	if len(b.ByRedirectURI) > 0 {
		return "", errProfileUnresolvable
	}
	return "", nil
}

// issueRefreshToken generates an opaque refresh token, persists it (hashed),
// and returns the plaintext for the token response. ExpiresAt is stamped here
// from RefreshTokenTTL so callers supply only identity fields.
func (s *Server) issueRefreshToken(ctx context.Context, grantIssuedAt time.Time, rt db.RefreshToken) (string, error) {
	plaintext := randomToken(32)
	rt.ExpiresAt = s.clock().Add(s.cfg.RefreshTokenTTL)
	if err := s.store.SaveRefreshTokenForGrant(ctx, plaintext, rt, grantIssuedAt); err != nil {
		return "", err
	}
	return plaintext, nil
}

// writeTokenJSON writes a successful RFC 6749 §5.1 token response.
//
// scope is always echoed (the *granted* set, which may be empty) so a client
// never believes it holds privileges it cannot exercise — a non-admin who
// asked for "telegram:messages:send" still sees the empty granted set.
// refresh_token is omitted only when empty.
func writeTokenJSON(w http.ResponseWriter, accessToken, refreshToken string, expiresIn int, scopes []string) {
	resp := map[string]any{
		"access_token": accessToken,
		"token_type":   "Bearer",
		"expires_in":   expiresIn,
		"scope":        strings.Join(scopes, " "),
	}
	if refreshToken != "" {
		resp["refresh_token"] = refreshToken
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	_ = json.NewEncoder(w).Encode(resp)
}

func writeTokenError(w http.ResponseWriter, code, desc string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

// ----- /oauth/register (RFC 7591) -----

func (s *Server) handleClientRegistration(w http.ResponseWriter, r *http.Request) {
	userAgent := r.Header.Get("User-Agent")
	// /oauth/register is unauthenticated. Rate-limit first so a flood never
	// reaches the JSON decoder or the registration map. The audit line
	// records outcome only — no request body, no IP (the limiter already
	// keys on it), no client secret (DCR here is public-client).
	if !s.allowRegister(s.clientIP(r)) {
		s.auditRegistration(regOutcomeRateLimited, regRateLimited, "", "", "", "")
		w.Header().Set("Retry-After", "60")
		writeTokenError(w, "temporarily_unavailable", "too many registration attempts", http.StatusTooManyRequests)
		return
	}
	// Wrap the body with MaxBytesReader before json.Decode so a 1-MB attack
	// payload cannot force the JSON decoder to allocate proportional memory.
	// The cap is generous for RFC 7591 metadata fields but a non-starter for
	// OOM probes.
	if s.cfg.MaxRegisterBodyBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxRegisterBodyBytes)
	}
	// Decode into a loose map first so we can observe RFC 7591 fields we
	// otherwise drop (scope, token_endpoint_auth_method, etc.) — useful
	// for diagnosing scope-mismatch warnings in DCR clients. Re-decode
	// into the typed struct for actual processing.
	var raw map[string]any
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		s.auditRegistration(regOutcomeRejected, regMalformedBody, "", userAgent, "", "")
		writeTokenError(w, "invalid_client_metadata", "could not decode request", http.StatusBadRequest)
		return
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rawScope, _ := raw["scope"].(string)
	rawClientName, _ := raw["client_name"].(string)
	redirectURICount := 0
	if uris, ok := raw["redirect_uris"].([]any); ok {
		redirectURICount = len(uris)
	}
	s.logger().Info("oauth: client_registration request",
		"user_agent", userAgent,
		"keys", strings.Join(keys, ","),
		"client_name", rawClientName,
		"redirect_uri_count", redirectURICount,
		"scope_in_request", rawScope,
	)
	// Re-encode + decode to extract the typed shape we actually use.
	buf, err := json.Marshal(raw)
	if err != nil {
		s.auditRegistration(regOutcomeRejected, regMalformedBody, rawClientName, userAgent, "", "")
		writeTokenError(w, "invalid_client_metadata", "could not decode request", http.StatusBadRequest)
		return
	}
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.Unmarshal(buf, &req); err != nil {
		s.auditRegistration(regOutcomeRejected, regMalformedBody, rawClientName, userAgent, "", "")
		writeTokenError(w, "invalid_client_metadata", "could not decode request", http.StatusBadRequest)
		return
	}
	if len(req.RedirectURIs) == 0 {
		s.auditRegistration(regOutcomeRejected, regNoRedirectURIs, req.ClientName, userAgent, "", "")
		writeTokenError(w, "invalid_client_metadata", "redirect_uris is required", http.StatusBadRequest)
		return
	}
	if s.cfg.MaxRedirectURIs > 0 && len(req.RedirectURIs) > s.cfg.MaxRedirectURIs {
		s.auditRegistration(regOutcomeRejected, regTooManyRedirectURIs, req.ClientName, userAgent, "", "")
		writeTokenError(w, "invalid_client_metadata", fmt.Sprintf("too many redirect_uris (max %d)", s.cfg.MaxRedirectURIs), http.StatusBadRequest)
		return
	}
	for _, raw := range req.RedirectURIs {
		if s.cfg.MaxRedirectURILength > 0 && len(raw) > s.cfg.MaxRedirectURILength {
			scheme, host := redirectOrigin(raw)
			s.auditRegistration(regOutcomeRejected, regRedirectTooLong, req.ClientName, userAgent, scheme, host)
			writeTokenError(w, "invalid_redirect_uri", fmt.Sprintf("redirect_uri exceeds %d bytes", s.cfg.MaxRedirectURILength), http.StatusBadRequest)
			return
		}
	}
	// A registration naming any URI on the exact DCR allowlist is a
	// portal-class registration and must consist of listed URIs only; see
	// Config.DCRRedirectURIs. With the list empty this is always false and
	// the implicit-host path below runs exactly as before.
	pinned := s.namesDCRRedirect(req.RedirectURIs)
	if pinned {
		for _, raw := range req.RedirectURIs {
			if _, ok := s.dcrRedirectURIs[raw]; !ok {
				scheme, host := redirectOrigin(raw)
				s.auditRegistration(regOutcomeRejected, regNotOnDCRList, req.ClientName, userAgent, scheme, host)
				writeTokenError(w, "invalid_redirect_uri", "redirect_uris must all be on the DCR redirect allowlist when any of them is", http.StatusBadRequest)
				return
			}
		}
	} else {
		// Apply the SAME scheme + host policy as implicit clients. Without
		// this, a malicious /oauth/register call could supply an http://
		// attacker-controlled redirect_uri, and a later /oauth/authorize
		// call against that client_id would skip the implicit-host check
		// because validateClient trusts registered redirect_uris on
		// exact-match. Result: authorization codes redirected to an
		// attacker URL.
		for _, raw := range req.RedirectURIs {
			if err := s.validateImplicitRedirectURI(raw); err != nil {
				scheme, host := redirectOrigin(raw)
				s.auditRegistration(regOutcomeRejected, classifyRegistrationError(err), req.ClientName, userAgent, scheme, host)
				writeTokenError(w, "invalid_redirect_uri", err.Error(), http.StatusBadRequest)
				return
			}
		}
	}
	clientID := dynamicClientIDPrefix + randomToken(16)
	if pinned {
		req.RedirectURIs = canonicalRedirectSet(req.RedirectURIs)
		clientID = pinnedClientID(req.RedirectURIs)
		// Server-assigned name; the caller's client_name is ignored. See
		// db.PinnedClientName.
		req.ClientName = db.PinnedClientName
	}
	now := s.clock()
	if s.useDB && pinned {
		// No cap eviction: a pinned registration is not counted toward the
		// cap and a replay adds no row, so evicting here would let anyone
		// destroy real dynamic registrations for free by replaying the
		// portal's public registration. The name is db.PinnedClientName, and
		// the row is written once and kept as it is.
		stored, err := s.store.InsertPinnedClientReg(r.Context(), db.OAuthClientReg{
			ClientID:     clientID,
			ClientName:   req.ClientName,
			RedirectURIs: req.RedirectURIs,
			CreatedAt:    now,
		})
		if err != nil {
			s.logger().Error("oauth: persist pinned client_reg failed", "err", err)
			s.auditRegistration(regOutcomeError, regPersistFailed, req.ClientName, userAgent, "", "")
			writeTokenError(w, "server_error", "could not persist registration", http.StatusInternalServerError)
			return
		}
		req.ClientName = stored.ClientName
	} else if s.useDB {
		// Best-effort cap enforcement — see same comment in handleAuthorize.
		if err := s.store.EvictOldestClientRegIfOver(r.Context(), s.cfg.MaxRegisteredClients); err != nil {
			s.logger().Warn("oauth: client_reg eviction failed", "err", err)
		}
		if err := s.store.InsertClientReg(r.Context(), db.OAuthClientReg{
			ClientID:     clientID,
			ClientName:   req.ClientName,
			RedirectURIs: req.RedirectURIs,
			CreatedAt:    now,
		}); err != nil {
			s.logger().Error("oauth: persist client_reg failed", "err", err)
			s.auditRegistration(regOutcomeError, regPersistFailed, req.ClientName, userAgent, "", "")
			writeTokenError(w, "server_error", "could not persist registration", http.StatusInternalServerError)
			return
		}
	} else {
		s.mu.Lock()
		// Enforce the global cap. If we are at the limit, evict the oldest
		// dynamic entry (linear scan — fine at N≈1000). Built-in clients
		// (zero CreatedAt) and pinned DCR clients are not counted toward the
		// cap and are never evicted; a pinned re-registration overwrites its
		// own entry, so it never needs room either.
		if s.cfg.MaxRegisteredClients > 0 && !pinned {
			var dynamicCount int
			var oldestKey string
			var oldestAt time.Time
			for k, c := range s.clients {
				if c.CreatedAt.IsZero() || isPinnedClientID(k) {
					continue // built-in or pinned client — skip
				}
				dynamicCount++
				if oldestKey == "" || c.CreatedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = c.CreatedAt
				}
			}
			if dynamicCount >= s.cfg.MaxRegisteredClients && oldestKey != "" {
				delete(s.clients, oldestKey)
			}
		}
		if existing, ok := s.clients[clientID]; ok && pinned {
			// Write-once, as on the DB path: a replay keeps the stored entry.
			req.ClientName = existing.ClientName
		} else {
			s.clients[clientID] = &clientReg{
				ClientID:     clientID,
				ClientName:   req.ClientName,
				RedirectURIs: req.RedirectURIs,
				CreatedAt:    now,
			}
		}
		s.mu.Unlock()
	}
	resp := map[string]any{
		"client_id":                  clientID,
		"client_name":                req.ClientName,
		"redirect_uris":              req.RedirectURIs,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	}
	s.auditRegistration(regOutcomeAccepted, regOK, req.ClientName, userAgent, "", "",
		"redirect_uri_count", len(req.RedirectURIs),
		"dcr_allowlisted", pinned,
	)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

// namesDCRRedirect reports whether any of uris is on the exact DCR allowlist.
// Always false when the allowlist is empty.
func (s *Server) namesDCRRedirect(uris []string) bool {
	if len(s.dcrRedirectURIs) == 0 {
		return false
	}
	for _, u := range uris {
		if _, ok := s.dcrRedirectURIs[u]; ok {
			return true
		}
	}
	return false
}

// canonicalRedirectSet returns uris deduplicated and sorted. The strings are
// not otherwise touched: matching is byte-exact, so trimming or case-folding
// here would store a URI the allowlist check never saw.
func canonicalRedirectSet(uris []string) []string {
	seen := make(map[string]struct{}, len(uris))
	out := make([]string, 0, len(uris))
	for _, u := range uris {
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// pinnedClientID derives the client_id of a pinned DCR registration from its
// canonical redirect set. Repeating the same registration therefore returns
// the same client_id instead of minting a new row, and the number of pinned
// rows is bounded by the distinct subsets of the allowlist that are actually
// registered. client_id is public for a public PKCE client, so a
// deterministic value discloses nothing.
func pinnedClientID(canonical []string) string {
	sum := sha256.Sum256([]byte(strings.Join(canonical, "\n")))
	return db.PinnedClientIDPrefix + base64.RawURLEncoding.EncodeToString(sum[:16])
}

// isPinnedClientID reports whether clientID was minted by pinnedClientID.
func isPinnedClientID(clientID string) bool {
	return strings.HasPrefix(clientID, db.PinnedClientIDPrefix)
}

// checkPinnedRedirect re-applies the CURRENT DCR allowlist to a pinned
// client's redirect_uri at /oauth/authorize. A pinned registration outlives
// the TTL sweep, so without this an operator who removes a URI from
// OAUTH_DCR_REDIRECT_URIS would still see it accepted for as long as the row
// exists. Non-pinned clients are unaffected.
func (s *Server) checkPinnedRedirect(clientID, redirectURI string) error {
	if !isPinnedClientID(clientID) {
		return nil
	}
	if _, ok := s.dcrRedirectURIs[redirectURI]; !ok {
		return fmt.Errorf("redirect_uri %q is no longer on the DCR redirect allowlist", redirectURI)
	}
	return nil
}

// allowRegister records one /oauth/register attempt for ip and reports
// whether it is still inside RegisterRatePerMin for the current window.
// Every attempt counts — well-formed registrations are the abuse path as
// much as garbage bodies. Must not log the IP: the limiter already keys
// on it, and the audit line only needs the outcome.
func (s *Server) allowRegister(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	w, ok := s.registerHits[ip]
	if !ok || now.Sub(w.startedAt) > s.cfg.RegisterRateWindow {
		if s.cfg.MaxRegisterKeys > 0 && !ok &&
			len(s.registerHits) >= s.cfg.MaxRegisterKeys {
			// O(1) random eviction. Walking the map for the oldest window
			// held s.mu for O(N) and turned a unique-IP flood into lock
			// contention on every OAuth path that shares this mutex.
			// Expired windows are dropped by sweep.
			for k := range s.registerHits {
				delete(s.registerHits, k)
				break
			}
		}
		w = &activationFailWindow{startedAt: now}
		s.registerHits[ip] = w
	}
	if w.count >= s.cfg.RegisterRatePerMin {
		return false
	}
	w.count++
	return true
}

// validateImplicitRedirectURI applies the same policy as the implicit-client
// branch of validateClient. Factored out so /oauth/register can enforce it
// at registration time instead of waiting until /oauth/authorize.
//
// Loopback exception per RFC 8252 §7.3: native clients must be able to use
// any free port on a loopback interface. We accept the three loopback host
// forms — "localhost", IPv4 "127.0.0.1", and IPv6 "::1" — under http (no
// TLS required) so a native client on an IPv6-only host is not locked out.
func (s *Server) validateImplicitRedirectURI(raw string) error {
	u, err := validateRedirectURIShape(raw)
	if err != nil {
		return err
	}
	host := u.Hostname()
	hostWithPort := u.Host
	for _, allowed := range s.cfg.AllowedImplicitHosts {
		// An entry may be a hostname ("claude.ai"), host:port ("localhost:8080"),
		// or host/path-prefix ("oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-")
		// for multi-tenant redirect hosts where only specific path namespaces are trusted.
		allowedHost, pathPrefix, hasPath := strings.Cut(allowed, "/")
		if strings.Contains(allowedHost, ":") {
			if !strings.EqualFold(hostWithPort, allowedHost) {
				continue
			}
		} else {
			if !strings.EqualFold(host, allowedHost) {
				continue
			}
		}
		if hasPath {
			// Reject dot-segments and URL-encoded dots to prevent path-traversal evasion.
			if strings.Contains(u.Path, "/.") || strings.HasPrefix(u.Path, "./") || strings.HasPrefix(u.Path, "../") ||
				strings.Contains(raw, "%2e") || strings.Contains(raw, "%2E") {
				continue
			}
			cleanPath := path.Clean("/" + strings.TrimPrefix(u.Path, "/"))
			if strings.HasSuffix(u.Path, "/") && cleanPath != "/" {
				cleanPath += "/"
			}
			wantPrefix := "/" + strings.TrimPrefix(pathPrefix, "/")
			if strings.HasSuffix(wantPrefix, "/") || strings.HasSuffix(wantPrefix, "-") {
				if !strings.HasPrefix(cleanPath, wantPrefix) {
					continue
				}
				// A delimiter-terminated prefix like "-" requires a non-empty suffix.
				if strings.HasSuffix(wantPrefix, "-") && cleanPath == wantPrefix {
					continue
				}
			} else {
				if cleanPath != wantPrefix && !strings.HasPrefix(cleanPath, wantPrefix+"/") {
					continue
				}
			}
		}
		return nil
	}
	// Loopback addresses are accepted even when not explicitly listed in
	// AllowedImplicitHosts — the implicit deny on a non-loopback host
	// remains, but loopback is universally safe for native clients.
	if isLoopbackHost(host) {
		return nil
	}
	return withReason(
		fmt.Errorf("redirect_uri host %q is not in the allowlist", host),
		errRedirectHost,
	)
}

// validateExactRedirectURI validates an operator-configured redirect URI that
// will be matched byte for byte and so bypasses the implicit-host allowlist:
// a PreregisteredClients entry or a DCRRedirectURIs entry. It applies the
// shared shape rules (scheme, userinfo, backslash) and additionally refuses a
// fragment, which RFC 6749 §3.1.2 forbids and an exact-match comparison would
// otherwise carry into the redirect.
func validateExactRedirectURI(raw string) error {
	u, err := validateRedirectURIShape(raw)
	if err != nil {
		return err
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("redirect_uri must not contain a fragment")
	}
	// The shape check does not require an authority, and for the implicit
	// path it need not: an empty host cannot match the allowlist, so the
	// allowlist is the backstop. Exact registration deliberately skips that
	// allowlist, which leaves nothing checking the authority — "https:///cb"
	// would otherwise be accepted as a valid exact-match target.
	if u.Host == "" {
		return errors.New("redirect_uri must have a host")
	}
	return nil
}

// validateRedirectURIShape applies the host-independent redirect_uri rules
// shared by the implicit/DCR path and static pre-registration: no backslash,
// parseable, no userinfo, https except for http on a loopback host. It
// returns the parsed URL so callers can apply their own host policy on top.
func validateRedirectURIShape(raw string) (*url.URL, error) {
	// A backslash is not a valid URI character, and parsers disagree on it:
	// some read it as a path separator, others as part of userinfo. That
	// disagreement is what turns a host allowlist into an open redirect, since
	// the host approved here need not be the host a browser dials. Reject
	// before parsing so the two can never diverge.
	if strings.ContainsRune(raw, '\\') {
		return nil, errRedirectBackslash
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("redirect_uri %q is not a valid URL: %w", raw, err)
	}
	// Userinfo has no place in a redirect target, and accepting it defeats the
	// host checks below: https://evil.com@claude.ai/cb and
	// http://evil.com@localhost/cb both parse with an approved host while
	// reading as evil.com to anything that splits on the first '@' or renders
	// the URL to a user.
	if u.User != nil {
		return nil, errRedirectUserinfo
	}
	if u.Scheme != "https" {
		if u.Scheme != "http" || !isLoopbackHost(u.Hostname()) {
			return nil, withReason(
				fmt.Errorf("redirect_uri scheme %q is not allowed (must be https except for http loopback)", u.Scheme),
				errRedirectScheme,
			)
		}
	}
	return u, nil
}

// isLoopbackHost is true for the three RFC 8252 §7.3 loopback host forms.
// url.Hostname() strips the brackets around IPv6 literals so we compare
// against the bare "::1" string, not "[::1]".
func isLoopbackHost(h string) bool {
	// Host names are case-insensitive (RFC 3986 §3.2.2) but url.Parse preserves
	// whatever case it was given, so a client emitting "LOCALHOST" would
	// otherwise be turned away.
	switch strings.ToLower(h) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// ----- helpers -----

// validateClient confirms client_id was registered with redirect_uri (or, if
// AllowImplicitClient is true and the client_id was never registered, that
// redirect_uri's host appears in AllowedImplicitHosts).
//
// Implicit-client acceptance lets Claude.ai connectors work without an extra
// setup step. The host allowlist prevents the OAuth flow from being abused as
// an open redirector: even though the eventual /oauth/token call binds the
// code to the redirect_uri (so an attacker without the code_verifier cannot
// exchange a hijacked code), shipping a URL fragment to an attacker-controlled
// host would still leak the authorization_code briefly. Constraining the host
// closes that window.
// clientDisplayName resolves the operator- or client-supplied display name for
// client_id, preferring a persisted registration and falling back to the
// in-memory map that holds the built-in connect client and every
// cfg.PreregisteredClients entry. A miss yields "": the name is cosmetic and
// must never fail a token exchange.
func (s *Server) clientDisplayName(ctx context.Context, clientID string) string {
	if doc, isCIMD, err := s.resolveCIMDClient(ctx, clientID, "display_name"); isCIMD {
		if err != nil {
			return ""
		}
		return doc.ClientName
	}
	if reg, err := s.store.GetClientReg(ctx, clientID); err == nil {
		return reg.ClientName
	}
	s.mu.Lock()
	reg, ok := s.clients[clientID]
	s.mu.Unlock()
	if ok {
		return reg.ClientName
	}
	return ""
}

func (s *Server) validateClient(ctx context.Context, clientID, redirectURI string) error {
	// A URL client_id is a Client ID Metadata Document when CIMD is on: its
	// redirect URIs come from the document on the client's own host, never
	// from a registration or the implicit-host allowlist.
	if doc, isCIMD, err := s.resolveCIMDClient(ctx, clientID, "authorize"); isCIMD {
		if err != nil {
			return err
		}
		// Naming a client as the catalogue client maps it for the shared
		// callback, where its grant can call nothing.
		if s.cfg.CIMDUnmappedPolicy == CIMDPolicyRefuse && !s.cimdClientMapped(clientID, redirectURI) &&
			!s.catalogueRedirectAllowed(doc, redirectURI) {
			s.logger().Warn("oauth: cimd client refused", "where", "authorize", "client_id", clientID,
				"err", "no MCP_CLIENT_PROFILES record for this client_id (OAUTH_CIMD_UNMAPPED_POLICY=refuse)", "reason", "no_profile")
			return errCIMDRefused
		}
		s.logger().Info("oauth: cimd client admitted", "client_id", clientID, "allow_entry", doc.AllowEntry,
			"mapped", s.cimdClientMapped(clientID, redirectURI))
		return s.validateCIMDRedirect(doc, redirectURI)
	}
	if s.useDB {
		// Look up registration in the Postgres table.
		dbReg, err := s.store.GetClientReg(ctx, clientID)
		if err == nil {
			for _, u := range dbReg.RedirectURIs {
				if u == redirectURI {
					return s.checkPinnedRedirect(clientID, redirectURI)
				}
			}
			return fmt.Errorf("redirect_uri %q is not registered for client_id %q", redirectURI, clientID)
		}
		if !errors.Is(err, db.ErrOAuthNotFound) {
			// Unexpected DB error — fail closed.
			return fmt.Errorf("client validation error: %w", err)
		}
		// Not found in DB — fall through to in-memory check below so that
		// pre-registered built-in clients (e.g. ConnectClientID) are
		// recognised even when useDB is true.
	}
	// In-memory map: covers non-DB deployments and pre-registered built-in
	// clients that are not persisted to the DB.
	s.mu.Lock()
	reg, ok := s.clients[clientID]
	s.mu.Unlock()
	if ok {
		for _, u := range reg.RedirectURIs {
			if u == redirectURI {
				return s.checkPinnedRedirect(clientID, redirectURI)
			}
		}
		return fmt.Errorf("redirect_uri %q is not registered for client_id %q", redirectURI, clientID)
	}
	if !s.cfg.AllowImplicitClient {
		return fmt.Errorf("unknown client_id %q (call /oauth/register first)", clientID)
	}
	// One policy, one implementation. This branch and POST /oauth/register used
	// to carry near-identical copies of the same checks, which is how the first
	// version of this hardening left a hole: tightening only this copy still let
	// a caller register the spoofed URI, after which the exact-match path above
	// waved it through without ever re-running these checks.
	return s.validateImplicitRedirectURI(redirectURI)
}

// pkceVerify checks that SHA256(verifier) base64url-encoded equals challenge.
// Per RFC 7636 §4.6. Uses subtle.ConstantTimeCompare so a timing oracle does
// not leak how many leading bytes of the challenge match.
func pkceVerify(verifier, challenge string) bool {
	if verifier == "" || challenge == "" {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}

// PKCE length bounds per RFC 7636 §4.1 (code_verifier) and §4.2 (code_challenge):
// both values are derived from a 43–128 character alphabet of unreserved
// ASCII. Accepting shorter values would weaken the brute-force-resistance
// PKCE is meant to provide on the redirect_uri interception path.
const (
	pkceMinLen = 43
	pkceMaxLen = 128
)

// validPKCEString returns nil when s satisfies RFC 7636's syntax for both the
// code_challenge and the code_verifier: 43–128 characters drawn from
// [A-Z][a-z][0-9]-._~. Any character outside that set or any length outside
// the range is rejected.
func validPKCEString(s string) error {
	n := len(s)
	if n < pkceMinLen || n > pkceMaxLen {
		return fmt.Errorf("must be %d–%d characters (got %d)", pkceMinLen, pkceMaxLen, n)
	}
	for i := 0; i < n; i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z',
			c >= 'a' && c <= 'z',
			c >= '0' && c <= '9',
			c == '-' || c == '.' || c == '_' || c == '~':
			// allowed unreserved
		default:
			return fmt.Errorf("contains disallowed character %q at index %d (only [A-Za-z0-9-._~] permitted)", c, i)
		}
	}
	return nil
}

// randomToken returns a base64url-encoded random string of approximately the
// requested byte length. Used for state tokens, codes, and client_ids.
func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic("oauth: rand.Read failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// pkceChallenge generates the Telegram-leg PKCE pair: a random code_verifier —
// 32 random bytes base64url-encoded is 43 characters, satisfying RFC 7636's
// 43–128 unreserved-character syntax — and its S256 code_challenge. The
// verifier is stored in pendingAuth.TGCodeVerifier and replayed at the
// Telegram token exchange; the challenge is sent to Telegram up front.
func pkceChallenge() (verifier, challenge string) {
	verifier = randomToken(32)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// sanitizeOIDCError reduces a Telegram-supplied `error` query parameter to a
// short, safe token before it is shown on an error page. Standard OIDC error
// codes are lowercase snake_case; anything else — or an over-long value —
// collapses to "unknown" so a crafted callback URL cannot inject markup.
func sanitizeOIDCError(code string) string {
	if code == "" || len(code) > 64 {
		return "unknown"
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if !((c >= 'a' && c <= 'z') || c == '_') {
			return "unknown"
		}
	}
	return code
}

// botChatProbeTimeout bounds the getChat read so a slow Bot API cannot hold
// up a sign-in for long.
const botChatProbeTimeout = 2 * time.Second

// probeBotChat asks whether the login bot can see the user's chat and
// records reachable on success. Best-effort: a failed or inconclusive probe
// writes nothing and never fails the sign-in. Only success is recorded; a
// "not reachable" answer leaves any stored row alone.
func (s *Server) probeBotChat(ctx context.Context, uid, telegramID int64) {
	// The timeout bounds the Bot API read only; the write below uses the
	// request context so a slow but successful probe is still recorded.
	probeCtx, cancel := context.WithTimeout(ctx, botChatProbeTimeout)
	defer cancel()
	err := s.cfg.BotChatProbe(probeCtx, telegramID)
	result := "reachable"
	if err != nil {
		result = "error"
		var apiErr *notify.APIError
		if errors.As(err, &apiErr) {
			if o := notify.ClassifyDelivery(apiErr.StatusCode, apiErr.Description); o.Conclusive && o.State == notify.StateCannotInitiate {
				result = "not_reachable"
			}
		}
	}
	s.logger().Info("telegram oidc bot chat probe", "result", result)
	if err != nil {
		return
	}
	if _, err := s.store.RecordOIDCBotAccessGrant(ctx, uid, time.Now().UTC(), notify.SourceOIDCGetChat); err != nil {
		s.logger().Error("record oidc bot chat probe failed", "err", err)
	}
}

// acquisitionForCallback decodes the snapshot carried by the pending entry.
// A pending row minted by an image that predates the acquisition column
// carries no snapshot and decodes with an empty client; the redirect URI is
// still on the row, so the bounded client label is filled from it rather than
// lost for the whole rollout window.
func acquisitionForCallback(pending *pendingAuth, now time.Time) acquisition.Snapshot {
	snap := acquisition.Unmarshal(pending.Acquisition, now)
	if snap.MCPClient == "" && pending.RedirectURI != "" {
		snap.MCPClient = connectfunnel.ClientLabel(pending.RedirectURI)
	}
	return snap
}

// logger returns the server's logger, falling back to the process default when
// none was injected (production, and Server literals built by tests).
func (s *Server) logger() *slog.Logger {
	if s.log != nil {
		return s.log
	}
	return slog.Default()
}

// redirectForLog reduces a redirect_uri to scheme, host and path for the grant
// audit lines. The query and fragment are dropped (they can carry state or
// codes); what is left is what a redirect_uri ceiling record must match, so an
// operator can read the exact callback a client uses off the log instead of
// guessing it. An unset value logs as "" and an unparseable one as "invalid".
func redirectForLog(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "invalid"
	}
	return u.Scheme + "://" + u.Host + u.EscapedPath()
}
