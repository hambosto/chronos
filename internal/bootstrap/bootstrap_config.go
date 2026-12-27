package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"connectrpc.com/connect/v2"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/delivery"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/gateway"
	"github.com/hambosto/chronos/internal/observability"
	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ErrDatabaseUnavailable reports a failed startup database check.
var ErrDatabaseUnavailable = errors.New("bootstrap: database unavailable")

// ErrConfigInvalid reports a configuration rejected at startup.
var ErrConfigInvalid = errors.New("bootstrap: configuration invalid")

// Server is the running composition: the live pool, the single HTTP
// server (Connect RPCs + stdlib non-RPC surface + health/readiness/metrics
// on one mux, section 18a.11), and the startup state. Only bootstrap
// constructs it (section 17.1); it implements Service so Run supervises
// the listener. The bootstrap admin key is minted or read here and
// printed once (section 8); verification and storage land with the
// authentication slice (M1.4), so the key is not kept in memory.
type Server struct {
	logger         *zap.Logger
	pool           *pool.Pool
	admin          *administration.Service
	authentication *authentication.Service
	engine         *execution.Service
	dispatcher     *dispatch.Service
	delivery       *delivery.Service
	http           *gateway.Server
	server         configuration.ServerConfig
	ready          atomic.Bool
}

// NewServer wires the composition root: validates configuration and
// roles, builds the logger and metrics registry, opens the PostgreSQL
// pool, applies pending migrations, and handles the bootstrap admin
// key (minted on first start, printed once to stderr). Both stores
// are PostgreSQL in the same database (DECISIONS section 21/56/57);
// the pool below is the only datastore.
func NewServer(ctx context.Context, cfg *configuration.Config) (srv *Server, err error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigInvalid, err)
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
	// Honest startup notice (§7.22 validated-but-inert
	// sections): TLS/archival/cluster consumption lands with
	// their milestones; warn once instead of silently ignoring.
	for _, section := range []struct {
		name string
		set  bool
	}{
		{
			"tls",
			cfg.TLS.Gateway.CertFile != "" || cfg.TLS.Internode.CertFile != "",
		},
		{
			"archival",
			cfg.Archival.Provider != "" || cfg.Archival.URI != "",
		},
		{
			"cluster",
			len(cfg.Cluster.Endpoints) > 0,
		},
	} {
		if section.set {
			logger.Warn("bootstrap: config section validated but not yet consumed (lands with its milestone)", zap.String("section", section.name))
		}
	}
	// Any startup failure after the pool opens closes it exactly
	// once here; success disarms via srv != nil.
	defer func() {
		if srv == nil {
			_ = dbPool.Close() //nolint:errcheck // best-effort cleanup on startup failure paths
		}
	}()
	if _, _, err := dbPool.Migrate(ctx); err != nil {
		return nil, fmt.Errorf("bootstrap: migrate: %w", err)
	}
	metricsHandler := promhttp.HandlerFor(registry, promhttp.HandlerOpts{EnableOpenMetrics: true})
	bundle := repository.New(dbPool)
	authenticationService := authentication.New(AuthenticationTransactor{Bundle: bundle})
	// Seed the bootstrap admin key on first start (section 8): when no
	// keys exist, mint one admin key scoped to every namespace and
	// print it once to stderr.
	if err := SeedBootstrapAdminKey(ctx, authenticationService); err != nil {
		return nil, fmt.Errorf("bootstrap: admin key: %w", err)
	}
	adminService := administration.New(AdministrationTransactor{Bundle: bundle})
	engineService := execution.New(ExecutionTransactor{Bundle: bundle})
	deliveryService := delivery.New(ExecutionTransactor{Bundle: bundle}, engineService)
	var wakeup dispatch.Wakeup
	if w := dbPool.Wakeup(); w != nil {
		wakeup = w
	}
	dispatcherService := dispatch.New(engineService, engineService, wakeup)
	srv = &Server{
		logger:         logger,
		pool:           dbPool,
		admin:          adminService,
		authentication: authenticationService,
		engine:         engineService,
		dispatcher:     dispatcherService,
		delivery:       deliveryService,
		server:         cfg.Server,
	}
	worker := WorkerAdapter{
		Dispatcher: dispatcherService,
		Engine:     engineService,
	}
	httpServer, err := gateway.NewServer(&gateway.Options{
		Server: cfg.Server,
		Logger: logger,
		Interceptors: []connect.ServerInterceptor{
			gateway.RecoveryInterceptor(logger),
			gateway.LoggingInterceptor(logger),
		},
		Verifier:       VerifierAdapter{Service: authenticationService},
		AuthHeaderName: cfg.Authentication.HeaderName,
		WorkflowHandler: gateway.WorkflowHandler{
			Engine: engineService,
			Admin:  adminService,
			Logger: logger,
		},
		WorkerHandler: gateway.WorkerHandler{
			WorkflowTasks: worker,
			ActivityTasks: worker,
			QueueStats:    worker,
			Admin:         adminService,
		},
		NamespaceHandler: gateway.NamespaceHandler{Admin: adminService},
		AdminHandler:     gateway.AdminHandler{Authentication: authenticationService},
		Ready:            srv.Ready,
		Metrics:          metricsHandler,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: http server: %w", err)
	}
	srv.http = httpServer
	srv.ready.Store(true)
	return srv, nil
}
