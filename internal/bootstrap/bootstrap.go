// Package bootstrap is the composition root: the only package that
// constructs concrete infrastructure and owns process lifecycle
// (startup ordering, signal handling, supervision and shutdown).
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
)

// ErrGraceMustBePositive reports a non-positive shutdown grace.
var ErrGraceMustBePositive = errors.New("bootstrap: grace must be positive")

// ErrNilContext reports a nil context passed to Run.
var ErrNilContext = errors.New("bootstrap: context must not be nil")

// ErrNilService reports a nil service in the service list.
var ErrNilService = errors.New("bootstrap: service must not be nil")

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
// (by signal or by the caller) or any service fails. Validation order is
// fixed: grace first, then the empty/nil list returns nil immediately and
// deterministically even on a cancelled context, then nil entries, then a
// nil context. Non-empty runs derive the signal context internally
// (signal.NotifyContext, buffer 1, section 18.5 ownership) and bound the
// drain by grace: expiry stops signals and returns a drain error while
// the errgroup goroutine still owns the join (promoted sketch section
// 18a.4, RunAll renamed to Run per section 22).
func Run(ctx context.Context, services []Service, grace time.Duration) error {
	if grace <= 0 {
		return ErrGraceMustBePositive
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
	group, groupCtx := errgroup.WithContext(ctx)
	for _, service := range services {
		group.Go(func() error {
			if err := service.Run(groupCtx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", service.Name(), err)
			}
			return nil
		})
	}
	// Buffered so the join goroutine never leaks on the timer path.
	done := make(chan error, 1)
	go func() { done <- group.Wait() }()
	// Phase 1: run until shutdown begins (signal/caller cancel or
	// first service failure cancels groupCtx). The grace timer
	// must NOT arm here — a healthy long-running server would
	// otherwise self-terminate one grace period after boot.
	// Phase 2: once cancellation begins, grace bounds the drain.
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("run services: %w", err)
		}
		return nil
	case <-groupCtx.Done():
		// Shutdown began (or a service failed and cancelled the
		// group context): fall through to the bounded drain.
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("run services: %w", err)
		}
		return nil
	case <-timer.C:
		stop()
		return fmt.Errorf("run services: drain exceeded %s grace: %w", grace, context.DeadlineExceeded)
	}
}
