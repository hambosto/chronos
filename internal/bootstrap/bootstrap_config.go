package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sync/atomic"

	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/observability"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// ErrInvalidRole reports a role outside gateway/engine/dispatcher/background.
var ErrInvalidRole = errors.New("bootstrap: invalid service role")

// ErrDatabaseUnavailable reports a failed startup database check.
var ErrDatabaseUnavailable = errors.New("bootstrap: database unavailable")

// ErrConfigInvalid reports a configuration rejected at startup.
var ErrConfigInvalid = errors.New("bootstrap: configuration invalid")

// Server is the running composition: the live pool, its HTTP surface
// (health, readiness, metrics), and the startup state. Only bootstrap
// constructs it (section 17.1); it implements Service so Run supervises
// the listener. The bootstrap admin key is minted or read here and
// printed once (section 8); verification and storage land with the
// authentication slice (M1.4), so the key is not kept in memory.
type Server struct {
	logger  *zap.Logger
	pool    *pool.Pool
	metrics http.Handler
	server  configuration.ServerConfig
	ready   atomic.Bool
}

// NewServer wires the composition root: validates configuration and
// roles, builds the logger and metrics registry, opens the PostgreSQL
// pool, applies pending migrations, and handles the bootstrap admin key
// (CHRONOS_BOOTSTRAP_ADMIN_KEY when set, otherwise minted and printed
// once to stderr). The two-store selection is PostgreSQL for both
// stores (DECISIONS section 21/53).
func NewServer(ctx context.Context, cfg configuration.Config) (*Server, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	for _, role := range cfg.Server.Services {
		if role != configuration.RoleAllServices && !slices.Contains(configuration.AllRoles(), role) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidRole, role)
		}
	}
	stores := persistence.Config{
		DefaultStore: "default",
		CatalogStore: "catalog",
		Datastores: map[string]persistence.StoreConfig{
			"default": {Name: "default", Plugin: persistence.PluginPostgres, DatabaseName: "chronos"},
			"catalog": {Name: "catalog", Plugin: persistence.PluginPostgres, DatabaseName: "chronos"},
		},
	}
	if err := stores.Validate(); err != nil {
		return nil, err
	}
	logger, err := observability.NewLogger(cfg.Logging.Level, cfg.Logging.OutputFile)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: logger: %w", err)
	}
	registry := observability.NewRegistry()
	if err := observability.RegisterBuildInfo(registry); err != nil {
		return nil, fmt.Errorf("bootstrap: metrics: %w", err)
	}
	p, err := pool.Open(ctx, cfg.Persistence.DSN,
		cfg.Persistence.MaxConns,
		cfg.Persistence.MinConns,
		cfg.Persistence.MaxConnLifetime,
		cfg.Persistence.MaxConnIdleTime,
		cfg.Persistence.PingTimeout)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDatabaseUnavailable, err)
	}
	if err := p.Up(); err != nil {
		_ = p.Close() //nolint:errcheck // best-effort cleanup on the migrate failure path
		return nil, fmt.Errorf("bootstrap: migrate: %w", err)
	}
	if os.Getenv("CHRONOS_BOOTSTRAP_ADMIN_KEY") == "" {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			_ = p.Close() //nolint:errcheck // best-effort cleanup on the key failure path
			return nil, fmt.Errorf("bootstrap: admin key: %w", err)
		}
		fmt.Fprintln(os.Stderr, "chronos bootstrap admin key (print once):", base64.StdEncoding.EncodeToString(raw))
	}
	s := &Server{
		logger:  logger,
		pool:    p,
		metrics: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}),
		server:  cfg.Server,
	}
	s.ready.Store(true)
	return s, nil
}

// Name returns the service name used in Run diagnostics.
func (s *Server) Name() string {
	return "server"
}

// Run serves the HTTP surface until ctx is cancelled, then shuts down
// gracefully inside the configured grace bound and closes the pool.
func (s *Server) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	defer func() {
		if err := s.pool.Close(); err != nil {
			s.logger.Error("close pool", zap.Error(err))
		}
	}()
	httpServer := &http.Server{
		Addr:              s.server.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: s.server.RPCReadHeaderTimeout,
		IdleTimeout:       s.server.RPCIdleTimeout,
	}
	s.logger.Info("chronos server listening", zap.String("addr", s.server.Addr))
	errCh := make(chan error, 1)
	go func() { errCh <- httpServer.ListenAndServe() }()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.server.ShutdownGrace)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			s.logger.Error("shutdown http server", zap.Error(err))
			return fmt.Errorf("bootstrap: shutdown: %w", err)
		}
		return nil
	}
}

// Handler returns the M0.4 HTTP surface: /health (liveness), /ready
// (pool ping, 503 until ready), and /metrics (Prometheus exposition on
// the custom registry). Connect RPCs mount on the same mux at M0.5.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, req *http.Request) {
		if !s.Ready() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if err := s.pool.Ping(req.Context()); err != nil {
			s.logger.Error("ready check ping", zap.Error(err))
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", s.metrics)
	return mux
}

// Ready reports startup readiness (pool open, migrations applied,
// selection validated).
func (s *Server) Ready() bool {
	return s.ready.Load()
}
