package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gotd/contrib/middleware/ratelimit"

	gotdtelegram "github.com/gotd/td/telegram"
	mctltelegram "github.com/mctlhq/mctl-telegram"
	"github.com/mctlhq/mctl-telegram/internal/agent/control"
	"github.com/mctlhq/mctl-telegram/internal/agent/executor"
	"github.com/mctlhq/mctl-telegram/internal/agent/listener"
	"github.com/mctlhq/mctl-telegram/internal/agent/profile"
	"github.com/mctlhq/mctl-telegram/internal/agent/queue"
	"github.com/mctlhq/mctl-telegram/internal/agent/turn"
	"github.com/mctlhq/mctl-telegram/internal/agentapi"
	"github.com/mctlhq/mctl-telegram/internal/assistant"
	"github.com/mctlhq/mctl-telegram/internal/assistantinstall"
	"github.com/mctlhq/mctl-telegram/internal/assistantregistry"
	"github.com/mctlhq/mctl-telegram/internal/audit"
	"github.com/mctlhq/mctl-telegram/internal/auth"
	"github.com/mctlhq/mctl-telegram/internal/auth/k8ssa"
	"github.com/mctlhq/mctl-telegram/internal/auth/localdev"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/auth/sharedhmac"
	"github.com/mctlhq/mctl-telegram/internal/bot"
	"github.com/mctlhq/mctl-telegram/internal/botapi"
	"github.com/mctlhq/mctl-telegram/internal/bridge"
	"github.com/mctlhq/mctl-telegram/internal/broadcast"
	"github.com/mctlhq/mctl-telegram/internal/config"
	"github.com/mctlhq/mctl-telegram/internal/connectfunnel"
	"github.com/mctlhq/mctl-telegram/internal/crypto"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/digest"
	"github.com/mctlhq/mctl-telegram/internal/events"
	"github.com/mctlhq/mctl-telegram/internal/humaninput"
	mcpapp "github.com/mctlhq/mctl-telegram/internal/mcp"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/netctx"
	"github.com/mctlhq/mctl-telegram/internal/oauth"
	"github.com/mctlhq/mctl-telegram/internal/oauth/cimd"
	"github.com/mctlhq/mctl-telegram/internal/paserver"
	"github.com/mctlhq/mctl-telegram/internal/productupdate"
	"github.com/mctlhq/mctl-telegram/internal/sweeper"
	"github.com/mctlhq/mctl-telegram/internal/telegram"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
	"github.com/mctlhq/mctl-telegram/internal/ui"
	"github.com/mctlhq/mctl-telegram/internal/web"
	"github.com/mctlhq/mctl-telegram/internal/workctx"
	"github.com/mctlhq/mctl-telegram/internal/workertoken"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/time/rate"
)

// version is set via -ldflags "-X main.version=..." at build time (see
// Dockerfile), matching every other binary in this repo.
var version = "dev"

// dbConnectRetryInterval/dbConnectRetryTimeout bound the startup database
// connection wait (see db.OpenWithRetry). A short fixed interval recovers
// the common case (a netpol race that resolves in well under a second, per
// mctl-gitops#866, #1108) almost as fast as a tight loop without adding 2 s of
// rollout dead time, while the total timeout keeps a genuinely unreachable
// database failing fast on the order of minutes, not hanging indefinitely.
const (
	dbConnectRetryInterval = 250 * time.Millisecond
	dbConnectRetryTimeout  = 2 * time.Minute
)

func main() {
	inner := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	})
	slog.SetDefault(slog.New(audit.NewRedactingHandler(inner)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load", "err", err)
		os.Exit(1)
	}
	// LOG_LEVEL was read into the config and never applied, so debug lines
	// could not be switched on. A bad value keeps Info and says so.
	if err := applyLogLevel(logLevel, cfg.LogLevel); err != nil {
		slog.Warn("log level not applied, keeping info", "err", err)
	}
	if err := checkBootGuard(cfg); err != nil {
		slog.Error("boot guard", "err", err)
		os.Exit(1)
	}
	if err := checkTestDC(cfg); err != nil {
		slog.Error("boot guard", "err", err)
		os.Exit(1)
	}
	// The bot-start bridge authenticator is validated here, before anything
	// is opened or any background worker starts, so a set but unusable
	// BOT_START_BRIDGE_TOKEN exits without skipping a shutdown tail. The
	// route itself is mounted later with the rest of the router.
	bridgeAuth, err := botStartBridgeAuth(cfg.BotStartBridgeToken)
	if err != nil {
		slog.Error("bot-start bridge", "err", err)
		os.Exit(1)
	}
	slog.Info("starting",
		"auth_mode", cfg.AuthMode,
		"auth_required", cfg.AuthRequired,
		"allow_send", cfg.AllowSend,
		"broadcast_content_enabled", cfg.BroadcastContentEnabled,
		"telegram_test_dc", cfg.TGTestDC,
		"mcp_path", cfg.MCPPath,
		"addr", cfg.Addr,
		"allowed_origins", cfg.AllowedOrigins,
		"telegram_configured", cfg.TGAPIID != 0 && cfg.TGAPIHash != "",
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Product-update feed (issue-683): loaded exactly once, for the process
	// lifetime. A load failure or a non-release build version never blocks
	// boot -- it is only ever consulted by the broadcasts page's
	// "Prepare from digest" action and the /docs/product-updates page, both
	// wired further down.
	productUpdates := loadProductUpdateFeed(cfg.ProductUpdateFeedDir, version)

	rawDB, err := db.OpenWithRetry(ctx, cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns,
		dbConnectRetryInterval, dbConnectRetryTimeout)
	if err != nil {
		slog.Error("db open", "err", err)
		os.Exit(1)
	}
	defer rawDB.Close()
	if err := db.Migrate(ctx, rawDB, cfg.SessionTTLExemptTGIDs...); err != nil {
		slog.Error("db migrate", "err", err)
		os.Exit(1)
	}
	cryp, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		slog.Error("crypto init", "err", err)
		os.Exit(1)
	}
	if !cryp.Enabled() {
		slog.Warn("ENCRYPTION_KEY not set — session bytes stored UNENCRYPTED (acceptable only for local-dev)")
	}
	// Construct the metrics registry early so all subsystems can be wired
	// before any goroutine or handler is started.
	m := metrics.New()
	// PA tracing is off unless PA_TRACING_ENABLED and an OTLP endpoint are
	// both set. The provider is PA-scoped and never installed globally.
	traceProv := telemetry.Setup(ctx, telemetry.Config{
		Enabled: cfg.PATracingEnabled, Endpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		ServiceName: "mctl-telegram", Dropped: m,
	})
	var paTracer trace.Tracer
	if traceProv.Enabled() {
		paTracer = traceProv.Tracer()
	}

	store := db.NewStore(rawDB, cryp).WithMetrics(m).
		WithAbsoluteTTLExempt(cfg.SessionTTLExemptTGIDs)
	// Connect first-call funnel (issue #960): the OAuth token endpoint
	// records each authorization_code grant, the MCP server closes it on the
	// client's first successful call, and Run classifies the rest. Created
	// this early so its process-start boundary predates any request.
	funnel := connectfunnel.New(store, m)
	// Before any client exists: a pool pointed at the wrong Telegram DCs
	// would revoke every stored session it touched (issue #854).
	if err := store.EnsureDCMode(ctx, db.DCModeFor(cfg.TGTestDC)); err != nil {
		slog.Error("telegram dc mode", "err", err)
		os.Exit(1)
	}
	// Runs after Migrate on purpose. Migrate owns the re-arm direction — an
	// identity dropped from the list is no longer excluded from its backfill,
	// so it gets its deadline back — while this clears the deadline for rows
	// that are newly exempt. Only ever widening a lifetime here, so unlike the
	// backfill it cannot expose an already-past deadline to another replica.
	if cleared, err := store.ReconcileTTLExemptions(ctx); err != nil {
		slog.Error("reconcile session ttl exemptions", "err", err)
		os.Exit(1)
	} else if cleared > 0 {
		slog.Info("session ttl exemptions applied",
			"rows_cleared", cleared, "identities", len(cfg.SessionTTLExemptTGIDs))
	}
	// Claim-time turn coalescing (#760 slice 2); off unless AGENT_TURN_QUIET > 0.
	if cfg.AgentTurnQuiet > 0 {
		store.WithTurnCoalescing(&turn.Config{
			QuietMS:   cfg.AgentTurnQuiet.Milliseconds(),
			MaxWaitMS: cfg.AgentTurnMaxWait.Milliseconds(),
			MaxMsgs:   cfg.AgentTurnMaxMsgs,
			MaxBytes:  cfg.AgentTurnMaxBytes,
		})
	}
	// Inbound events for Claude Remote (mctlhq/.github#87): an outbox row is
	// committed with every published incoming event and relayed to Valkey
	// Streams after commit. Wired before the listener starts so no ingest can
	// run without it. Disabled when EVENTS_VALKEY_URL is empty.
	if cfg.EventsValkeyURL != "" {
		valkey, err := events.NewClient(cfg.EventsValkeyURL, cfg.EventsValkeyPassword, 5*time.Second)
		if err != nil {
			slog.Error("events valkey config", "err", err)
			os.Exit(1)
		}
		relay := events.NewRelay(store, valkey, m)
		store.WithEventOutbox(events.OutboxBuilder(cfg.EventsStream)).WithEventOutboxNotify(relay.Notify).
			WithOperatorRouting(cfg.EventsOperatorRouting)
		go relay.Run(ctx)
		slog.Info("event outbox enabled", "stream", cfg.EventsStream)
	}
	agentQueue := queue.New(store, cfg.ReplicaID, m)
	agentListener := listener.New(store, agentQueue, nil, m)
	limiter := audit.NewRateLimiter(cfg.RateLimitPerUser).WithMetrics(m)
	peerCache := telegram.NewPeerCache()
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				peerCache.Sweep()
			}
		}
	}()

	// api_id-wide MTProto rate limiter. One instance shared by the pool and the
	// interactive login client (via oauth.WithLoginConfig) so all sessions —
	// across every user account — throttle against one TG_API_ID budget. This
	// caps the aggregate that could otherwise get the shared app credentials
	// flood-banned. nil (TG_API_RATE_PER_SEC<=0) leaves throughput unchanged.
	var globalTGLimiter gotdtelegram.Middleware
	if cfg.TGAPIRatePerSec > 0 {
		burst := cfg.TGAPIRateBurst
		if burst <= 0 {
			burst = int(math.Ceil(cfg.TGAPIRatePerSec))
		}
		if burst < 1 {
			burst = 1
		}
		globalTGLimiter = ratelimit.New(rate.Limit(cfg.TGAPIRatePerSec), burst)
		slog.Info("api_id-wide MTProto rate limit configured",
			"rate_per_sec", cfg.TGAPIRatePerSec, "burst", burst)
	}

	pool := telegram.NewClientPool(cfg.TGAPIID, cfg.TGAPIHash, cfg.IdleClientTimeout, store).
		WithMaxSessions(cfg.TelegramMaxSessions).
		WithGlobalMiddleware(globalTGLimiter).
		WithTestDC(cfg.TGTestDC).
		WithPeerFloodHook(func(userID int64) { limiter.HoldWrites(userID, audit.PeerFloodHold) }).
		WithMetrics(m).
		WithAgentRuntime(agentListener)
	defer pool.Shutdown()
	// A disconnect or account delete erases the sealed session; this ends its
	// authorization at Telegram too, so the device does not stay listed there.
	store.WithSessionEnded(telegram.SessionEndedLogOut(cfg.TGAPIID, cfg.TGAPIHash,
		telegram.LoginConfig{GlobalMiddleware: globalTGLimiter, TestDC: cfg.TGTestDC}, m.CountLoginLogOut))

	// Communication-agent control plane: the executor sends approved replies
	// (crash-safely — see internal/agent/executor's package doc), the
	// notifier delivers summaries/approval requests to Saved Messages, and
	// the router turns the owner's /mctl commands into calls on both. Built
	// here (not above, alongside agentListener) because all three need
	// `pool` to actually reach Telegram — hence agentListener.Router is
	// assigned after construction rather than passed into listener.New.
	// This MUST happen before go listener.RunSupervisor below: the
	// supervisor goroutine reads agentListener.Router the moment an update
	// dispatches, so assigning it after the goroutine starts is a data race
	// (and a window where an early Saved Messages command silently no-ops
	// against a nil router).
	// Read at call time by both the executor and the notifier — never a
	// snapshot — so a redeploy that flips AGENT_KILL_SWITCH takes effect on
	// the very next send/delivery attempt of an already-running process, not
	// just newly-started ones.
	agentGlobalKill := func() bool { return cfg.AgentKillSwitch }
	agentExecutor := executor.New(store, &poolSender{pool: pool, store: store, peerCache: peerCache}, agentGlobalKill, m)
	agentExecutor.CrashAfterReserve = cfg.AgentTestCrashAfterReserve
	if cfg.AgentTestCrashAfterReserve {
		slog.Warn("communication agent TEST-ONLY crash-after-reserve fault injection is ENABLED — every send on this pod will hard-exit before reaching Telegram; must only be set for a deliberate drill window")
	}
	demoReviewerTGID := int64(0)
	if cfg.DemoReviewerEnabled {
		demoReviewerTGID = cfg.DemoReviewerTGID
	}
	executorGate := &agentSendGate{
		store:                  store,
		allowSend:              cfg.AllowSend,
		demoReviewerTGID:       demoReviewerTGID,
		adminTelegramIDs:       telegramIDSet(cfg.TGLoginAdmins),
		clientTelegramIDs:      telegramIDSet(cfg.TGLoginClients),
		lookupAdminTelegramIDs: telegramIDSet(cfg.TGLoginLookupAdmins),
		autoApproveClients:     cfg.AutoApproveClients,
		limiter:                limiter,
	}
	agentExecutor.SendGate = executorGate.Allow
	// A Codex finding on #307 caught that Approve() had no TTL check of its
	// own: the bulk ExpireStaleAgentActions sweeper runs on its own
	// minute-scale interval, so an owner could still approve a code already
	// past AGENT_APPROVAL_TTL if the sweeper simply hadn't reached it yet.
	agentExecutor.ApprovalTTL = cfg.AgentApprovalTTL
	agentNotifier := control.NewNotifier(store, &poolSelfSender{pool: pool})
	agentNotifier.GlobalKill = agentGlobalKill
	// Wire the notification retry horizon to the SAME configured approval
	// TTL the executor/sweeper use (cfg.AgentApprovalTTL), not the
	// constructor's own 24h default — a Codex finding on #307 caught that
	// with AGENT_APPROVAL_TTL configured above 24h, an approval notification
	// could be retired as permanently failed while its linked action was
	// still genuinely approvable, so the owner would never receive a code
	// that was still live.
	if cfg.AgentApprovalTTL > 0 {
		agentNotifier.MaxPendingAge = cfg.AgentApprovalTTL
	}
	agentRouter := control.NewRouter(store, agentExecutor, agentNotifier)
	agentListener.Router = agentRouter

	// Work-context surface adapter (issue-443): off by default, like every
	// other agent-adjacent surface. With the flag off, no workctx.Client is
	// constructed, no outbound HTTP is ever possible, and agentRouter.Work
	// stays nil — HandleSavedText's CmdWork/CmdLink branch falls through to
	// the pre-#443 unknown-command reply, so this is a genuine no-op, not
	// just an unused client. Config.Load already refused to start if the
	// flag is on with an empty token or tenant, so both are guaranteed
	// non-empty here.
	if cfg.WorkContextEnabled {
		workClient := workctx.NewClient(cfg.MCTLAPIBaseURL, cfg.MCTLSurfaceTelegramToken, cfg.WorkItemTenant, nil)
		workClient.Metrics = m
		agentRouter.Work = &control.WorkHandler{Store: store, Client: workClient, Notifier: agentNotifier, Metrics: m}

		// Human-input (agent clarification) Telegram adapter (issue-571):
		// off by default and only possible on top of the work-context relay
		// client (Config.Load refuses HUMAN_INPUT_ENABLED without it). With
		// the flag off, no handler or poller is constructed, agentRouter.Input
		// stays nil and /mctl input is an unknown command.
		humanInputHandler, humanInputPoller := humaninput.New(cfg.HumanInputEnabled, humaninput.Deps{
			Store: store, API: workClient, Replier: agentNotifier, Metrics: m, GlobalKill: agentGlobalKill,
		})
		if humanInputPoller != nil {
			agentNotifier.Metrics = m
			agentRouter.Input = humanInputHandler
			agentRouter.Work.OnRelaySuccess = func(ctx context.Context, userID, tgID int64) {
				if err := store.UpsertHumanInputActor(ctx, userID, tgID); err != nil {
					slog.Warn("human input actor enroll failed", "user_id", userID, "err", err)
				}
			}
			if n, err := store.BackfillHumanInputActorsFromBindings(ctx); err != nil {
				slog.Warn("human input actor backfill failed", "err", err)
			} else if n > 0 {
				slog.Info("human input actors backfilled from work bindings", "count", n)
			}
			go humanInputPoller.Run(ctx, cfg.HumanInputPollInterval)
		}
	}
	slog.Info("work context adapter", "enabled", cfg.WorkContextEnabled, "mctl_api_base_url", cfg.MCTLAPIBaseURL)
	slog.Info("human input adapter", "enabled", cfg.HumanInputEnabled && cfg.WorkContextEnabled, "poll_interval", cfg.HumanInputPollInterval.String())

	// Runtime profile reads are always tenant-scoped and DB-backed. Missing
	// documents are allowed (the worker endpoint returns 404 and the
	// restricted-field check has nothing to enforce), while malformed or
	// undecryptable stored documents fail closed before a send.
	agentProfileProvider := profile.NewTenantProvider(store)
	agentExecutor.Profile = agentProfileProvider

	// AGENT_PROFILE_PATH is a backwards-compatible one-time import only. It
	// populates the configured account's encrypted DB document if missing and
	// never overwrites an admin-managed profile. The mounted file is no longer
	// a process-wide runtime source of truth.
	if path := cfg.AgentProfilePath; path != "" {
		legacyProvider, err := profile.Load(path)
		if err != nil {
			slog.Error("agent profile load failed; refusing to start", "path", path, "err", err)
			os.Exit(1)
		}
		userID, err := store.UserIDByTelegramID(ctx, cfg.AgentProfileOwnerTGID)
		if err != nil {
			slog.Error("legacy agent profile owner resolution failed; refusing to start",
				"path", path, "telegram_id", cfg.AgentProfileOwnerTGID, "err", err)
			os.Exit(1)
		}
		if err := store.EnsureAgentProfile(ctx, userID); err != nil {
			slog.Error("legacy agent profile row initialization failed; refusing to start",
				"path", path, "user_id", userID, "err", err)
			os.Exit(1)
		}
		document, err := legacyProvider.CanonicalJSON()
		if err != nil {
			slog.Error("legacy agent profile serialization failed; refusing to start", "path", path, "err", err)
			os.Exit(1)
		}
		imported, err := store.SetAgentOwnerProfileIfMissing(ctx, userID, document)
		if err != nil {
			slog.Error("legacy agent profile import failed; refusing to start", "path", path, "user_id", userID, "err", err)
			os.Exit(1)
		}
		slog.Info("legacy agent owner profile migration checked",
			"path", path, "user_id", userID, "imported", imported)
	}

	go listener.RunSupervisor(ctx, agentListener, pool, listener.StoreResolver{Store: store}, 15*time.Second)

	// Set the pool-capacity gauge. -1 when uncapped so a Prometheus expression
	// pool_size / pool_capacity correctly indicates "no cap" (-1) vs a real value.
	if cfg.TelegramMaxSessions > 0 {
		m.TelegramPoolCapacity.Set(float64(cfg.TelegramMaxSessions))
		slog.Info("session pool cap configured", "max_sessions", cfg.TelegramMaxSessions)
	} else {
		m.TelegramPoolCapacity.Set(-1)
	}

	// Set the replica-identity info gauge and emit a structured startup log.
	// replica_id is sourced from REPLICA_ID env var, falling back to POD_NAME,
	// then to "unknown". In Kubernetes, wire POD_NAME via the downward API:
	//   env:
	//     - name: POD_NAME
	//       valueFrom:
	//         fieldRef:
	//           fieldPath: metadata.name
	m.TelegramReplicaID.WithLabelValues(cfg.ReplicaID).Set(1)
	slog.Info("replica identity", "replica_id", cfg.ReplicaID)

	// Periodic background job that revokes sessions whose idle (30d) or
	// absolute (90d) TTL has elapsed. CheckSessionValid on every Borrow
	// is the authoritative gate; this sweeper just bounds how long an
	// abandoned row sits as a live record before being marked.
	go sweeper.Sessions(ctx, store)
	// Audit-log retention: trims rows older than AUDIT_RETENTION_DAYS
	// (default 90). AUDIT_RETENTION_DAYS=0 keeps rows forever.
	go sweeper.AuditLog(ctx, store, time.Duration(cfg.AuditRetentionDays)*24*time.Hour)
	// OAuth refresh-token cleanup: deletes rows past their absolute expiry so
	// the table stays bounded. LookupRefreshToken is the authoritative gate.
	go sweeper.RefreshTokens(ctx, store)
	// Fork eval runs (P4.3 S2): expires runs left open past their TTL. Runs
	// whether or not ASSISTANT_FORK_EVAL_ENABLED is on.
	go sweeper.ForkEvals(ctx, store)
	// Connect audience counters: deletes months past the 25-month window.
	go sweeper.ConnectAudience(ctx, store)
	// Connect first-call reconciler: classifies grants whose window is over
	// and deletes classified rows after connectfunnel.Retention.
	go funnel.Run(ctx)
	// Communication-agent message retention: deletes stored incoming_events /
	// conversation_messages older than AGENT_RETENTION_DAYS (default 30).
	// Privacy control, not just hygiene — these rows carry third-party
	// message content. AGENT_RETENTION_DAYS=0 keeps rows forever.
	go sweeper.AgentRetention(ctx, store, time.Duration(cfg.AgentRetentionDays)*24*time.Hour)
	// Job leads: deletes leads not updated for AGENT_LEAD_RETENTION_DAYS
	// (default 90) and encrypts rows written before leads were sealed.
	go sweeper.JobLeads(ctx, store, time.Duration(cfg.AgentLeadRetentionDays)*24*time.Hour)
	// Communication-agent queue maintenance: requeues jobs whose claim
	// outlived AGENT_JOB_VISIBILITY (worker crash recovery) and expires
	// pending approvals past AGENT_APPROVAL_TTL. No-op on empty tables.
	go sweeper.AgentJobs(ctx, agentQueue, cfg.AgentJobVisibility, cfg.AgentApprovalTTL, cfg.AgentUnclaimedRouteAfter)
	// Communication-agent executor: retries sends stuck in `executing` past
	// their grace window (crash recovery) and sends guarded-mode actions
	// that landed as `approved` with no owner to type /mctl approve.
	go sweeper.AgentExecutor(ctx, agentExecutor)
	// Communication-agent notifier: delivers pending owner_notifications
	// (summaries, approval requests) to Saved Messages.
	go sweeper.AgentNotifier(ctx, agentNotifier)
	// Personal Assistant principal lock rows (#1318): swept whether or not
	// PA_ENABLED is on, since an account deletion can leave one behind as
	// its fence. The only sweep of that table; the PA state sweep leaves it
	// alone.
	paserver.StartLockSweep(ctx, store)
	// Personal Assistant state (issue #1313) starts after buildPA below, so
	// the linking sweep can be given the linking flow it sweeps.
	// PA webhook monitor (T4): reads getWebhookInfo every 5 minutes and
	// exports what it saw; also only when PA_ENABLED is true.
	if _, err := paserver.StartWebhookMonitor(ctx, cfg, m, ""); err != nil {
		slog.Error("pa webhook monitor", "err", err)
		os.Exit(1)
	}
	// Active session gauge sampler: refreshes mctl_sessions_active every minute.
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n, err := store.CountActiveSessions(ctx)
				if err != nil {
					// Log so a persistent DB failure leaves a trail —
					// otherwise the gauge silently goes stale.
					slog.Warn("active-session gauge sample failed", "err", err)
					continue
				}
				m.SessionsActiveGauge.Set(float64(n))
			}
		}
	}()
	// Public usage numbers for the landing page and GET /api/stats:
	// recounted from the database on a timer, served from memory. The
	// canary accounts are excluded the same way the SLI rules drop
	// traffic="canary".
	statsCache := &web.StatsCache{}
	canaryIDs := make([]int64, 0, len(cfg.CanaryTelegramIDs))
	for id := range cfg.CanaryTelegramIDs {
		canaryIDs = append(canaryIDs, id)
	}
	web.StartStatsSampler(ctx, store, statsCache, canaryIDs, cfg.PublicStatsRefresh)
	landingOptions := []web.LandingOption{web.WithStats(statsCache)}
	if cfg.AgentsPodiumPartnerURL != "" {
		landingOptions = append(landingOptions, web.WithPartnerLink(cfg.AgentsPodiumPartnerURL))
	}

	mux := chi.NewRouter()
	mux.Use(middleware.RequestID)
	mux.Use(middleware.RealIP)
	// Uptime monitors probe with HEAD; chi answers 405 for it unless GET
	// routes are also served as HEAD, so a healthy site read as down.
	mux.Use(middleware.GetHead)
	// HTTPMiddleware is placed before Recoverer so that panics recovered as
	// HTTP 500 by Recoverer are still captured in mctl_http_requests_total.
	// Recoverer writes the 500 status, which the metrics responseWriter wrapper
	// sees because it sits on the outside of the Recoverer layer.
	mux.Use(m.HTTPMiddleware())
	mux.Use(middleware.Recoverer)
	mux.Use(middleware.Timeout(60 * time.Second))
	mux.Use(web.SecurityHeaders(cfg.PublicBaseURL))
	// Authorization server URL — for the Telegram-native local-jwt path
	// (default), this is the same as PublicBaseURL: mctl-telegram is its own
	// issuer. The legacy shared-hmac-legacy path keeps pointing at
	// api.mctl.ai.
	authServer := selectAuthServer(cfg)
	// /telegram/connect/manage is only mounted below in local-jwt mode; every
	// chrome-rendered page needs to know this up front so it can hide the
	// "manage" nav/footer link rather than link to a 404 in shared-hmac mode.
	showManage := strings.EqualFold(cfg.AuthMode, "local-jwt")
	resourceMeta := auth.ResourceMetadata{BaseURL: cfg.PublicBaseURL, MCPPath: cfg.MCPPath}

	mux.Get("/healthz", healthz)
	mux.Get("/readyz", healthz)
	mux.Get("/metrics", metricsHandler(m, cfg.MetricsAllowCIDR))
	prmHandler := protectedResource(cfg, authServer)
	mux.Get("/.well-known/oauth-protected-resource", prmHandler)
	mux.Get("/.well-known/oauth-protected-resource"+cfg.MCPPath, prmHandler)
	mux.Get("/.well-known/openai-apps-challenge", web.OpenAIAppsChallenge())
	mux.Get("/robots.txt", web.RobotsTxt(cfg.PublicBaseURL))
	mux.Get("/favicon.svg", web.Favicon())
	mux.Get("/favicon.ico", web.FaviconICO())
	mux.Get("/apple-touch-icon.png", web.AppleTouchIcon())
	mux.Get("/og.png", web.OGImage())
	// Content-hashed same-origin scripts for the chrome pages (CSP script-src
	// has no 'unsafe-inline'); see ui.AssetHandler.
	mux.Handle(ui.AssetPrefix+"*", ui.AssetHandler())
	// Deployment-wide usage counts, no auth: the body holds four aggregate
	// numbers and nothing per user. Served from the sampler's cache, so a
	// burst of requests never reaches the database.
	mux.Get("/api/stats", web.StatsJSON(statsCache))
	// The public content pages, "/" included, and sitemap.xml are mounted
	// together from one route table by web.MountPublic, below the MCP mount
	// (the root handler wraps MCP). /demo/walkthrough.mp4 is an asset.
	mux.Get("/demo/walkthrough.mp4", web.DemoWalkthrough())
	docsBotAccess, _ := botAccessEnabled(cfg)

	// Shared across every localjwt.Provider this process constructs (plain
	// MCP, bridge, agent) so a worker token revoked via revoke_worker_token
	// is rejected everywhere it could otherwise still authenticate, not just
	// at /mcp. Cheap to share: the cache is read-mostly and its own mutex
	// already makes it safe for concurrent use across providers.
	//
	// Hoisted above the local-jwt block below (selectProvider depends only on
	// cfg, store and this cache) so `provider` exists in time to be passed as
	// web.ConnectConfig.Identifier when constructing the connect server.
	workerTokenRevocationCache, err := startWorkerTokenRevocation(ctx, store, cfg.WorkerTokenRevocationCacheTTL, m, nil)
	if err != nil {
		slog.Error("worker token revocation cache", "err", err)
		os.Exit(1)
	}

	provider, err := selectProvider(cfg, store, workerTokenRevocationCache)
	if err != nil {
		// Mode-agnostic headline: since the hoist above, this also reports a
		// missing signing key or issuer for local-jwt, not only a bad
		// AUTH_MODE, so it must not blame AUTH_MODE for every failure.
		slog.Error("auth provider init failed; refusing to start", "auth_mode", cfg.AuthMode, "err", err)
		os.Exit(1)
	}

	// Wire the OAuth issuer when we're running in local-jwt mode. This adds
	// /oauth/authorize, /oauth/telegram/callback, /oauth/token,
	// /oauth/revoke, /oauth/register, and
	// /.well-known/oauth-authorization-server. The shared-hmac-legacy path
	// leaves these unmounted — Claude.ai then talks to api.mctl.ai as before.
	if strings.EqualFold(cfg.AuthMode, "local-jwt") {
		oauthSrv, err := registerOAuth(ctx, cfg, store, mux, m)
		if err != nil {
			slog.Error("oauth init failed; refusing to start", "err", err)
			os.Exit(1)
		}
		oauthSrv.WithConnectFunnel(funnel)
		// Share the api_id-wide limiter with the interactive login client so a
		// first-time connect (auth.sendCode) — the most flood-sensitive call on
		// the shared TG_API_ID — throttles against the same budget as the pool.
		oauthSrv.WithLoginConfig(telegram.LoginConfig{GlobalMiddleware: globalTGLimiter, TestDC: cfg.TGTestDC})
		// A sign-in supersedes the user's row and logs its key out (#913):
		// stop the pooled client still running on it first.
		oauthSrv.WithPooledClientEvictor(func(uid int64) { pool.Close(uid) })
		// Browser-based Telegram account onboarding. Only meaningful when the
		// OAuth issuer is active (local-jwt mode); returns 404 otherwise.
		// Identifier is the same provider /mcp and friends authenticate
		// against, so HandleConnectDone can recognise an already-connected
		// browser (mctl_connect_token cookie) on a reused/expired state and
		// redirect to /telegram/connect/manage instead of showing the
		// "link already used" page.
		botAccessOn, _ := botAccessEnabled(cfg)
		connectSrv := web.NewConnectServer(web.ConnectConfig{
			Issuer:               strings.TrimRight(cfg.PublicBaseURL, "/"),
			OAuthServer:          oauthSrv,
			CodeTTL:              cfg.OAUTHCodeTTL,
			ClaudeAIConnectorURL: "https://claude.ai/settings/integrations",
			ClientID:             oauth.ConnectClientID,
			MCPPath:              cfg.MCPPath,
			MaxSessions:          500,
			Identifier:           provider,
			LoginBotUsername:     cfg.TelegramLoginBotUsername,
			BotAccessRequested:   botAccessOn,
			Metrics:              m,
		})
		mux.Get("/telegram/connect", connectSrv.HandleConnect)
		mux.Get("/telegram/connect/done", connectSrv.HandleConnectDone)
	}

	// Broadcast service (issue-439), shared by the MCP operator tools and the
	// web approval page below. Disabled when BROADCAST_OPERATORS is empty.
	broadcastSvc := newBroadcastService(store, cfg)

	// The assistant catalog and install service (#1020-#1022), behind the
	// MCP tools, the admin install route, /assistants and the manage page's
	// assistant section. Only with AGENT_ENABLED, like the agent itself.
	var (
		catalog      *assistant.Catalog
		registry     *assistantregistry.Client
		assistantSvc *assistantinstall.Service
	)
	if cfg.AgentEnabled {
		// The catalog is compiled in and covered by tests, so a load
		// failure is a broken build: refuse to start rather than run jobs
		// without their assistant's instructions.
		catalog, err = assistant.LoadCatalog(mctltelegram.Catalog)
		if err != nil {
			slog.Error("agent: assistant catalog failed to load", "err", err)
			os.Exit(1)
		}
		// The assistant registry (#1020): off by default. With it on,
		// installs fetch from mctl-api and store a snapshot, a refresh keeps
		// pinned lifecycles current, and claims stop for a disabled or
		// unknown one. Claims never call the registry.
		if cfg.AssistantRegistryEnabled {
			registry = assistantregistry.NewClient(cfg.MCTLAPIBaseURL, cfg.MCTLSurfaceTelegramToken, nil)
			refresher := &assistantregistry.Refresher{Store: store, Client: registry}
			go refresher.Run(ctx, assistantregistry.RefreshInterval)
		}
		slog.Info("assistant registry", "enabled", cfg.AssistantRegistryEnabled, "mctl_api_base_url", cfg.MCTLAPIBaseURL)
		assistantSvc = assistantinstall.New(store, catalog, registry)
		assistantSvc.ForksEnabled = cfg.AssistantForksEnabled
		assistantSvc.Managed = assistantinstall.ManagedRuntime{Enabled: cfg.ManagedRuntimeEnabled, MaxAccounts: cfg.ManagedRuntimeMaxAccounts}
		slog.Info("managed runtime", "enabled", cfg.ManagedRuntimeEnabled, "max_accounts", cfg.ManagedRuntimeMaxAccounts)
		slog.Info("assistant forks", "enabled", cfg.AssistantForksEnabled, "eval_enabled", cfg.AssistantForkEvalEnabled)
		// The public catalog page (the same entries as list_assistants) is
		// mounted by web.MountPublic, which mounts it while assistantSvc is set.
		ui.SetAssistantsMounted(true)
	}

	// Session management dashboard — only mounted in local-jwt mode alongside
	// the self-connect wizard. Requires auth so only the session owner can
	// manage their own session.
	if strings.EqualFold(cfg.AuthMode, "local-jwt") {
		manageSrv := web.NewManageServer(store, pool, strings.TrimRight(cfg.PublicBaseURL, "/"), cfg.TelegramLoginBotUsername, oauth.ConnectClientID).WithCanaryGuard(cfg.CanaryTelegramIDs).WithAssistants(assistantSvc).WithAccessTokenTTL(cfg.OAUTHAccessTokenTTL).WithDialogLister(manageDialogLister(pool, peerCache))
		// Browser navigations get an HTML sign-in page; API clients keep JSON 401.
		// Auth is still required — only the unauthenticated presentation changes.
		manageAuth := auth.MiddlewareWithHTML(provider, true, m, resourceMeta, manageSrv.WriteUnauthorized)
		mux.With(manageAuth).Get("/telegram/connect/manage", manageSrv.HandleManage)
		mux.With(manageAuth).Post("/telegram/connect/manage/disconnect", manageSrv.HandleDisconnect)
		mux.With(manageAuth).Post("/telegram/connect/manage/toggle-send", manageSrv.HandleToggleSend)
		mux.With(manageAuth).Post("/telegram/connect/manage/revoke-client", manageSrv.HandleRevokeClient)
		mux.With(manageAuth).Get("/telegram/connect/manage/hidden-chats", manageSrv.HandleHiddenChats)
		mux.With(manageAuth).Post("/telegram/connect/manage/hide-chat", manageSrv.HandleHideChat)
		mux.With(manageAuth).Post("/telegram/connect/manage/show-chat", manageSrv.HandleShowChat)
		mux.With(manageAuth).Post("/telegram/connect/manage/notifications", manageSrv.HandleSetNotifications)
		if assistantSvc != nil {
			mux.With(manageAuth).Post("/telegram/connect/manage/assistant/install", manageSrv.HandleAssistantInstall)
			mux.With(manageAuth).Post("/telegram/connect/manage/assistant/update", manageSrv.HandleAssistantUpdate)
		}
		// Broadcast approval (issue-439). Under /telegram/connect so the
		// connect-session cookie reaches it; the handler itself requires a
		// token issued to the self-connect client, so an MCP token can
		// never approve. See internal/web/broadcasts.go.
		broadcastWeb := web.NewBroadcastServer(store, broadcastSvc, cfg.PublicBaseURL, oauth.ConnectClientID, productUpdates.DigestSource())
		mux.With(manageAuth).Get("/telegram/connect/broadcasts", broadcastWeb.HandleList)
		mux.With(manageAuth).Post("/telegram/connect/broadcasts/approve", broadcastWeb.HandleApprove)
		mux.With(manageAuth).Post("/telegram/connect/broadcasts/cancel", broadcastWeb.HandleCancel)
		// "Prepare from digest" (issue-683 task 6'): freezes the next digest
		// for a category and prepares its campaign from the reviewed feed
		// text. Same guard chain as approve/cancel above -- no new MCP tool.
		mux.With(manageAuth).Post("/telegram/connect/broadcasts/prepare-digest", broadcastWeb.HandlePrepareDigest)
	}

	// Account endpoints — self-service disconnect/delete + status.
	// Mounted behind the same auth middleware as MCP so anon traffic gets 401.
	accountMux := chi.NewRouter()
	accountHandlers := web.NewAccountHandlers(store, pool)
	accountHandlers.Canary = cfg.CanaryTelegramIDs
	accountHandlers.Register(accountMux)
	mux.Mount("/api/account", auth.Middleware(provider, true, m, resourceMeta)(accountMux))

	mcpSrv := mcpapp.New(store, pool, cfg.AllowSend).WithVersion(version).WithLimiter(limiter).WithMetrics(m).WithPeerCache(peerCache).WithToolFilter(cfg.ToolFilter).WithAppsEnabled(cfg.AppsEnabled).WithAppsWorkspaceOnly(cfg.AppsWorkspaceOnly).WithAppsPilot(cfg.AppsPilot).WithBroadcastContent(cfg.BroadcastContentEnabled).WithConnectFunnel(funnel).WithCanaryGuard(cfg.CanaryTelegramIDs)
	// Broadcast operator tools (issue-439): prepare/list/get/cancel over MCP.
	// Approval lives only on the web page registered with the manage routes.
	mcpSrv.WithBroadcast(broadcastSvc, strings.TrimRight(cfg.PublicBaseURL, "/")+"/telegram/connect/broadcasts")
	// The manage page is mounted only in local-jwt mode (above); the send
	// hint points at it only when it exists.
	if showManage {
		mcpSrv.WithManageURL(strings.TrimRight(cfg.PublicBaseURL, "/") + "/telegram/connect/manage")
	}
	mcpSrv.MediaDownloadMaxBytes = cfg.MediaDownloadMaxBytes
	mcpSrv.MediaUploadMaxBytes = cfg.MediaUploadMaxBytes
	// issue #705: bound media response memory — the aggregate bulk-fetch raw
	// byte cap, the inline-text base64 threshold, and the concurrent-media
	// admission gate. Call order relative to WithMetrics (above) no longer
	// matters: WithMetrics back-fills the gate's in-flight gauge if the gate
	// was installed first, and WithMediaConcurrency wires it directly if
	// metrics came first — see both doc comments in internal/mcp/server.go.
	mcpapp.BulkMediaByteCap = cfg.BulkMediaByteCap
	mcpSrv.MediaTextInlineCapBytes = cfg.MediaTextInlineCapBytes
	mcpSrv = mcpSrv.WithMediaConcurrency(cfg.MediaMaxConcurrent)
	// Off by default; see internal/config.Config.AppsEnabled and
	// docs/reports/mcp-apps-spike.md. Logged at startup like AGENT_ENABLED so
	// the resolved value is visible in the deployment logs, not just in env.
	slog.Info("mcp apps prototype surface", "enabled", cfg.AppsEnabled)
	// Refuse the reviewer/demo account's writes, except send_message and
	// send_reply to a DEMO_REVIEWER_WRITE_PEERS test chat. Only armed when
	// reviewer mode is enabled, so a leftover DEMO_REVIEWER_TG_ID cannot
	// silently gag a real account once the review feature is turned off.
	if cfg.DemoReviewerEnabled {
		mcpSrv = mcpSrv.WithDemoReviewer(cfg.DemoReviewerTGID, cfg.DemoReviewerWritePeers)
	}

	// Bridge token endpoint: authenticated users exchange their MCP JWT for
	// a short-lived bridge JWT (aud=bridge, 1h TTL) that the local daemon
	// uses to register its websocket connection at GET /bridge.
	//
	// Issuer parity matters here: bridge token iss MUST match what
	// selectBridgeProvider configures as ExpectedIssuer, or every minted
	// token would be rejected at /bridge. selectBridgeIssuer maps the same
	// AUTH_MODE switch as selectBridgeProvider.
	if secret := cfg.OAUTHJWTSecret; secret != "" {
		mux.With(auth.Middleware(provider, true, m, resourceMeta)).Post("/api/bridge/token",
			bridge.NewBridgeTokenHandlerWithMetrics(provider, []byte(secret), selectBridgeIssuer(cfg), store, m))
	}

	// Read-only MCP worker token endpoint: an admin mints a bounded,
	// read-only-scoped bearer token (aud=mcp-worker-ro) for a headless MCP
	// worker such as the canary. Unlike the agent/bridge pair above, the
	// minted token is verified by the same plain MCP `provider` already
	// mounted at /mcp (see internal/workertoken.NewHandler's doc comment for
	// why no dedicated auth.Provider is needed) — it just carries a
	// restricted scope set and a bounded TTL, with per-tool requireScope
	// enforcement doing the rest. Reuses selectAgentIssuer since it already
	// computes "the issuer this deployment's locally-issued JWTs use" with no
	// dependency on the agent feature despite the name.
	//
	// Gated on OAUTH_JWT_SECRET like the two mints above AND on
	// workerTokenMintable: a mode whose provider cannot consult the
	// revocation denylist must not hand out a credential that can never be
	// taken back (issue #472).
	if secret := cfg.OAUTHJWTSecret; secret != "" {
		if workerTokenMintable(cfg) {
			// One Minter, two transports. The MCP tool and the HTTP endpoint
			// must issue identical credentials, so they share the policy
			// object rather than each constructing one; and the tool is
			// wired INSIDE this gate so a deployment that may not mint over
			// HTTP cannot mint through MCP either.
			if minter, err := workertoken.NewMinter([]byte(secret), selectAgentIssuer(cfg), cfg.OAUTHJWTAudience); err != nil {
				slog.Error("worker token minter not configured; mint_worker_token will refuse", "err", err)
			} else {
				mcpSrv = mcpSrv.WithWorkerTokenMinter(minter)
			}
			mux.With(auth.Middleware(provider, true, m, resourceMeta)).Post("/api/mcp/worker-token",
				workertoken.NewHandler([]byte(secret), selectAgentIssuer(cfg), cfg.OAUTHJWTAudience))
			// Self-renewal for an already-issued worker token. Same
			// middleware, no admin scope: the handler mints only for the
			// identity already proven by the presented token, so it grants a
			// headless worker the ability to outlive its own TTL without
			// granting it the ability to mint credentials for anyone else.
			// See workertoken.NewRenewHandler.
			mux.With(auth.Middleware(provider, true, m, resourceMeta)).Post("/api/mcp/worker-token/renew",
				workertoken.NewRenewHandler([]byte(secret), selectAgentIssuer(cfg), cfg.OAUTHJWTAudience))
		} else {
			slog.Warn("worker token endpoints not mounted: this AUTH_MODE cannot enforce worker-token revocation; use AUTH_MODE=local-jwt to mint worker tokens",
				"auth_mode", cfg.AuthMode)
		}
	}

	// Websocket bridge endpoint: Local Bridge daemons connect here.
	// Uses a separate provider that enforces aud=bridge so regular MCP
	// tokens cannot be used to hijack the bridge channel.
	hub := bridge.NewHub().
		WithMetrics(m).
		WithDeviceVerifier(store.IsActiveDeviceForUser)
	bridgeProvider := selectBridgeProvider(cfg, store, workerTokenRevocationCache)
	mux.Get("/bridge", bridge.NewBridgeHandlerWithMetrics(hub, bridgeProvider, store, ctx, m))

	// Communication-agent HTTP surface: off by default like every other
	// agent PR (AGENT_ENABLED). Two auth boundaries, same shape as the
	// bridge pair above: an admin-scoped mint endpoint under the regular MCP
	// provider, and the agent surface itself under a provider that only
	// accepts aud=agent tokens.
	if cfg.AgentEnabled {
		if secret := cfg.OAUTHJWTSecret; secret != "" {
			mux.With(auth.Middleware(provider, true, m, resourceMeta)).Post("/api/agent/token",
				agentapi.NewAgentTokenHandler([]byte(secret), selectAgentIssuer(cfg)))
		}
		// Admin-scoped agent_profiles management. Same provider/scope as the
		// token mint above — an agent worker's own aud=agent token must never
		// reach this route. Previously the only way to create or change this
		// row was a direct SQL insert; this is the managed opt-in path an
		// operator uses for enable/disable, test-account rotation, and future
		// production onboarding.
		mux.With(auth.Middleware(provider, true, m, resourceMeta)).Put("/api/admin/agent/profile",
			agentapi.NewAdminAgentProfileHandlerWithManaged(store,
				assistantinstall.ManagedRuntime{Enabled: cfg.ManagedRuntimeEnabled, MaxAccounts: cfg.ManagedRuntimeMaxAccounts}))
		mux.With(auth.Middleware(provider, true, m, resourceMeta)).Put("/api/admin/agent/install",
			agentapi.NewAdminAgentInstallHandler(store, catalog, registry))
		// The same install service behind the owner's own MCP tools
		// (list_assistants, install_assistant, update_install).
		mcpSrv.WithAssistants(assistantSvc)
		agentProvider := selectAgentProvider(cfg, store, workerTokenRevocationCache)
		if jobProvider := selectAgentJobProvider(cfg, store, workerTokenRevocationCache); jobProvider != nil {
			agentProvider = chainProvider{agentProvider, jobProvider}
		}
		agentSrv := agentapi.New(store, agentQueue, cfg.AgentJobVisibility, m)
		agentSrv.GlobalKill = cfg.AgentKillSwitch
		agentSrv.AllowLegacyJobCompletion = cfg.AgentAllowLegacyCompletion
		agentSrv.WithProfile(agentProfileProvider)
		agentSrv.WithCatalog(catalog)
		if cfg.AssistantRegistryEnabled {
			agentSrv.WithRegistryLifecycle()
		}
		if cfg.AssistantForksEnabled {
			agentSrv.WithForks()
		}
		if cfg.OAUTHJWTSecret != "" {
			jobSigner, err := localjwt.NewIssuer([]byte(cfg.OAUTHJWTSecret), strings.TrimRight(cfg.PublicBaseURL, "/"))
			if err != nil {
				slog.Error("agent: job token signer init failed; job tokens disabled", "err", err)
			} else {
				agentSrv.WithJobTokenSigner(jobSigner)
			}
		}
		// Managed runtime (ADR 0008): the pool credential is accepted on this
		// surface, and the pool claim branch exists, only while
		// MANAGED_RUNTIME_ENABLED is on.
		agentProvider = wireManagedPool(cfg, agentProvider, agentSrv, workerTokenRevocationCache)
		warnManagedJobsPaused(ctx, cfg, store)
		agentMux := chi.NewRouter()
		agentSrv.Register(agentMux)
		mux.Mount("/api/agent/v1", auth.Middleware(agentProvider, true, m, resourceMeta)(agentMux))
		slog.Info("communication agent HTTP surface enabled", "path", "/api/agent/v1", "kill_switch", cfg.AgentKillSwitch)
	}

	// Wire the hub into the MCP server so tool calls for local-mode users
	// are forwarded to their daemon instead of the hosted MTProto pool.
	mcpSrv = mcpSrv.WithHub(hub)
	// The revoke tool forces this forward before evicting a daemon, so the
	// reconnect that eviction provokes cannot pass on a pre-revocation
	// snapshot.
	mcpSrv = mcpSrv.WithRevocationCache(workerTokenRevocationCache)
	// DELETE /api/account ends the same live connections as the MCP delete.
	accountHandlers.Evictor = mcpSrv

	// Browser-GET to MCP_PATH is bounced to the landing page BEFORE auth
	// runs, so unauthenticated humans still see instructions instead of
	// a 401. MCP clients (Accept: application/json, text/event-stream)
	// fall through and hit the full auth+ratelimit+MCP chain.
	// MCPMiddleware: the one route that admits a profiled credential,
	// because internal/mcp enforces the profile on every tool. Every other
	// auth.Middleware route refuses it.
	mcpProvider, err := withK8sSA(cfg, store, provider)
	if err != nil {
		slog.Error("k8s service account auth init failed; refusing to start", "err", err)
		os.Exit(1)
	}
	mcpHandler := auth.MCPMiddleware(workspaceMCPProvider(cfg, mcpProvider), cfg.AuthRequired, m, resourceMeta)(
		limiter.Middleware()(mcpSrv.HTTPHandler()),
	)
	// OriginGuard runs before auth: a present browser Origin must be on the
	// allowlist (DNS-rebinding protection); no-Origin server-to-server clients
	// pass through. BrowserRedirect stays outermost so human GETs still land on
	// the instructions page.
	guarded := web.OriginGuard(mcpHandler, cfg.AllowedOrigins)
	mux.Mount(cfg.MCPPath, web.BrowserRedirect(guarded, "/"))
	// The bare origin is the most common connector misconfiguration: OAuth
	// still succeeds (discovery is served at the origin) and the client then
	// fails on its first call. Serve MCP at "/" too, with the same handler so
	// sessions carry across. Belt-and-braces alongside config.Load's own
	// MCP_PATH validation: a Config built directly must not be able to put
	// the MCP mount itself on "/".
	root := web.MountPublic(mux, web.PublicDeps{
		PublicBaseURL: cfg.PublicBaseURL,
		MCPPath:       cfg.MCPPath,
		AuthServer:    authServer,
		ShowManage:    showManage,
		Platform: web.PlatformFacts{
			AllowSend:          cfg.AllowSend,
			OpenSignup:         cfg.AutoApproveClients,
			CIMDAccept:         cfg.OAUTHCIMDAccept,
			CIMDAdvertise:      cfg.OAUTHCIMDAdvertise,
			RateLimitPerUser:   cfg.RateLimitPerUser,
			RegisterRatePerMin: cfg.OAUTHRegisterRatePerMin,
			PeerSendCap:        audit.PeerSendCap,
			PeerCleanupCap:     audit.PeerCleanupCap,
			PeerWindow:         audit.PeerWindow,
			AccessTokenTTL:     cfg.OAUTHAccessTokenTTL,
			RefreshTokenTTL:    cfg.OAUTHRefreshTokenTTL,
			MediaMaxBytes:      cfg.MediaDownloadMaxBytes,
			MediaUploadBytes:   cfg.MediaUploadMaxBytes,
			BulkMediaBytes:     cfg.BulkMediaByteCap,
		},
		DemoVideoURL:      cfg.DemoVideoURL,
		DocsBotAccess:     docsBotAccess,
		ProductUpdates:    productupdate.RenderDocs(productUpdates.Feed),
		ProductUpdatesErr: productUpdates.Err,
		Assistants:        assistantSvc,
		LandingOptions:    landingOptions,
		Root: func(landing http.Handler) http.Handler {
			return web.RootMCP(landing, guarded, m.CountRootMCPRequest)
		},
	})
	if strings.Trim(cfg.MCPPath, "/") != "" {
		mux.Post("/", root.ServeHTTP)
		mux.Delete("/", root.ServeHTTP)
	}

	// The bot-start bridge (issue-679) is the production path for a client's
	// /start: the login bot's webhook belongs to mctl-agent, which forwards
	// one normalised observation here. Mounted outside auth.Middleware and the
	// MCP surface, behind its own bearer token, and only when that token is
	// configured. Like every route, it must be registered before srv below
	// starts serving the router.
	// bridgeAuth was validated at the top of main; nil means not configured.
	mountBotStartBridge(mux, store, m, bridgeAuth)

	// Personal Assistant bot (issue #1313, wired by #1343): the webhook and
	// the run-loop routes, plus the outbox retry loop; with a PA server
	// enabled also the tools runtime (#1318 slice C2): account linking, its
	// bot commands and the connector dispatcher. Nothing is built unless
	// PA_ENABLED is explicitly true: with it off no PA route exists.
	// The connection manager is built whether or not this process runs the
	// PA loop: account deletion revokes provider tokens through it, and
	// after the PA moves to cmd/pa-server this server runs PA_ENABLED=false.
	paConns, err := paserver.BuildConnections(cfg, store)
	if err != nil {
		slog.Error("pa connections", "error", err)
		os.Exit(1)
	}
	paRT, err := paserver.BuildPAWithConnections(ctx, cfg, store, workerTokenRevocationCache, paConns, m, paTracer)
	if err != nil {
		slog.Error("pa runtime", "err", err)
		os.Exit(1)
	}
	// PA state: purge unmarked fragments, then the hourly retention sweep,
	// and the linking sweep when the linking flow runs (paRT.Links() is nil
	// otherwise). Nothing at all unless PA_ENABLED is true. It runs before
	// the server serves, so no update meets unmarked state.
	if _, err := paserver.StartState(ctx, cfg, store, paRT.Links()); err != nil {
		slog.Error("pa state", "err", err)
		os.Exit(1)
	}
	// Account deletion revokes the PA's provider tokens first when the
	// tools runtime holds any (#1389).
	paserver.WirePARevokers(paConns, accountHandlers, mcpSrv)
	paRT.Mount(mux)
	// The admin mint route of the claim-only pool credential, for the managed
	// pool and the PA worker. Outside the AGENT_ENABLED block: the PA does
	// not depend on it.
	wirePoolMint(cfg, mux, auth.Middleware(provider, true, m, resourceMeta))
	paRT.Start(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           canonicalMCPPath(cfg.MCPPath, serverRoutes(cfg, mux)),
		ReadHeaderTimeout: 10 * time.Second,
		// ConnContext stores the TCP peer address in the request context before
		// any middleware runs. metricsHandler reads socketPeerKey to enforce the
		// CIDR allowlist against the real socket address — not the r.RemoteAddr
		// value that middleware.RealIP rewrites from X-Forwarded-For headers.
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return netctx.WithPeer(ctx, c.RemoteAddr().String())
		},
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	case err := <-errCh:
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	workerDeadline := time.Now().Add(broadcastShutdownGrace)
	paserver.GracefulShutdown(shutCtx, srv, paRT, workerDeadline, waitBroadcastWorker)
	// After the last request: flush what the exporter holds, bounded.
	_ = traceProv.Shutdown(context.Background())
}

// metricsHandler wraps the Prometheus exposition handler with an optional CIDR
// allowlist guard. When allowCIDR is empty the endpoint is open (suitable for
// Kubernetes PodMonitor scrape patterns where NetworkPolicy provides isolation).
// When set, requests from outside the CIDR receive HTTP 403.
//
// The CIDR check uses the real TCP socket peer address stored in context by the
// http.Server ConnContext hook — not r.RemoteAddr, which middleware.RealIP
// rewrites from X-Forwarded-For / X-Real-IP headers. A client cannot bypass
// the CIDR guard by forging those headers. The authoritative control MUST
// still be a NetworkPolicy that restricts ingress to /metrics to the monitoring
// namespace; the CIDR check is a secondary belt.
//
// A misconfigured allowCIDR fails CLOSED — the endpoint rejects every request
// rather than silently exposing platform metrics.
func metricsHandler(m *metrics.Registry, allowCIDR string) http.HandlerFunc {
	h := promhttp.HandlerFor(m.Prometheus, promhttp.HandlerOpts{})
	if allowCIDR == "" {
		return h.ServeHTTP
	}
	_, ipNet, err := net.ParseCIDR(allowCIDR)
	if err != nil {
		slog.Error("METRICS_ALLOW_CIDR is invalid — /metrics endpoint will reject ALL requests until fixed", "cidr", allowCIDR, "err", err)
		return func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	}
	return func(w http.ResponseWriter, r *http.Request) {
		// Use the real socket peer stored by ConnContext — not r.RemoteAddr,
		// which middleware.RealIP may have overwritten with a header value.
		// A client that forges X-Forwarded-For cannot bypass the CIDR check
		// because the TCP-level address is set before any request handling.
		rawAddr := netctx.Peer(r.Context())
		if rawAddr == "" {
			rawAddr = r.RemoteAddr // fallback for tests that bypass ConnContext
		}
		host, _, splitErr := net.SplitHostPort(rawAddr)
		if splitErr != nil {
			host = rawAddr
		}
		ip := net.ParseIP(host)
		if ip == nil || !ipNet.Contains(ip) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	}
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

// selectProvider picks the auth.Provider implementation based on AUTH_MODE.
//
//   - "local-dev" — fixed-identity bypass (safe only behind 127.0.0.1).
//   - "local-jwt" — mctl-telegram is its own OAuth issuer (Telegram Login
//     Widget → JWT with iss=PublicBaseURL, verified by localjwt.Provider).
//   - "shared-hmac" — still verifies JWTs signed by api.mctl.ai. Discouraged.
//   - "shared-hmac-legacy" — the same verifier, gated behind
//     AUTH_ALLOW_SHARED_HMAC_LEGACY=true. Refused at boot otherwise so the
//     name cannot stay a first-class production mode by accident.
func selectProvider(cfg *config.Config, store *db.Store, revocationCache *localjwt.RevocationCache) (auth.Provider, error) {
	mode := strings.ToLower(cfg.AuthMode)
	if mode == "shared-hmac-legacy" && !cfg.AllowSharedHMACLegacy {
		return nil, fmt.Errorf("AUTH_MODE=shared-hmac-legacy is gated off; set AUTH_ALLOW_SHARED_HMAC_LEGACY=true to opt in, or use AUTH_MODE=local-jwt")
	}
	switch mode {
	case "local-jwt":
		// Use the canonicalised issuer (trailing slash stripped) so the
		// minting path in registerOAuth and the verify path here always
		// agree, regardless of whether the operator wrote PUBLIC_BASE_URL
		// with or without a trailing slash. Without this normalization a
		// values.yaml change from "https://tg.mctl.ai" to "https://tg.mctl.ai/"
		// would silently break every bearer token because iss claim and
		// expected issuer would differ by one byte.
		p, err := localjwt.NewProvider(store, localjwt.ProviderConfig{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   strings.TrimRight(cfg.PublicBaseURL, "/"),
			ExpectedAudience: cfg.OAUTHJWTAudience,
			AudienceRequired: cfg.OAUTHJWTAudReq,
			RevocationCache:  revocationCache,
		})
		if err != nil {
			return nil, fmt.Errorf("local-jwt init failed: %w", err)
		}
		return p, nil
	case "shared-hmac", "shared-hmac-legacy":
		// No revocation cache here: sharedhmac.Provider has no jti or
		// denylist concept to wire one into.
		//
		// That is precisely why worker-token minting is refused under this
		// mode (see workerTokenMintable and its mount site in main). Do NOT
		// read this as "a worker token cannot reach this provider": under
		// shared-hmac, selectAgentIssuer stamps the very same
		// "https://api.mctl.ai" issuer that ExpectedIssuer checks below, both
		// sides use cfg.OAUTHJWTSecret, and the minted aud already includes
		// cfg.OAUTHJWTAudience — so such a token verifies fine here and
		// resolves (via EnsureUser on the same synthetic subject) to the same
		// users.id as the real account. It carries no groups, so it derives
		// no scopes, and requireScope-gated tools reject it. Since
		// 2026-10-20 that includes disconnect_telegram_account,
		// delete_telegram_account and their /api/account endpoints, which
		// require account:manage: an unrevokable token from an older build
		// can no longer end or delete the owner's account. Real users keep
		// that way out because every default group grants account:manage
		// (sharedhmac.DefaultGroupScopes). Containment for the token itself
		// is still to stop minting new ones and to move the deployment to
		// AUTH_MODE=local-jwt.
		p, err := sharedhmac.New(store, sharedhmac.Config{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   "https://api.mctl.ai",
			ExpectedAudience: cfg.OAUTHJWTAudience,
			AudienceRequired: cfg.OAUTHJWTAudReq,
		})
		if err != nil {
			return nil, fmt.Errorf("shared-hmac init failed: %w", err)
		}
		return p, nil
	case "local-dev":
		return localdev.New(store, cfg.OperatorLogin), nil
	default:
		return nil, fmt.Errorf("unknown AUTH_MODE %q: must be one of local-jwt, shared-hmac, shared-hmac-legacy, local-dev", cfg.AuthMode)
	}
}

// workerTokenMintable reports whether this deployment verifies plain MCP
// bearer tokens with a provider that consults the worker-token denylist.
//
// Only local-jwt does: selectProvider wires the RevocationCache into
// localjwt.Provider and nowhere else. Under shared-hmac/shared-hmac-legacy a
// minted worker token still verifies (same issuer, same secret, same
// audience — see selectProvider's shared-hmac case) but reaches
// sharedhmac.Provider, which has no revocation concept, so revoke_worker_token
// would report success while the credential kept working until its TTL ran
// out. local-dev does not verify tokens at all. Refusing the mint in those
// modes is the containment: no unrevokable worker token is ever issued.
func workerTokenMintable(cfg *config.Config) bool {
	return strings.ToLower(cfg.AuthMode) == "local-jwt"
}

// selectAuthServer returns the canonical authorization server URL for this
// deployment. Returns empty string for modes where the OAuth routes are not
// mounted — advertising an authorization_server that has no endpoints confuses
// OAuth clients that discover the metadata before trying to authenticate.
func selectAuthServer(cfg *config.Config) string {
	switch strings.ToLower(cfg.AuthMode) {
	case "local-jwt":
		return strings.TrimRight(cfg.PublicBaseURL, "/")
	case "shared-hmac", "shared-hmac-legacy":
		return "https://api.mctl.ai"
	default: // local-dev: OAuth routes are not mounted
		return ""
	}
}

// selectBridgeIssuer returns the iss value to stamp into bridge tokens minted
// at POST /api/bridge/token. Must match the ExpectedIssuer configured on the
// bridge auth.Provider via selectBridgeProvider — keep these two in lockstep
// or every bridge token will be rejected as "unexpected JWT issuer".
func selectBridgeIssuer(cfg *config.Config) string {
	switch strings.ToLower(cfg.AuthMode) {
	case "shared-hmac", "shared-hmac-legacy":
		return "https://api.mctl.ai"
	default:
		return strings.TrimRight(cfg.PublicBaseURL, "/")
	}
}

// registerOAuth wires the Telegram-native OAuth issuer onto the router.
// Called only when AUTH_MODE=local-jwt. Returns the constructed *oauth.Server
// so the caller can pass it to web.NewConnectServer.
func registerOAuth(ctx context.Context, cfg *config.Config, store *db.Store, mux *chi.Mux, m *metrics.Registry) (*oauth.Server, error) {
	if cfg.OAUTHJWTSecret == "" {
		return nil, fmt.Errorf("OAUTH_JWT_SIGNING_KEY is required when AUTH_MODE=local-jwt")
	}
	if cfg.TelegramOIDCClientID == "" {
		return nil, fmt.Errorf("TELEGRAM_OIDC_CLIENT_ID is required when AUTH_MODE=local-jwt")
	}
	if cfg.TelegramOIDCClientSecret == "" {
		return nil, fmt.Errorf("TELEGRAM_OIDC_CLIENT_SECRET is required when AUTH_MODE=local-jwt")
	}
	admins := map[int64]bool{}
	for _, id := range cfg.TGLoginAdmins {
		admins[id] = true
	}
	clients := map[int64]bool{}
	for _, id := range cfg.TGLoginClients {
		clients[id] = true
	}
	lookupAdmins := map[int64]bool{}
	for _, id := range cfg.TGLoginLookupAdmins {
		lookupAdmins[id] = true
	}
	// oauth.New performs OIDC discovery against Telegram — a network call at
	// boot. It is fail-closed: a discovery failure aborts startup rather than
	// running a server that cannot authenticate anyone.
	oidcBotAccess := botAccessGate(cfg)
	useDBForOAuth := strings.HasPrefix(cfg.DatabaseURL, "postgres://") ||
		strings.HasPrefix(cfg.DatabaseURL, "postgresql://")
	srv, err := oauth.New(ctx, oauth.Config{
		Issuer:                       strings.TrimRight(cfg.PublicBaseURL, "/"),
		JWTSecret:                    []byte(cfg.OAUTHJWTSecret),
		EndpointScopeCeiling:         workspaceOAuthScopes(cfg),
		EndpointTelegramID:           workspaceTelegramID(cfg),
		JWTAudience:                  cfg.OAUTHJWTAudience,
		TelegramOIDCClientID:         cfg.TelegramOIDCClientID,
		TelegramOIDCClientSecret:     cfg.TelegramOIDCClientSecret,
		TelegramOIDCIssuerURL:        cfg.TelegramOIDCIssuerURL,
		TelegramOIDCRedirectURL:      cfg.TelegramOIDCRedirectURL,
		TelegramOIDCSigningAlgs:      cfg.TelegramOIDCSigningAlgs,
		TelegramOIDCRequestBotAccess: oidcBotAccess,
		BotChatProbe:                 botChatProbe(oidcBotAccess, cfg.TelegramLoginBotToken),
		AdminTelegramIDs:             admins,
		ClientTelegramIDs:            clients,
		LookupAdminTelegramIDs:       lookupAdmins,
		// admin:broadcast (issue-439) goes only to ids that are ALSO in
		// admins; ResolveScopes ignores a non-admin operator.
		BroadcastOperatorTelegramIDs: telegramIDSet(cfg.BroadcastOperators),
		AutoApproveClients:           cfg.AutoApproveClients,
		AccessTokenTTL:               cfg.OAUTHAccessTokenTTL,
		RefreshTokenTTL:              cfg.OAUTHRefreshTokenTTL,
		CodeTTL:                      cfg.OAUTHCodeTTL,
		AllowImplicitClient:          cfg.OAUTHAllowImplicitClient,
		AllowedImplicitHosts:         cfg.OAUTHAllowedImplicitHosts,
		PreregisteredClients:         preregisteredClients(cfg.OAUTHPreregisteredClients),
		ClientProfiles:               cfg.ClientProfiles,
		CIMD:                         cimdResolver(cfg),
		CIMDAdvertise:                cfg.OAUTHCIMDAdvertise,
		CIMDUnmappedPolicy:           cfg.OAUTHCIMDUnmappedPolicy,
		CIMDCatalogueClientID:        cfg.OAUTHCIMDCatalogueClientID,
		DCRRedirectURIs:              cfg.OAUTHDCRRedirectURIs,
		RegisterRatePerMin:           cfg.OAUTHRegisterRatePerMin,
		TGAPIID:                      cfg.TGAPIID,
		TGAPIHash:                    cfg.TGAPIHash,
		UseDBForOAuth:                useDBForOAuth,
		DemoReviewerEnabled:          cfg.DemoReviewerEnabled,
		DemoReviewerUsername:         cfg.DemoReviewerUsername,
		DemoReviewerPassword:         cfg.DemoReviewerPassword,
		DemoReviewerTGID:             cfg.DemoReviewerTGID,
		CanaryTelegramIDs:            cfg.CanaryTelegramIDs,
		EnableAccessQREnabled:        cfg.EnableAccessQREnabled,
		TelegramAppName:              cfg.TelegramAppName,
	}, store)
	if err != nil {
		return nil, err
	}
	srv.WithMetrics(m)
	srv.Register(mux)
	// ctx.Done() is a <-chan struct{} — the sweeper exits on shutdown.
	srv.StartSweeper(ctx.Done(), 1*time.Minute)
	// Once-a-day Telegram digest of new clients — keeps the operator informed
	// while onboarding stays hands-off. Recipients are the admin allowlist;
	// the goroutine exits with ctx. The bot token is no longer load-bearing
	// for authentication (OIDC replaced the widget), so an unset token only
	// disables the digest rather than failing startup.
	if cfg.TelegramLoginBotToken == "" {
		slog.Warn("TELEGRAM_LOGIN_BOT_TOKEN unset — the daily new-client digest will not be delivered")
	}
	digestFormat, err := broadcast.ParseFormat(cfg.DigestFormat)
	if err != nil {
		return nil, fmt.Errorf("DIGEST_FORMAT: %w", err)
	}
	digestDay, digestWeekly, err := config.ParseDigestWeekday(cfg.DigestWeekday)
	if err != nil {
		return nil, err
	}
	digestRecipients := cfg.DigestRecipients
	if len(digestRecipients) == 0 {
		digestRecipients = cfg.TGLoginAdmins
	}
	digest.StartDailyDigest(ctx, store, cfg.TelegramLoginBotToken, digestRecipients,
		digest.Schedule{HourUTC: cfg.DigestHourUTC, Weekly: digestWeekly, Weekday: digestDay}, cfg.AutoApproveClients, digestFormat)
	// Broadcast delivery worker (issue-439). It only ever sends campaigns a
	// human approved, so with no operators configured there is nothing it
	// could send and it is not started at all. The delivery QUEUE is safe
	// with several replicas (SKIP LOCKED on Postgres, state-guarded updates
	// everywhere); the RATE is not -- the limiter is per process, so N
	// replicas send at N x BROADCAST_RATE_PER_SEC. main waits for the worker
	// on shutdown (waitBroadcastWorker) so an in-flight send is recorded and
	// the rest of its batch is handed back rather than left to the stale
	// sweep.
	if len(cfg.BroadcastOperators) > 0 {
		if cfg.TelegramLoginBotToken == "" {
			slog.Warn("BROADCAST_OPERATORS set but TELEGRAM_LOGIN_BOT_TOKEN unset — broadcast delivery is disabled")
		} else {
			worker := broadcast.NewWorker(store, &botapi.Client{Token: cfg.TelegramLoginBotToken}, broadcast.WorkerConfig{
				Policy:        broadcastPolicy(cfg),
				RatePerSecond: cfg.BroadcastRatePerSec,
				BatchSize:     cfg.BroadcastBatchSize,
				MaxAttempts:   cfg.BroadcastMaxAttempts,
			}, nil)
			startBroadcastWorker(ctx, worker)
			if cfg.BroadcastBatchSize > 0 && worker.BatchSize() != cfg.BroadcastBatchSize {
				slog.Warn("broadcast: batch size lowered to fit the claim lease", "requested", cfg.BroadcastBatchSize, "effective", worker.BatchSize(), "rate_per_sec", cfg.BroadcastRatePerSec)
			}
			slog.Info("broadcast delivery worker started", "operators", len(cfg.BroadcastOperators), "rate_per_sec", cfg.BroadcastRatePerSec, "batch_size", worker.BatchSize())
		}
	}
	// Inbound login-bot updates (issue-619). Transport only: updates are made
	// durable exactly once and handed to a registry whose only handler is
	// /start (kind start_command), which records reachability and nothing else
	// (issue-679). Plain messages (kind message) and callbacks stay
	// unregistered and end as no_handler -- other commands belong to the #438
	// split and callbacks to #571. The digest sender above and the MCP tools
	// are unaffected either way.
	//
	// Off unless BOT_RECEIVER_ENABLED is set. getUpdates permits exactly one
	// consumer per bot token, so two environments sharing a token must not
	// both claim it; see internal/config.
	if cfg.BotReceiverEnabled {
		botRegistry := bot.NewRegistry(bot.KnownChatFunc(store))
		botRegistry.Register(db.KindStartCommand, bot.StartHandler(store))
		bot.NewReceiver(store, botRegistry, bot.NewMetricsCounter(m),
			cfg.TelegramLoginBotToken, bot.Options{}).Start(ctx)
	} else {
		slog.Info("bot update receiver disabled", "reason", "BOT_RECEIVER_ENABLED not set")
	}
	slog.Info("oauth issuer enabled",
		"issuer", cfg.PublicBaseURL,
		"oidc_issuer", cfg.TelegramOIDCIssuerURL,
		"oidc_client_id", cfg.TelegramOIDCClientID,
		"admin_count", len(admins),
		"client_count", len(clients),
		"auto_approve_clients", cfg.AutoApproveClients,
		"implicit_clients", cfg.OAUTHAllowImplicitClient,
		"cimd_accept", cfg.OAUTHCIMDAccept,
		"cimd_unmapped_policy", cfg.OAUTHCIMDUnmappedPolicy,
		"cimd_catalogue_client_id", cfg.OAUTHCIMDCatalogueClientID,
		"cimd_advertise", cfg.OAUTHCIMDAdvertise,
		"cimd_allowed_hosts", cfg.OAUTHCIMDAllowedHosts,
		"preregistered_clients", len(cfg.OAUTHPreregisteredClients),
		"dcr_redirect_uris", len(cfg.OAUTHDCRRedirectURIs),
		"demo_reviewer", cfg.DemoReviewerEnabled,
		"enable_access_qr", cfg.EnableAccessQREnabled,
	)
	if cfg.DemoReviewerEnabled {
		slog.Warn("DEMO_REVIEWER_ENABLED is on — /oauth/authorize exposes a password-gated reviewer login; disable after the review",
			"demo_tg_id", cfg.DemoReviewerTGID, "demo_write_peers", len(cfg.DemoReviewerWritePeers))
	}
	return srv, nil
}

// selectBridgeProvider builds an auth.Provider for the /bridge websocket
// endpoint. It behaves like selectProvider but enforces AudienceRequired=true
// and ExpectedAudience="bridge" so only tokens issued by NewBridgeTokenHandler
// are accepted. Regular MCP tokens (no aud or aud != "bridge") are rejected,
// preventing cross-channel token reuse.
//
// Mode parity with selectProvider: the bridge endpoint must use the same
// signing key + issuer convention as the MCP path, otherwise a switch to
// AUTH_MODE=local-jwt would silently downgrade /bridge to localdev (any
// connection accepted, daemon registers as fixed operator). Each non-local-
// dev mode therefore has an explicit branch here.
//
// Fail-closed posture: when AUTH_MODE expects a JWT but OAUTH_JWT_SECRET is
// missing, we DO NOT fall back to localdev — that would let an unauthenticated
// remote client register a bridge daemon as the fixed operator account in
// `local` mode. Instead we return rejectAllProvider so every /bridge request
// gets 401 and the operator sees the misconfiguration loudly. localdev
// fallback is reserved for AUTH_MODE=local-dev (developer-only).
func selectBridgeProvider(cfg *config.Config, store *db.Store, revocationCache *localjwt.RevocationCache) auth.Provider {
	mode := strings.ToLower(cfg.AuthMode)
	switch mode {
	case "local-jwt":
		if cfg.OAUTHJWTSecret == "" {
			slog.Error("bridge: OAUTH_JWT_SECRET not set in local-jwt mode; /bridge will fail closed")
			return rejectAllProvider("bridge auth: OAUTH_JWT_SECRET not configured")
		}
		p, err := localjwt.NewProvider(store, localjwt.ProviderConfig{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   strings.TrimRight(cfg.PublicBaseURL, "/"),
			ExpectedAudience: "bridge",
			AudienceRequired: true,
			RevocationCache:  revocationCache,
		})
		if err != nil {
			slog.Error("bridge: local-jwt init failed; bridge endpoint disabled", "err", err)
			os.Exit(1)
		}
		return p
	case "shared-hmac", "shared-hmac-legacy":
		if cfg.OAUTHJWTSecret == "" {
			slog.Error("bridge: OAUTH_JWT_SECRET not set in shared-hmac mode; /bridge will fail closed")
			return rejectAllProvider("bridge auth: OAUTH_JWT_SECRET not configured")
		}
		p, err := sharedhmac.New(store, sharedhmac.Config{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   "https://api.mctl.ai",
			ExpectedAudience: "bridge",
			AudienceRequired: true,
		})
		if err != nil {
			slog.Error("bridge: shared-hmac init failed; bridge endpoint disabled", "err", err)
			os.Exit(1)
		}
		return p
	default:
		// AUTH_MODE=local-dev. Unknown modes are rejected earlier by
		// selectProvider, so this branch only runs in developer-bypass mode.
		// Using localdev on /bridge as well keeps the local CLI workflow
		// functional without re-introducing a production fail-open.
		return localdev.New(store, cfg.OperatorLogin)
	}
}

// selectAgentIssuer returns the iss value for tokens minted at POST
// /api/agent/token. Mirrors selectBridgeIssuer — must stay in lockstep with
// selectAgentProvider's ExpectedIssuer or every minted agent token is
// rejected as "unexpected JWT issuer".
func selectAgentIssuer(cfg *config.Config) string {
	switch strings.ToLower(cfg.AuthMode) {
	case "shared-hmac", "shared-hmac-legacy":
		return "https://api.mctl.ai"
	default:
		return strings.TrimRight(cfg.PublicBaseURL, "/")
	}
}

// chainProvider tries each provider in order and returns the first identity.
// An anonymous result (nil, nil) means no credential was presented and is
// returned as is, unless an earlier provider could not verify one; when every provider rejects a presented credential the
// first provider's error is returned, unless a later one could not verify
// the credential (auth.ErrUnverifiable): that provider may be the one that
// accepts it, so nothing was decided and the answer must stay retryable.
type chainProvider []auth.Provider

func (c chainProvider) Authenticate(r *http.Request) (*auth.Identity, error) {
	var firstErr error
	for _, p := range c {
		id, err := p.Authenticate(r)
		// A later provider that does not read this kind of credential (a
		// cookie) answers anonymous: that must not turn "could not verify"
		// into "no credential".
		if err == nil && (id != nil || !errors.Is(firstErr, auth.ErrUnverifiable)) {
			return id, nil
		}
		if firstErr == nil || (errors.Is(err, auth.ErrUnverifiable) && !errors.Is(firstErr, auth.ErrUnverifiable)) {
			firstErr = err
		}
	}
	return nil, firstErr
}

// selectAgentPoolProvider builds the provider for the claim-only
// "agent-pool" credential, signed under this service's own issuer with its
// dedicated OAUTH_JWT_SIGNING_KEY. Returns nil when it cannot be built, in
// which case a pool token is refused with 401. A key another service also
// holds (shared-hmac's OAUTH_JWT_SECRET, or local-jwt's legacy fallback to
// it) is never used to verify a pool token (#1351).
func selectAgentPoolProvider(cfg *config.Config, revocationCache *localjwt.RevocationCache) auth.Provider {
	if !dedicatedSigningKey(cfg) {
		slog.Error("agent: pool provider needs a dedicated OAUTH_JWT_SIGNING_KEY in AUTH_MODE=local-jwt; pool credential disabled")
		return nil
	}
	p, err := localjwt.NewPoolProvider(localjwt.PoolProviderConfig{
		Names:           cfg.ManagedPoolNames,
		Secret:          []byte(cfg.OAUTHJWTSecret),
		ExpectedIssuer:  strings.TrimRight(cfg.PublicBaseURL, "/"),
		RevocationCache: revocationCache,
	})
	if err != nil {
		slog.Error("agent: pool provider init failed; pool credential disabled", "err", err)
		return nil
	}
	return p
}

// selectAgentJobProvider builds the provider for the per-job "agent-job"
// credentials minted by POST /api/agent/v1/jobs/claim. They are always signed
// by this service under its own issuer, in every AUTH_MODE, so the verifier
// does not depend on the mode. Returns nil when no signing secret is
// configured, in which case no job token is ever minted either.
func selectAgentJobProvider(cfg *config.Config, store *db.Store, revocationCache *localjwt.RevocationCache) auth.Provider {
	if cfg.OAUTHJWTSecret == "" {
		return nil
	}
	p, err := localjwt.NewProvider(store, localjwt.ProviderConfig{
		Secret:           []byte(cfg.OAUTHJWTSecret),
		ExpectedIssuer:   strings.TrimRight(cfg.PublicBaseURL, "/"),
		ExpectedAudience: "agent-job",
		AudienceRequired: true,
		RevocationCache:  revocationCache,
	})
	if err != nil {
		slog.Error("agent: job token provider init failed; job tokens disabled", "err", err)
		return nil
	}
	return p
}

// selectAgentProvider builds an auth.Provider for /api/agent/v1/*. Behaves
// like selectBridgeProvider but enforces ExpectedAudience="agent" so only
// tokens issued by NewAgentTokenHandler are accepted — a bridge token or a
// regular MCP token must not authenticate against the agent surface, and
// vice versa. Same fail-closed posture as selectBridgeProvider: a JWT-based
// AUTH_MODE with no signing secret returns rejectAllProvider rather than
// silently downgrading to localdev.
func selectAgentProvider(cfg *config.Config, store *db.Store, revocationCache *localjwt.RevocationCache) auth.Provider {
	mode := strings.ToLower(cfg.AuthMode)
	switch mode {
	case "local-jwt":
		if cfg.OAUTHJWTSecret == "" {
			slog.Error("agent: OAUTH_JWT_SECRET not set in local-jwt mode; /api/agent/v1 will fail closed")
			return rejectAllProvider("agent auth: OAUTH_JWT_SECRET not configured")
		}
		p, err := localjwt.NewProvider(store, localjwt.ProviderConfig{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   strings.TrimRight(cfg.PublicBaseURL, "/"),
			ExpectedAudience: "agent",
			AudienceRequired: true,
			RevocationCache:  revocationCache,
		})
		if err != nil {
			slog.Error("agent: local-jwt init failed; agent endpoint disabled", "err", err)
			os.Exit(1)
		}
		return p
	case "shared-hmac", "shared-hmac-legacy":
		if cfg.OAUTHJWTSecret == "" {
			slog.Error("agent: OAUTH_JWT_SECRET not set in shared-hmac mode; /api/agent/v1 will fail closed")
			return rejectAllProvider("agent auth: OAUTH_JWT_SECRET not configured")
		}
		p, err := sharedhmac.New(store, sharedhmac.Config{
			Secret:           []byte(cfg.OAUTHJWTSecret),
			ExpectedIssuer:   "https://api.mctl.ai",
			ExpectedAudience: "agent",
			AudienceRequired: true,
		})
		if err != nil {
			slog.Error("agent: shared-hmac init failed; agent endpoint disabled", "err", err)
			os.Exit(1)
		}
		return p
	default:
		// AUTH_MODE=local-dev. Same developer-bypass rationale as
		// selectBridgeProvider.
		return localdev.New(store, cfg.OperatorLogin)
	}
}

// rejectAllProvider returns an auth.Provider that fails every request with a
// fixed error. Used as the fail-closed fallback when a deployment requests
// JWT-based auth but never supplied a signing secret — better to lock the
// endpoint than to silently downgrade to a developer-bypass identity.
func rejectAllProvider(reason string) auth.Provider {
	return rejectProvider{reason: reason}
}

type rejectProvider struct{ reason string }

func (p rejectProvider) Authenticate(_ *http.Request) (*auth.Identity, error) {
	return nil, errors.New(p.reason)
}

type protectedResourceMetadata struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers,omitempty"`
	ScopesSupported      []string `json:"scopes_supported"`
}

// protectedResource serves the RFC 9728 OAuth Protected Resource Metadata so
// claude.ai's connector knows which authorization server to talk to. In the
// Telegram-native local-jwt mode this is the same service (PublicBaseURL);
// in shared-hmac-legacy mode it stays pointed at api.mctl.ai; in local-dev
// mode authServer is empty and the authorization_servers array is omitted so
// OAuth clients do not discover endpoints that are not mounted.
//
// Registered at both /.well-known/oauth-protected-resource and its
// cfg.MCPPath-suffixed alias — the "resource" field reflects which was
// requested, mirroring the resource_metadata hint set by
// auth.Middleware/auth.ResourceMetadata. scopes_supported is
// oauth.DCRNegotiableScopes, identical to what
// handleAuthorizationServerMetadata advertises: it excludes "mctl" (never
// granted by ResolveScopes) and "admin:users" (implicit-privileged, not
// DCR-negotiable) per that handler's documented rationale.
func protectedResource(cfg *config.Config, authServer string) http.HandlerFunc {
	var authServers []string
	if authServer != "" {
		authServers = []string{authServer}
	}
	base := strings.TrimRight(cfg.PublicBaseURL, "/")
	mcpAlias := "/.well-known/oauth-protected-resource" + cfg.MCPPath
	return func(w http.ResponseWriter, r *http.Request) {
		resource := base
		if r.URL.Path == mcpAlias {
			resource = base + cfg.MCPPath
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(protectedResourceMetadata{
			Resource:             resource,
			AuthorizationServers: authServers,
			ScopesSupported:      oauth.DCRNegotiableScopes,
		})
	}
}

// preregisteredClients converts the config records into the oauth package's
// own type. internal/config must not import internal/oauth, and oauth.New is
// the only place allowed to touch the client registry, so the conversion
// lives here rather than either package reaching into the other.
func preregisteredClients(in []config.PreregisteredClient) []oauth.PreregisteredClient {
	if len(in) == 0 {
		return nil
	}
	out := make([]oauth.PreregisteredClient, 0, len(in))
	for _, c := range in {
		out = append(out, oauth.PreregisteredClient{
			ClientID:     c.ClientID,
			ClientName:   c.ClientName,
			RedirectURIs: append([]string(nil), c.RedirectURIs...),
		})
	}
	return out
}

// botStartBridgeAuth builds the bridge authenticator from token. An empty
// token means the bridge is not configured: (nil, nil). A token that is set
// but unusable is an error, which main treats as fatal: an operator who
// configured the bridge must not get a pod that silently 404s every
// forwarded /start. The constructor's error is wrapped, never replaced, and
// neither ever contains the token.
func botStartBridgeAuth(token string) (*bot.BearerTokenAuth, error) {
	if token == "" {
		return nil, nil
	}
	auth, err := bot.NewBearerTokenAuth(token)
	if err != nil {
		return nil, fmt.Errorf("BOT_START_BRIDGE_TOKEN is set but unusable: %w", err)
	}
	return auth, nil
}

// mountBotStartBridge mounts POST /internal/bot-start-observations when auth
// is non-nil; otherwise the route does not exist. Split out of main so a test
// can assert both halves.
func mountBotStartBridge(mux chi.Router, store *db.Store, m *metrics.Registry, auth *bot.BearerTokenAuth) bool {
	if auth == nil {
		slog.Info("bot-start bridge disabled", "reason", "BOT_START_BRIDGE_TOKEN not set")
		return false
	}
	mux.Method(http.MethodPost, bot.BotStartObservationPath, bot.BotStartObservationHandler(store, auth, bot.NewMetricsCounter(m)))
	slog.Info("bot-start bridge enabled", "path", bot.BotStartObservationPath)
	return true
}

// cimdResolver returns the Client ID Metadata Document resolver when
// OAUTH_CIMD_ACCEPT is on, and nil (CIMD off) otherwise. config.Load has
// already refused an accepting configuration without an allowlist.
func cimdResolver(cfg *config.Config) oauth.CIMDResolver {
	if !cfg.OAUTHCIMDAccept {
		return nil
	}
	return cimd.NewResolver(cimd.Options{AllowedHosts: cfg.OAUTHCIMDAllowedHosts})
}

// botAccessEnabled decides whether to request telegram:bot_access at sign-in:
// the rollout flag must be on and the login bot must be the OIDC client. reason
// is set only when the flag is on and the same-bot check fails.
func botAccessEnabled(cfg *config.Config) (enabled bool, reason string) {
	if !cfg.TelegramOIDCBotAccessEnabled {
		return false, ""
	}
	if ok, reason := cfg.LoginBotMatchesOIDCClient(); !ok {
		return false, reason
	}
	return true, ""
}

// botAccessGate is botAccessEnabled plus the boot log lines. With the flag off
// nothing is logged.
func botAccessGate(cfg *config.Config) bool {
	enabled, reason := botAccessEnabled(cfg)
	switch {
	case enabled:
		slog.Info("telegram:bot_access requested")
	case reason != "":
		slog.Warn("telegram:bot_access not requested", "reason", reason)
	}
	return enabled
}

// botChatProbe returns the post-sign-in getChat read, or nil when the
// telegram:bot_access scope is not requested (nothing to observe) or there is
// no login bot token. The gate already requires the token's bot to be the
// OIDC client, so the probe asks the same bot the user granted.
func botChatProbe(requested bool, token string) func(context.Context, int64) error {
	if !requested || token == "" {
		return nil
	}
	c := &botapi.Client{Token: token}
	return c.GetChat
}

// withK8sSA puts the ServiceAccount provider in front of /mcp's provider when
// MCP_K8S_SA_SUBJECT is configured, and returns provider unchanged otherwise.
// It is applied to /mcp only: no other route admits a ServiceAccount token.
func withK8sSA(cfg *config.Config, store *db.Store, provider auth.Provider) (auth.Provider, error) {
	if cfg.K8sSASubject == "" {
		return provider, nil
	}
	keys, err := k8ssa.NewClusterKeys(10 * time.Second)
	if err != nil {
		return nil, err
	}
	p, err := k8ssa.Wrap(provider, k8ssa.Config{
		Issuer:     cfg.K8sSAIssuer,
		Audience:   cfg.K8sSAAudience,
		Subject:    cfg.K8sSASubject,
		TelegramID: cfg.K8sSATelegramID,
		Keys:       keys,
		Store:      store,
	})
	if err != nil {
		return nil, err
	}
	slog.Info("k8s service account auth enabled on /mcp", "subject", cfg.K8sSASubject, "audience", cfg.K8sSAAudience, "issuer", cfg.K8sSAIssuer)
	return p, nil
}
