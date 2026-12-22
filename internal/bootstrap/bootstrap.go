package bootstrap

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
)

var (
	// ErrInvalidGrace is returned when the shutdown grace bound is not positive.
	ErrInvalidGrace = errors.New("bootstrap: shutdown grace must be positive")
	// ErrNilService is returned when the service list contains a nil service.
	ErrNilService = errors.New("bootstrap: service must not be nil")
	// ErrNilContext is returned when the context is nil.
	ErrNilContext = errors.New("bootstrap: context must not be nil")
)

// DefaultShutdownGrace is the single drain bound used until configuration
// lands (M0.3 switches the source to ServerConfig.ShutdownGrace, whose
// default is this value).
const DefaultShutdownGrace = 30 * time.Second

// Service is a long-running component supervised by Run.
type Service interface {
	// Name returns the service name used in diagnostics.
	Name() string
	// Run blocks until ctx is cancelled or the service fails.
	Run(ctx context.Context) error
}

// Run supervises all services under one errgroup until ctx is cancelled
// (by signal or by the caller) or any service fails. Grace validation
// runs first; an empty or nil service list then returns nil immediately,
// even on a cancelled context.
func Run(ctx context.Context, services []Service, grace time.Duration) error {
	if grace <= 0 {
		return ErrInvalidGrace
	}
	if len(services) == 0 {
		return nil
	}
	for _, service := range services {
		if service == nil {
			return ErrNilService
		}
	}
	if ctx == nil {
		return ErrNilContext
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	group, ctx := errgroup.WithContext(ctx)
	for _, service := range services {
		group.Go(func() error {
			return service.Run(ctx)
		})
	}
	return group.Wait()
}
