package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/delivery"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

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
// The timer processor (section 7.5) is supervised in the same
// errgroup: any failure cancels the group, and serving stops.
func (s *Server) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	defer func() {
		if err := s.pool.Close(); err != nil {
			s.logger.Error("close pool", zap.Error(err))
		}
	}()
	// Service roles (§4): gateway governs the HTTP listener,
	// background governs timer/outbox loops, engine+dispatcher
	// are always wired (poll claims need them); a role subset
	// starts only its loops and still serves every RPC.
	if s.server.HasRole("gateway") {
		s.logger.Info("chronos server listening", zap.String("addr", s.server.Addr))
	}
	group, groupCtx := errgroup.WithContext(ctx)
	if s.server.HasRole("gateway") {
		group.Go(func() error {
			err := s.http.ListenAndServe()
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		})
	}
	if s.server.HasRole("background") {
		group.Go(func() error {
			if err := s.engine.RunTimerProcessor(groupCtx, s.pool.Size()); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("bootstrap: timer processor: %w", err)
			}
			return nil
		})
		group.Go(func() error {
			if err := s.delivery.RunOutboxProcessor(groupCtx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("bootstrap: outbox processor: %w", err)
			}
			return nil
		})
	}
	<-groupCtx.Done()
	shutdownErr := s.http.Shutdown(ctx, s.server.ShutdownGrace)
	if shutdownErr != nil {
		s.logger.Error("shutdown http server", zap.Error(shutdownErr))
	}
	if err := group.Wait(); err != nil {
		return fmt.Errorf("bootstrap: serve: %w", err)
	}
	if shutdownErr != nil {
		return fmt.Errorf("bootstrap: shutdown: %w", shutdownErr)
	}
	return nil
}

// Handler returns the composed HTTP surface for tests: the gateway
// mux (Connect RPCs, /health, /ready, /metrics). Bootstrap tests
// mount it with httptest.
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
	return s.authentication
}

// Engine returns the execution (engine) service.
func (s *Server) Engine() *execution.Service {
	return s.engine
}

// Dispatcher returns the dispatch (long-poll) service.
func (s *Server) Dispatcher() *dispatch.Service {
	return s.dispatcher
}

// Delivery returns the outbox delivery service (section 7.7).
func (s *Server) Delivery() *delivery.Service {
	return s.delivery
}
