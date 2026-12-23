// Package bootstrap sketches the composition-root lifecycle (sections 4.2/18a.4).
//
// Files (section 18.1): bootstrap.go only — Service and RunAll are the one composition-root lifecycle concern, kept together under the tiny-cohesive exception (section 18.1(f)).
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"
)

// ErrGraceMustBePositive reports a non-positive shutdown grace.
var ErrGraceMustBePositive = errors.New("bootstrap: grace must be positive")

// Service is one long-lived component supervised by RunAll.
//
// bootstrap.go is the package's only file: Service and RunAll are
// the one composition-root lifecycle concern (section 18.1(f)).
type Service interface {
	Name() string
	Run(ctx context.Context) error
}

// RunAll supervises services under one errgroup. Cancelling ctx tells
// every service to stop accepting work; services then drain inside the
// grace bound; on expiry it returns an error for main to exit on (never
// close pools under still-running services).
func RunAll(ctx context.Context, services []Service, grace time.Duration) error {
	if grace <= 0 {
		return ErrGraceMustBePositive
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	g, gctx := errgroup.WithContext(runCtx)
	for _, svc := range services {
		g.Go(func() error {
			if err := svc.Run(gctx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", svc.Name(), err)
			}
			return nil
		})
	}
	done := make(chan error, 1)
	go func() { done <- g.Wait() }()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("run services: %w", err)
		}
		return nil
	case <-timer.C:
		cancel() // tell every service to stop; the done goroutine still owns the join
		return fmt.Errorf("run services: drain exceeded %s grace: %w", grace, context.DeadlineExceeded)
	case <-ctx.Done():
		return fmt.Errorf("run services: %w", ctx.Err())
	}
}
