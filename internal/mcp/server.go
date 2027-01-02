// Package mcp wires the three Telegram-user-account MCP tools onto an mcp-go
// streamable HTTP server.
package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync/atomic"

	"github.com/gotd/td/tg"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/mctlhq/mctl-telegram/internal/assistantinstall"
	"github.com/mctlhq/mctl-telegram/internal/audit"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/bridge"
	"github.com/mctlhq/mctl-telegram/internal/broadcast"
	"github.com/mctlhq/mctl-telegram/internal/canaryguard"
	"github.com/mctlhq/mctl-telegram/internal/config"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/edgectx"
	"github.com/mctlhq/mctl-telegram/internal/mcpui"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
	"github.com/prometheus/client_golang/prometheus"
)

// accountRemover is the part of *telegram.ClientPool that
// delete_telegram_account uses.
type accountRemover interface {
	RemoveAtomic(userID int64, fn func() error) error
}

type Server struct {
	Store     *db.Store
	Pool      *telegram.ClientPool
	AllowSend bool
	Confirms  *ConfirmStore
	// PARevoker, when set, revokes the provider tokens of the account's
	// Personal Assistant connections before delete_telegram_account
	// (Store.RevokeAccountPATokens, #1338). nil, while the server does not
	// run the PA linking flow, keeps the delete as it was: the purge itself
	// refuses an account whose connection holds tokens.
	PARevoker db.PATokenRevoker
	// accountRemover replaces Pool for delete_telegram_account in tests, so
	// they can see whether the deletion reached RemoveAtomic. nil uses Pool.
	accountRemover accountRemover
	// Limiter is the per-identity / per-peer write-action limiter.
	// Optional: when nil, AllowPeer checks are skipped.
	Limiter *audit.RateLimiter
	// RevocationCache is the denylist snapshot the auth providers read. The
	// revoke_worker_token tool forces it forward after recording a
	// revocation so an evicted daemon cannot reconnect against a stale
	// snapshot. When nil, revocation still takes effect within the cache's
	// own TTL; only the immediate-reconnect window is left open.
	RevocationCache interface {
		Refresh(ctx context.Context) error
	}
	// WorkerTokenMinter issues Local Bridge / read-only worker credentials.
	// nil in any deployment that must not mint one; see
	// WithWorkerTokenMinter.
	WorkerTokenMinter WorkerTokenMinter

	// Hub routes MCP tool calls to Local Bridge daemons. When nil, all
	// tools fall back to Pool.Borrow (hosted mode only).
	Hub *bridge.Hub
	// FirstCall is told about every successful tools/list and tools/call so
	// the connect first-call funnel can close the caller's open grant
	// (issue #960). nil records nothing; see WithConnectFunnel.
	FirstCall FirstCallRecorder
	// Metrics is optional; when non-nil, tool invocation counters and
	// duration histograms are recorded.
	Metrics *metrics.Registry
	// PeerCache is an optional in-memory cache for resolved Telegram peers.
	// When nil (default), every call resolves the peer fresh via the Telegram API.
	PeerCache *telegram.PeerCache
	// DemoReviewerTGID, when non-zero, pins the reviewer/demo identity whose
	// writes are refused regardless of the per-account send_enabled flag
	// (set by WithDemoReviewer only when reviewer mode is enabled), except
	// send_message and send_reply to a peer in DemoReviewerWritePeers. This
	// is the authoritative barrier for the directory reviewer account: the
	// connect flow re-enables send_enabled and the client may auto-execute
	// the send tool, so neither is a dependable guarantee on its own. See
	// reviewer.go.
	DemoReviewerTGID int64
	// CanaryTelegramIDs are the monitoring canary's accounts
	// (CANARY_TELEGRAM_IDS). disconnect_telegram_account,
	// delete_telegram_account, revoke_telegram_session and
	// set_telegram_access with tier "none" refuse to act on such an account
	// unless confirm_canary is true. Nil guards nothing. See WithCanaryGuard
	// and internal/canaryguard.
	CanaryTelegramIDs canaryguard.Set
	// DemoReviewerWritePeers is the reviewer's write allowlist, keyed by
	// canonical "user:<id>" / "chat:<id>" / "channel:<id>". Empty or nil
	// allows nothing.
	DemoReviewerWritePeers map[string]bool
	// ToolFilter controls which MCP tools are registered. "all" (default)
	// registers every tool; "read-only" registers only tools with
	// ReadOnlyHint=true (set via WithToolFilter).
	ToolFilter string
	// Broadcast is the issue-439 broadcast service behind the operator
	// tools; nil makes those tools refuse. BroadcastApprovalURL is the web
	// page a human approves prepared campaigns on. See WithBroadcast.
	Broadcast            *broadcast.Service
	BroadcastApprovalURL string
	// ManageURL is the absolute URL of the browser manage page, where the
	// owner can turn real sends on after signing in with Telegram. Set only
	// when that page is mounted (local-jwt mode); "" makes the send hint
	// fall back to naming the operator tool set_account_send.
	ManageURL string
	// MediaStore holds pending media download references keyed by confirmation_id.
	MediaStore *MediaStore
	// MediaDownloadMaxBytes is the maximum number of bytes allowed per get_media
	// download. 0 means no cap.
	MediaDownloadMaxBytes int64
	// MediaUploadMaxBytes is the maximum number of bytes allowed per send_media
	// upload (file_url fetch or file_base64 decode). 0 means no cap.
	MediaUploadMaxBytes int64
	// MediaTextInlineCapBytes (issue #705) is the total base64 length above
	// which a media-bearing result (messagesResult, getMediaResult) omits the
	// bytes from the text content block, keeping them in structuredContent
	// only. 0 (the zero value, and the default for any *Server not wired
	// through cmd/server/main.go's config plumbing) means "always inline" —
	// byte-for-byte the pre-#705 behavior, which is also the documented
	// MEDIA_TEXT_INLINE_CAP_BYTES=0 escape hatch. See mediaJSONResult.
	MediaTextInlineCapBytes int64
	// mediaGate (issue #705) bounds how many media operations (a
	// fetchMediaInline call, a get_media download) may be in flight at once.
	// nil (default) imposes no limit — see WithMediaConcurrency.
	mediaGate *mediaGate
	// Version is reported to MCP clients in the initialize response. Empty
	// falls back to "dev" in HTTPHandler.
	Version string
	// AppsEnabled gates the MCP Apps (SEP-1865) prototype surface: the
	// "io.modelcontextprotocol/ui" extension capability, the resource
	// capability, the internal/mcpui triage App resource, the _meta.ui link
	// on its backing tools, and the prepare_send_message tool. false (the
	// default) reproduces today's tools-only surface byte-for-byte -- see
	// WithAppsEnabled and newMCPServer.
	AppsEnabled bool
	// AppsWorkspaceOnly limits App resources and host-side tool visibility.
	AppsWorkspaceOnly bool
	// AppsPilot enables the read-only Workspace on interactive canary OAuth grants.
	AppsPilot bool
	// BroadcastContent is the BROADCAST_CONTENT_ENABLED switch handed to
	// every content read, and to the Local Bridge daemon in the call's
	// arguments. New turns it on; a bare &Server{} leaves it off, which
	// refuses broadcast channels (fail closed). Set by WithBroadcastContent.
	BroadcastContent telegram.BroadcastContent
	// sponsoredViews de-duplicates sponsored view reports per user (issue
	// #906). New sets it; nil reports every returned item.
	sponsoredViews *telegram.SponsoredViews
	// Assistants is the install service behind list_assistants,
	// install_assistant and update_install (#1021); nil makes them refuse.
	// See WithAssistants.
	Assistants *assistantinstall.Service
	// Replies holds draft_reply confirmations for send_reply (core-reply
	// profile). nil makes both tools refuse.
	Replies *ReplyStore
	// replyResolve and replyDeliver replace the Telegram calls of
	// draft_reply and send_reply in tests; nil means the client pool.
	replyResolve func(ctx context.Context, userID int64, peer string) (*telegram.ReplyTarget, error)
	replyDeliver func(ctx context.Context, userID int64, target *telegram.ReplyTarget, text string) (*telegram.SendResult, error)
	// replyTopic replaces the topic check of draft_reply in tests, after
	// replyResolve; nil with replyResolve set refuses a topic_id.
	replyTopic func(ctx context.Context, userID int64, target *telegram.ReplyTarget, topicID int) (*telegram.ReplyTarget, error)
	// replyMessage replaces the specific message check of draft_reply in tests.
	replyMessage func(ctx context.Context, userID int64, target *telegram.ReplyTarget, messageID, topicID int) (*telegram.ReplyTarget, error)
	// draftSave replaces the Telegram call of save_draft in tests; nil
	// means the client pool.
	draftSave func(ctx context.Context, userID int64, peer, text string, overwrite bool, topicID int) (telegram.DraftResult, error)
	// unreadFolder replaces the Telegram calls of get_unread_messages with
	// folder in tests; nil means the real ones.
	unreadFolder func(ctx context.Context, userID int64, folderID, limit int) ([]telegram.Message, []*tg.Message, *telegram.Sponsored, telegram.FolderScan, error)
	// setDialogState replaces the Telegram dialog settings write in tests.
	setDialogState func(ctx context.Context, userID int64, peer, action string) error
	// readMark replaces the Telegram call of mark_read in tests; nil means
	// the client pool.
	readMark func(ctx context.Context, userID int64, peer string, maxID, topicID int) (telegram.MarkReadResult, error)
}

func New(store *db.Store, pool *telegram.ClientPool, allowSend bool) *Server {
	return &Server{
		Store:      store,
		Pool:       pool,
		AllowSend:  allowSend,
		Confirms:   NewConfirmStore(),
		MediaStore: NewMediaStore(),
		Replies:    NewReplyStore(),

		BroadcastContent: telegram.BroadcastContentAllowed,
		sponsoredViews:   telegram.NewSponsoredViews(telegram.SponsoredViewTTL),
	}
}

// WithVersion sets the version reported to MCP clients in the initialize
// response. Empty leaves the "dev" fallback applied in HTTPHandler. Returns
// the receiver for chaining.
func (s *Server) WithVersion(v string) *Server {
	if v != "" {
		s.Version = v
	}
	return s
}

// WithLimiter wires a shared *audit.RateLimiter so destructive tools can
// take a per-(identity, peer) tap on the same bucket store used by HTTP
// middleware. Returns the receiver for chaining.
func (s *Server) WithLimiter(l *audit.RateLimiter) *Server {
	s.Limiter = l
	return s
}

// WithHub wires the Local Bridge Hub so that tools dispatched for a
// local-mode user are forwarded to the daemon instead of Pool.Borrow.
// Returns the receiver for chaining.
func (s *Server) WithHub(h *bridge.Hub) *Server {
	s.Hub = h
	return s
}

// WithRevocationCache wires the worker-token denylist so revoke_worker_token
// can force it current before an evicted daemon gets a chance to reconnect.
func (s *Server) WithRevocationCache(c interface {
	Refresh(ctx context.Context) error
}) *Server {
	s.RevocationCache = c
	return s
}

// WithWorkerTokenMinter wires the worker-token mint policy so mint_worker_token
// can issue a credential. Left nil when this deployment must not mint one —
// cmd/server/main.go gates the HTTP endpoints on workerTokenMintable (only
// AUTH_MODE=local-jwt can enforce revocation), and the tool is gated on the
// same decision by simply not being given a minter. The tool then refuses,
// rather than the deployment quietly gaining a mint path the HTTP surface
// deliberately withholds.
func (s *Server) WithWorkerTokenMinter(m WorkerTokenMinter) *Server {
	s.WorkerTokenMinter = m
	return s
}

// WithMetrics wires a *metrics.Registry so tool invocations are counted and
// their durations are histogrammed. If a media admission gate is already
// installed (WithMediaConcurrency called first), its in-flight gauge is
// back-filled from m so the gauge ends up wired regardless of call order —
// see WithMediaConcurrency. Both options are startup-only: they run during
// *Server construction, before any goroutine can call mediaGate.acquire, so
// this assignment never races the hot path. Returns the receiver for
// chaining.
func (s *Server) WithMetrics(m *metrics.Registry) *Server {
	s.Metrics = m
	if s.mediaGate != nil && m != nil {
		s.mediaGate.inFlight = m.MediaInflight
	}
	return s
}

// WithPeerCache wires an in-memory peer resolution cache to reduce repeated
// ContactsResolveUsername calls. Returns the receiver for chaining.
func (s *Server) WithPeerCache(pc *telegram.PeerCache) *Server {
	s.PeerCache = pc
	return s
}

// WithDemoReviewer pins the demo/reviewer Telegram id whose writes are
// refused except send_message and send_reply to one of writePeers
// (DEMO_REVIEWER_WRITE_PEERS). Pass 0 (the default) to disable; an empty
// writePeers lets the reviewer write nowhere. Returns the receiver for
// chaining.
func (s *Server) WithDemoReviewer(tgID int64, writePeers []string) *Server {
	s.DemoReviewerTGID = tgID
	s.DemoReviewerWritePeers = reviewerWritePeerSet(writePeers)
	return s
}

// WithCanaryGuard sets the monitoring canary's accounts; see
// CanaryTelegramIDs.
func (s *Server) WithCanaryGuard(ids canaryguard.Set) *Server {
	s.CanaryTelegramIDs = ids
	return s
}

// WithToolFilter sets the MCP tool registration filter. "all" registers every
// tool; "read-only" registers only tools annotated with ReadOnlyHint=true,
// providing an operator-level gate that prevents write tools from appearing in
// the MCP tool list regardless of OAuth scopes. Returns the receiver for chaining.
func (s *Server) WithToolFilter(f string) *Server {
	s.ToolFilter = f
	return s
}

// WithAppsEnabled sets whether the MCP Apps prototype surface (extension
// capability, resource capability, the triage App resource, and _meta.ui on
// its backing tools) is registered. false (the default, and what this PR
// ships with) reproduces the current tools-only surface exactly. Returns the
// receiver for chaining, following the WithToolFilter shape.
func (s *Server) WithAppsEnabled(b bool) *Server {
	s.AppsEnabled = b
	return s
}

// WithAppsWorkspaceOnly selects the Workspace-only App surface.
func (s *Server) WithAppsWorkspaceOnly(b bool) *Server {
	s.AppsWorkspaceOnly = b
	return s
}

// WithAppsPilot enables the restricted Workspace pilot on the existing route.
func (s *Server) WithAppsPilot(enabled bool) *Server {
	s.AppsPilot = enabled
	return s
}

func (s *Server) legacyAppsEnabled() bool {
	return s.AppsEnabled && !s.AppsWorkspaceOnly && s.ToolFilter != config.TelegramWorkspaceReadOnly
}

// WithBroadcastContent sets the BROADCAST_CONTENT_ENABLED switch. Returns
// the receiver for chaining.
func (s *Server) WithBroadcastContent(enabled bool) *Server {
	s.BroadcastContent = telegram.BroadcastContent(enabled)
	return s
}

// WithMediaConcurrency bounds the number of concurrent media operations
// (fetchMediaInline calls, get_media downloads) to n. n<=0 means unlimited —
// no gate is installed (mediaGate stays nil), which is what every *Server not
// explicitly opted in (including every existing test and mcp.New's bare
// construction) gets. When a *metrics.Registry is already wired (WithMetrics
// called first), the gate's in-flight gauge is connected to it immediately;
// called before WithMetrics, WithMetrics back-fills the gauge once it runs —
// see WithMetrics. Either order ends with the gauge wired; only omitting
// WithMetrics entirely leaves the gate enforcing its limit with no gauge.
// Returns the receiver for chaining, following the
// WithToolFilter/WithAppsEnabled shape.
func (s *Server) WithMediaConcurrency(n int) *Server {
	if n <= 0 {
		s.mediaGate = nil
		return s
	}
	var inFlight prometheus.Gauge
	if s.Metrics != nil {
		inFlight = s.Metrics.MediaInflight
	}
	s.mediaGate = newMediaGate(n, inFlight)
	return s
}

// WithManageURL sets ManageURL and returns s.
func (s *Server) WithManageURL(url string) *Server {
	s.ManageURL = url
	return s
}

// toolPassesFilter is the process-wide registration boundary. The isolated
// profile's inventory is independent of tool annotations and OAuth scopes.
func toolPassesFilter(tool mcplib.Tool, filter string) bool {
	switch filter {
	case "", "all":
		return true
	case "read-only":
		return tool.Annotations.ReadOnlyHint != nil && *tool.Annotations.ReadOnlyHint
	case config.TelegramWorkspaceReadOnly:
		switch tool.Name {
		case "list_dialogs", "list_folders", "list_topics", "get_unread_messages",
			"get_messages", "search_messages", "get_my_identity", "get_my_send_status", "telegram_dashboard":
			return true
		}
	}
	return false
}

// addTool registers a (tool, handler) pair unless ToolFilter excludes the tool.
// The pair arguments match the two-value return of s.toolXxx() builder methods.
func (s *Server) addTool(srv *mcpserver.MCPServer, tool mcplib.Tool, handler mcpserver.ToolHandlerFunc) {
	if c, ok := toolClasses[tool.Name]; ok {
		idempotent := c.idempotent
		tool.Annotations.IdempotentHint = &idempotent
	}
	if !toolPassesFilter(tool, s.ToolFilter) {
		return
	}
	if s.ToolFilter == config.TelegramWorkspaceReadOnly && (tool.Name == "get_messages" || tool.Name == "get_unread_messages") {
		handler = withoutWorkspaceMedia(handler)
	}
	if s.AppsEnabled && s.AppsWorkspaceOnly {
		setWorkspaceToolVisibility(&tool)
	}
	srv.AddTool(tool, handler)
}

// addToolUI registers a (tool, handler) pair like addTool, additionally
// attaching the MCP Apps _meta.ui link (withUIResourceURI) when s.AppsEnabled is
// true. With the flag off this is exactly addTool: no tool carries Meta.
// Used only for the tools the triage App composes (see apps.go).
func (s *Server) addToolUI(srv *mcpserver.MCPServer, tool mcplib.Tool, handler mcpserver.ToolHandlerFunc) {
	s.addToolUITo(srv, tool, handler, mcpui.ResourceURI)
}

// addToolUITo is addToolUI for a chosen ui:// document. The dashboard tools
// and the two writes the dashboard prepares point at the dashboard document.
func (s *Server) addToolUITo(srv *mcpserver.MCPServer, tool mcplib.Tool, handler mcpserver.ToolHandlerFunc, uri string) {
	if s.legacyAppsEnabled() || (s.AppsEnabled && (uri == mcpui.WorkspaceResourceURI || uri == mcpui.AudienceResourceURI)) {
		withUIResourceURI(uri)(&tool)
	}
	s.addTool(srv, tool, handler)
}

// handleReadAppResource serves an MCP App document for resources/read.
// It requires an authenticated identity so an AUTH_REQUIRED=false deployment
// does not serve the App body anonymously even though the flag is on --
// matching the auth check every tool handler in this package performs via
// auth.From(ctx).
func (s *Server) handleReadAppResource(ctx context.Context, req mcplib.ReadResourceRequest) ([]mcplib.ResourceContents, error) {
	version := mcpui.WorkspaceResourceVersion(req.Params.URI)
	workspace := version != ""
	audience := req.Params.URI == mcpui.AudienceResourceURI && s.ToolFilter != config.TelegramWorkspaceReadOnly
	if (s.AppsWorkspaceOnly || s.ToolFilter == config.TelegramWorkspaceReadOnly) && !workspace && !audience {
		return nil, errors.New("unknown resource")
	}
	if auth.From(ctx) == nil {
		if workspace {
			slog.InfoContext(ctx, "mcp workspace resource read", "resource_version", version, "status", "authentication_required")
		}
		return nil, errors.New("authentication required")
	}
	if catalogueOnly(auth.From(ctx)) {
		return nil, errors.New(catalogueDeniedMessage)
	}
	if req.Params.URI != mcpui.ResourceURI && req.Params.URI != mcpui.DashboardResourceURI && !workspace && !audience {
		return nil, errors.New("unknown resource")
	}
	contents := mcpui.Contents(req.Params.URI)
	if workspace {
		slog.InfoContext(ctx, "mcp workspace resource read", "resource_version", version, "status", "ok")
	}
	return contents, nil
}

func withoutWorkspaceMedia(next mcpserver.ToolHandlerFunc) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcplib.CallToolRequest) (*mcplib.CallToolResult, error) {
		if fetch, present := req.GetArguments()["fetch_media"]; present && fetch != false {
			return mcplib.NewToolResultError("media downloads are disabled on this endpoint"), nil
		}
		return next(ctx, req)
	}
}

func (s *Server) HTTPHandler() http.Handler {
	normal := s.streamableHandler()
	if !s.AppsPilot {
		return normal
	}
	// Both handlers are constructed once. Keep the same stores, limiters and
	// telemetry, and constrain the pilot at dispatch as well as discovery.
	pilot := *s
	pilot.AppsEnabled = true
	pilot.AppsWorkspaceOnly = true
	pilot.ToolFilter = config.TelegramWorkspaceReadOnly
	restricted := pilot.streamableHandler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := auth.From(r.Context())
		if id != nil && id.Provider == "tg-mcp" && id.ClientID != "" && s.CanaryTelegramIDs.Contains(id.TelegramID) {
			restricted.ServeHTTP(w, r)
			return
		}
		normal.ServeHTTP(w, r)
	})
}

func (s *Server) streamableHandler() http.Handler {
	srv := s.newMCPServer()
	s.initToolInvocationSeries(srv)
	return mcpserver.NewStreamableHTTPServer(
		srv,
		mcpserver.WithHTTPContextFunc(httpContext),
	)
}

// toolInvocationStatuses are every status label mctl_tool_invocations_total
// can carry (see callRecord.metricStatus).
var toolInvocationStatuses = []string{"ok", "error", statusCallerError, statusNoSession}

// initToolInvocationSeries creates every user-traffic series of
// mctl_tool_invocations_total at zero, for each registered tool and status.
//
// A counter child exists only after its first use, so after a deploy the
// status="error" series of a healthy service does not exist, and the first
// error appears as a series that starts at 1 with no earlier sample. Window
// functions (rate, increase) cannot see that first increment, and rate() on
// a young series extrapolates it: on 2026-11-18 16:20Z two real errors in 115
// calls were recorded as a 0.150 error ratio and paged the fast-burn alert
// (docs/slo.md, "Minimum-volume guard"). A series that starts at 0 makes the
// first error an ordinary increment.
//
// Only traffic="user" is created: it is the class the tool-availability SLI
// reads, and the canary series appear with the canary's first call. The
// tool set is the registered one, so a tool added later is covered without a
// second list. Called once, from HTTPHandler; it changes no value and does
// nothing when no registry is wired.
func (s *Server) initToolInvocationSeries(srv *mcpserver.MCPServer) {
	if s.Metrics == nil {
		return
	}
	for name := range srv.ListTools() {
		for _, status := range toolInvocationStatuses {
			s.Metrics.ToolInvocationsTotal.WithLabelValues(name, status, metrics.TrafficUser)
		}
	}
}

// httpContext is what every tool call's ctx is built from. It carries the
// request-identity facts (Cf-Ray, the portal/direct route decided by Cf-Worker,
// the MCP routing headers) down to the audit write, which is the correlation
// contract of mctl-telegram#617 Slice 2. Split out of HTTPHandler so the
// capture is exercised by a test rather than only by a deployed request.
func httpContext(_ context.Context, r *http.Request) context.Context {
	return edgectx.With(r.Context(), edgectx.FromRequest(r))
}

// newMCPServer builds the MCP server with every tool registered. It is the
// single place the tool set is enumerated, which is what lets
// portal_allowlist_test.go hold docs/portal-allowlist.json to the same list
// without a second hand-maintained copy.
func (s *Server) newMCPServer() *mcpserver.MCPServer {
	v := s.Version
	if v == "" {
		v = "dev"
	}
	// registered is late-bound: the hook is built before the server exists, and
	// the set of registered tool names is stored once every tool is added.
	var registered atomic.Pointer[map[string]struct{}]
	hooks := s.firstCallHooks(s.jsonrpcHooks(&registered))
	hooks.AddAfterListTools(logWorkspaceDiscovery)
	opts := []mcpserver.ServerOption{
		mcpserver.WithToolCapabilities(true),
		// mctl-telegram#696: a single recording path for every tools/call
		// outcome. recordToolCall wraps every resolved tool handler so a
		// tool added later cannot reintroduce the pre-#696 blind spots
		// (early returns that skip Server.audit); jsonrpcHooks covers the
		// JSON-RPC-level rejections that never resolve a handler at all
		// (unknown tool, unparsable body, disabled capability). See
		// record.go.
		mcpserver.WithToolHandlerMiddleware(s.recordToolCall),
		// Before every other guard: a catalogue-only credential calls
		// nothing (catalogue.go).
		mcpserver.WithToolHandlerMiddleware(s.catalogueCallGuard),
		// Inside recordToolCall, so a call refused for breaking the
		// caller's tool profile is recorded like any handler refusal
		// (profiles.go).
		mcpserver.WithToolHandlerMiddleware(s.profileArgGuard),
		// Also inside recordToolCall: the reviewer identity's refused
		// writes are recorded like any other refusal (reviewer.go).
		mcpserver.WithToolHandlerMiddleware(s.reviewerWriteGuard),
		// Also inside recordToolCall, so a hidden-chat refusal is recorded
		// like any other (hidden.go, mctl-telegram#1152).
		mcpserver.WithToolHandlerMiddleware(s.hiddenScopeGuard),
		mcpserver.WithHooks(hooks),
		// Discovery and invocation follow the caller's scopes: mcp-go
		// applies this filter on tools/list and again on tools/call, so a
		// tool the identity may not use is neither shown nor callable. The
		// unfiltered ListTools() below is what the descriptor snapshot and
		// the portal allowlist test enumerate. See toolscopes.go.
		mcpserver.WithToolFilter(scopeToolFilter),
	}
	if s.AppsEnabled {
		opts = append(opts,
			mcpserver.WithResourceCapabilities(false, false),
			mcpserver.WithExtensions(mcpui.ExtensionCapability()),
		)
	}
	srv := mcpserver.NewMCPServer(
		"MCTL Assistant",
		v,
		opts...,
	)
	if s.AppsEnabled {
		if s.legacyAppsEnabled() {
			srv.AddResource(mcpui.Resource(), s.handleReadAppResource)
			srv.AddResource(mcpui.DashboardResource(), s.handleReadAppResource)
		}
		workspace := mcpui.WorkspaceResource()
		for _, uri := range []string{workspace.URI, mcpui.WorkspaceResourceV3URI, mcpui.WorkspaceResourceV2URI, mcpui.PreviousWorkspaceResourceURI} {
			workspace.URI = uri
			srv.AddResource(workspace, s.handleReadAppResource)
		}
		// The audience report view belongs to an admin tool, which the
		// read-only Workspace endpoint does not publish.
		if s.ToolFilter != config.TelegramWorkspaceReadOnly {
			srv.AddResource(mcpui.AudienceResource(), s.handleReadAppResource)
		}
		t, h := s.toolTelegramDashboard()
		s.addToolUITo(srv, t, h, mcpui.WorkspaceResourceURI)
	}
	{
		t, h := s.toolListDialogs()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolListFolders()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolListTopics()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolGetUnreadMessages()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolGetMessages()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolGetMessageContext()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetMessageReactions()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolListPinnedMessages()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSendMessage()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolPinMessage()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolPrepareGetMedia()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolGetMedia()
		s.addTool(srv, t, h)
	}
	if s.legacyAppsEnabled() {
		t, h := s.toolPrepareSendMessage()
		s.addToolUI(srv, t, h)
		for _, reg := range []func() (mcplib.Tool, mcpserver.ToolHandlerFunc){
			s.toolListDashboardTemplates,
			s.toolGetDashboardTemplate,
			s.toolSaveDashboardTemplate,
			s.toolDeleteDashboardTemplate,
			s.toolPrepareDashboardAction,
		} {
			t, h := reg()
			s.addToolUITo(srv, t, h, mcpui.DashboardResourceURI)
		}
	}
	{
		t, h := s.toolSendMedia()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolDraftReply()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSendReply()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolDisconnectAccount()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolDeleteAccount()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetMyAuditLog()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetMySendStatus()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetMyIdentity()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolListIdentities()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetAcquisitionReport()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetConnectAudienceReport()
		s.addToolUITo(srv, t, h, mcpui.AudienceResourceURI)
	}
	{
		t, h := s.toolSetAccess()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSetPAPrincipalDisabled()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetPAPrincipalStatus()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSetAccountSend()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSetSendConsent()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolRevokeLocalBridgeDevice()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetMyNotificationPreferences()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSetMyNotificationPreferences()
		s.addTool(srv, t, h)
	}
	for _, reg := range []func() (mcplib.Tool, mcpserver.ToolHandlerFunc){
		s.toolListAssistants, s.toolInstallAssistant, s.toolUpdateInstall,
		s.toolForkAssistant, s.toolUpdateFork, s.toolDeleteFork,
	} {
		t, h := reg()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSetAccountMode()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolProvisionLocalAccount()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolGetUserAuditLog()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolRevokeSession()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolRevokeWorkerToken()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolMintWorkerToken()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolEditMessage()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolDeleteMessages()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolForwardMessages()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSearchMessages()
		s.addToolUI(srv, t, h)
	}
	{
		t, h := s.toolSetReaction()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolSaveDraft()
		// Linked to the dashboard only while MCP Apps are on, so the App can
		// call the write it prepared. The flag-off surface stays meta-free.
		s.addToolUITo(srv, t, h, mcpui.DashboardResourceURI)
	}
	{
		t, h := s.toolSetDialogState()
		s.addTool(srv, t, h)
	}
	{
		t, h := s.toolMarkRead()
		s.addToolUITo(srv, t, h, mcpui.DashboardResourceURI)
	}
	for _, reg := range []func() (mcplib.Tool, mcpserver.ToolHandlerFunc){
		s.toolPrepareBroadcast, s.toolListBroadcasts, s.toolGetBroadcast, s.toolCancelBroadcast,
	} {
		t, h := reg()
		s.addTool(srv, t, h)
	}
	tools := srv.ListTools()
	names := make(map[string]struct{}, len(tools))
	for name := range tools {
		names[name] = struct{}{}
	}
	registered.Store(&names)
	return srv
}

// Tiny helper used by tool implementations.
func toolErr(format string, a ...any) *mcplib.CallToolResult {
	return mcplib.NewToolResultError(formatErr(format, a...))
}

// storeErr is toolErr for a *db.Store failure unrelated to the audit log
// itself: it hints ReasonStoreError so the failure is recorded as such
// instead of being guessed from the error text. The store's client-fault
// sentinels (a caller-supplied id that does not exist, an unknown
// preference key/state) are not database faults and are hinted as
// not_found / invalid_argument instead, so store_error keeps meaning "our
// database failed".
func (s *Server) storeErr(ctx context.Context, tool string, err error) *mcplib.CallToolResult {
	hintReason(ctx, storeErrReason(err))
	return toolErr("%s: %v", tool, err)
}

// storeErrReason maps a *db.Store error to the reason storeErr hints.
func storeErrReason(err error) string {
	switch {
	case errors.Is(err, db.ErrCampaignNotFound),
		errors.Is(err, db.ErrDeviceNotFound),
		errors.Is(err, db.ErrUserNotFound):
		return ReasonNotFound
	case errors.Is(err, db.ErrUnknownNotificationCategory),
		errors.Is(err, db.ErrUnknownNotificationState):
		return ReasonInvalidArgument
	}
	return ReasonStoreError
}

func formatErr(format string, a ...any) string {
	if len(a) == 0 {
		return format
	}
	return sprintf(format, a...)
}

// sprintf is a thin wrapper to avoid importing fmt in tools.go duplicates.
func sprintf(format string, a ...any) string {
	return fmtSprintfImpl(format, a...)
}
