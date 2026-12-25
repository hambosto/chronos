package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/gateway"
	"github.com/hambosto/chronos/internal/observability"
	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ErrInvalidRole reports a role outside gateway/engine/dispatcher/background.
var ErrInvalidRole = errors.New("bootstrap: invalid service role")

// ginModeOnce sets gin's package-global mode exactly once;
// concurrent NewServer calls would otherwise race on it.
var ginModeOnce sync.Once //nolint:gochecknoglobals // gin.SetMode is process-global; its once guard must be process-global too

// ErrDatabaseUnavailable reports a failed startup database check.
var ErrDatabaseUnavailable = errors.New("bootstrap: database unavailable")

// ErrConfigInvalid reports a configuration rejected at startup.
var ErrConfigInvalid = errors.New("bootstrap: configuration invalid")

// Server is the running composition: the live pool, the single HTTP
// server (Connect RPCs + Gin non-RPC surface + health/readiness/metrics
// on one mux, section 18a.11), and the startup state. Only bootstrap
// constructs it (section 17.1); it implements Service so Run supervises
// the listener. The bootstrap admin key is minted or read here and
// printed once (section 8); verification and storage land with the
// authentication slice (M1.4), so the key is not kept in memory.
type Server struct {
	metrics    http.Handler
	logger     *zap.Logger
	pool       *pool.Pool
	bundle     *repository.Bundle
	admin      *administration.Service
	auth       *authentication.Service
	engine     *execution.Service
	dispatcher *dispatch.Service
	http       *gateway.Server
	server     configuration.ServerConfig
	ready      atomic.Bool
}

// NewServer wires the composition root: validates configuration and
// roles, builds the logger and metrics registry, opens the PostgreSQL
// pool, applies pending migrations, and handles the bootstrap admin key
// (CHRONOS_BOOTSTRAP_ADMIN_KEY when set, otherwise minted and printed
// once to stderr). Both txn are PostgreSQL in the same database
// (DECISIONS section 21/56/57); the pool below is the only datastore.
func NewServer(ctx context.Context, cfg *configuration.Config) (*Server, error) {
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
	logger, err := observability.NewLogger(cfg.Logging.Level, cfg.Logging.OutputFile)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: logger: %w", err)
	}
	registry := observability.NewRegistry()
	if err := observability.RegisterBuildInfo(registry); err != nil {
		return nil, fmt.Errorf("bootstrap: metrics: %w", err)
	}
	dbPool, err := pool.Open(ctx, pool.Options{
		DSN:             cfg.Persistence.DSN,
		MaxConns:        cfg.Persistence.MaxConns,
		MinConns:        cfg.Persistence.MinConns,
		MaxConnLifetime: cfg.Persistence.MaxConnLifetime,
		MaxConnIdleTime: cfg.Persistence.MaxConnIdleTime,
		PingTimeout:     cfg.Persistence.PingTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDatabaseUnavailable, err)
	}
	if _, _, err := dbPool.Migrate(ctx); err != nil {
		_ = dbPool.Close() //nolint:errcheck // best-effort cleanup on the migrate failure path
		return nil, fmt.Errorf("bootstrap: migrate: %w", err)
	}
	ginModeOnce.Do(func() { gin.SetMode(gin.ReleaseMode) })
	rest := gin.New()
	rest.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		logger.Error("http panic recovered", zap.Any("panic", recovered), zap.String("path", c.Request.URL.Path))
		c.AbortWithStatus(http.StatusInternalServerError)
	}))
	metricsHandler := promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
	rest.GET("/metrics", func(c *gin.Context) {
		metricsHandler.ServeHTTP(c.Writer, c.Request)
	})
	bundle := repository.New(dbPool.PGX())
	authService := authentication.New(AuthenticationTransactor{Bundle: bundle})
	// Seed the bootstrap admin key on first start (section 8): when no
	// keys exist, mint one admin key scoped to every namespace. The
	// plaintext comes from CHRONOS_BOOTSTRAP_ADMIN_KEY when set,
	// otherwise it is minted and printed once to stderr.
	if err := SeedBootstrapAdminKey(ctx, authService); err != nil {
		_ = dbPool.Close() //nolint:errcheck // cleanup on seed failure
		return nil, fmt.Errorf("bootstrap: admin key: %w", err)
	}
	adminService := administration.New(AdministrationTransactor{Bundle: bundle})
	engineService := execution.New(ExecutionTransactor{Bundle: bundle})
	var wakeup dispatch.Wakeup
	if w := dbPool.Wakeup(); w != nil {
		wakeup = w
	}
	dispatcherService := dispatch.New(engineService, engineService, wakeup)
	srv := &Server{
		logger:     logger,
		pool:       dbPool,
		bundle:     bundle,
		admin:      adminService,
		auth:       authService,
		engine:     engineService,
		dispatcher: dispatcherService,
		metrics:    metricsHandler,
		server:     cfg.Server,
	}
	httpServer, err := gateway.NewServer(&gateway.Options{
		Server: cfg.Server,
		Logger: logger,
		Interceptors: []connect.ServerInterceptor{
			gateway.RecoveryInterceptor(logger),
			gateway.LoggingInterceptor(logger),
		},
		Verifier: VerifierAdapter{Service: authService},
		WorkflowHandler: gateway.WorkflowHandler{
			Engine: engineService,
			Admin:  adminService,
			Logger: logger,
		},
		WorkerHandler: gateway.WorkerHandler{
			WorkflowTasks: WorkerAdapter{
				Dispatcher: dispatcherService,
				Engine:     engineService,
			},
			ActivityTasks: WorkerAdapter{
				Dispatcher: dispatcherService,
				Engine:     engineService,
			},
			QueueStats: WorkerAdapter{
				Dispatcher: dispatcherService,
				Engine:     engineService,
			},
			Admin: adminService,
		},
		NamespaceHandler: gateway.NamespaceHandler{Admin: adminService},
		AdminHandler:     gateway.AdminHandler{Auth: authService},
		Ready:            srv.Ready,
		Rest:             rest,
	})
	if err != nil {
		_ = dbPool.Close() //nolint:errcheck // cleanup on gateway construction failure
		return nil, fmt.Errorf("bootstrap: http server: %w", err)
	}
	srv.http = httpServer
	srv.ready.Store(true)
	return srv, nil
}

// NewLoadedServer loads the process configuration (flags >
// environment > file, internal/configuration) and wires the
// composition root from it. It is the construction entry cmd
// uses so cmd/chronos imports only internal/bootstrap
// (section 17.2); Run stays the single blocking entry point.
func NewLoadedServer(ctx context.Context) (*Server, error) {
	cfg, err := configuration.Load(configuration.Options{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	return NewServer(ctx, &cfg)
}

// Grace returns the configured shutdown drain bound
// (ServerConfig.ShutdownGrace, 30s default) for Run.
func (s *Server) Grace() time.Duration {
	return s.server.ShutdownGrace
}

// Close releases the pool (and with it the wakeup loop) without
// serving. Run already closes on exit; Close exists for tests and
// embedders that build a Server without running it. Idempotent at
// the pool level.
func (s *Server) Close() error {
	if err := s.pool.Close(); err != nil {
		return fmt.Errorf("bootstrap: close pool: %w", err)
	}
	return nil
}

// Name returns the service name used in Run diagnostics.
func (s *Server) Name() string {
	return "server"
}

// Run serves the single HTTP server until ctx is cancelled, then
// drains inside the configured grace bound and closes the pool.
func (s *Server) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	defer func() {
		if err := s.pool.Close(); err != nil {
			s.logger.Error("close pool", zap.Error(err))
		}
	}()
	s.logger.Info("chronos server listening", zap.String("addr", s.server.Addr))
	errCh := make(chan error, 1)
	go func() { errCh <- s.http.ListenAndServe() }()
	// Durable timer processor (section 7.5): owned by this run
	// context, exits with it; a processor failure stops serving.
	timerErr := make(chan error, 1)
	go func() { timerErr <- s.engine.RunTimerProcessor(ctx) }()
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case err := <-timerErr:
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	case <-ctx.Done():
	}
	if err := s.http.Shutdown(ctx, s.server.ShutdownGrace); err != nil {
		s.logger.Error("shutdown http server", zap.Error(err))
		return fmt.Errorf("bootstrap: shutdown: %w", err)
	}
	return nil
}

// Handler returns the composed HTTP surface for tests: the gateway
// mux (Connect RPCs, /health, /ready) with /metrics mounted by the
// gateway's Rest slot. Bootstrap tests mount it with httptest.
func (s *Server) Handler() http.Handler {
	return s.http.Handler()
}

// Ready reports startup readiness (pool open, migrations applied,
// selection validated).
func (s *Server) Ready() bool {
	return s.ready.Load()
}

// Administration returns the namespace administration service.
func (s *Server) Administration() *administration.Service {
	return s.admin
}

// Authentication returns the API-key authentication service.
func (s *Server) Authentication() *authentication.Service {
	return s.auth
}

// Engine returns the execution (engine) service.
func (s *Server) Engine() *execution.Service {
	return s.engine
}

// Dispatcher returns the dispatch (long-poll) service.
func (s *Server) Dispatcher() *dispatch.Service {
	return s.dispatcher
}
