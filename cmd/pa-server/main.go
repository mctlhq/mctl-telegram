// Command pa-server is the Personal Assistant's server half as its own
// process: the Telegram webhook, the account-linking and OAuth routes, the
// run-loop routes the PA worker claims from, the outbox retry loop and the
// connector dispatcher. It is the same code cmd/server mounts under
// PA_ENABLED (internal/paserver), so the PA can be built, tested and
// deployed without the rest of mctl-telegram.
//
// It does not serve MCP, the OAuth issuer or any web page, and it does not
// mint tokens: the mint route (wirePoolMint) stays in cmd/server. Both
// processes share one database; startup migrations are serialised by the
// Postgres advisory lock in db.Migrate.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/trace"

	"github.com/mctlhq/mctl-telegram/internal/audit"
	"github.com/mctlhq/mctl-telegram/internal/auth/localjwt"
	"github.com/mctlhq/mctl-telegram/internal/config"
	"github.com/mctlhq/mctl-telegram/internal/crypto"
	"github.com/mctlhq/mctl-telegram/internal/db"
	"github.com/mctlhq/mctl-telegram/internal/metrics"
	"github.com/mctlhq/mctl-telegram/internal/netctx"
	"github.com/mctlhq/mctl-telegram/internal/paserver"
	"github.com/mctlhq/mctl-telegram/internal/telemetry"
)

// version is set via -ldflags "-X main.version=..." (Dockerfile.pa-server).
var version = "dev"

const (
	dbConnectRetryInterval = 250 * time.Millisecond
	dbConnectRetryTimeout  = 2 * time.Minute
	// shutdownGrace bounds the HTTP drain and then the PA delivery drain.
	shutdownGrace = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("pa-server", "err", err)
		os.Exit(1)
	}
}

func run() error {
	inner := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(audit.NewRedactingHandler(inner)))

	cfg, err := config.Load()
	if err != nil {
		return errors.Join(errors.New("config load"), err)
	}
	// This process is the PA and nothing else: without PA_ENABLED it would
	// start, pass its probes and serve nothing, which reads as healthy.
	if !cfg.PAEnabled {
		return errors.New("PA_ENABLED is not true: pa-server has nothing to serve")
	}
	if err := config.CheckTestDC(cfg); err != nil {
		return errors.Join(errors.New("boot guard"), err)
	}

	slog.Info("starting pa-server", "version", version, "addr", cfg.Addr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rawDB, err := db.OpenWithRetry(ctx, cfg.DatabaseURL, cfg.DBMaxOpenConns, cfg.DBMaxIdleConns,
		dbConnectRetryInterval, dbConnectRetryTimeout)
	if err != nil {
		return errors.Join(errors.New("db open"), err)
	}
	defer rawDB.Close()
	if err := db.Migrate(ctx, rawDB, cfg.SessionTTLExemptTGIDs...); err != nil {
		return errors.Join(errors.New("db migrate"), err)
	}
	cryp, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		return errors.Join(errors.New("crypto init"), err)
	}
	m := metrics.New()
	traceProv := telemetry.Setup(ctx, telemetry.Config{
		Enabled: cfg.PATracingEnabled, Endpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		ServiceName: "mctl-pa-server", Dropped: m,
	})
	var paTracer trace.Tracer
	if traceProv.Enabled() {
		paTracer = traceProv.Tracer()
	}
	store := db.NewStore(rawDB, cryp).WithMetrics(m).
		WithAbsoluteTTLExempt(cfg.SessionTTLExemptTGIDs)

	// A worker token revoked through cmd/server is rejected here within one
	// cache TTL: the cache reads revocations from the shared database.
	rc := localjwt.NewRevocationCache(store, cfg.WorkerTokenRevocationCacheTTL)
	rc.SetRefreshErrorHook(m.WorkerTokenRevocationRefreshFailuresTotal.Inc)
	if err := m.RegisterWorkerTokenRevocationSnapshotAge(func() float64 { return rc.SnapshotAge().Seconds() }); err != nil {
		return errors.Join(errors.New("worker token revocation cache"), err)
	}
	tick := time.NewTicker(localjwt.RevocationRefreshInterval)
	defer tick.Stop()
	go rc.RunRefresherOn(ctx, tick.C)

	if _, err := paserver.StartWebhookMonitor(ctx, cfg, m, ""); err != nil {
		return errors.Join(errors.New("pa webhook monitor"), err)
	}
	rt, err := paserver.BuildPA(ctx, cfg, store, rc, m, paTracer)
	if err != nil {
		return errors.Join(errors.New("pa runtime"), err)
	}
	if _, err := paserver.StartState(ctx, cfg, store, rt.Links()); err != nil {
		return errors.Join(errors.New("pa state"), err)
	}

	mux := chi.NewRouter()
	mux.Get("/healthz", healthz)
	mux.Get("/readyz", healthz)
	mux.Get("/metrics", metricsHandler(m, cfg.MetricsAllowCIDR))
	rt.Mount(mux)
	rt.Start(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return netctx.WithPeer(ctx, c.RemoteAddr().String())
		},
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("pa-server listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	case err := <-errCh:
		return errors.Join(errors.New("server"), err)
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	paserver.GracefulShutdown(shutCtx, srv, rt, time.Now().Add(shutdownGrace), nil)
	_ = traceProv.Shutdown(context.Background())
	return nil
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

// metricsHandler is cmd/server's: the Prometheus exposition behind an
// optional CIDR allowlist on the real socket peer, failing closed when the
// CIDR is malformed.
func metricsHandler(m *metrics.Registry, allowCIDR string) http.HandlerFunc {
	h := promhttp.HandlerFor(m.Prometheus, promhttp.HandlerOpts{})
	if allowCIDR == "" {
		return h.ServeHTTP
	}
	_, ipNet, err := net.ParseCIDR(allowCIDR)
	if err != nil {
		slog.Error("METRICS_ALLOW_CIDR is invalid: /metrics will reject all requests until fixed", "cidr", allowCIDR, "err", err)
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "forbidden", http.StatusForbidden) }
	}
	return func(w http.ResponseWriter, r *http.Request) {
		raw := netctx.Peer(r.Context())
		if raw == "" {
			raw = r.RemoteAddr
		}
		host, _, splitErr := net.SplitHostPort(raw)
		if splitErr != nil {
			host = raw
		}
		if ip := net.ParseIP(host); ip == nil || !ipNet.Contains(ip) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	}
}
