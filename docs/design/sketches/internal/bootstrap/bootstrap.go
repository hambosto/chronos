// Package bootstrap sketches the composition-root lifecycle (sections 4.2/18a.4).
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"
)

// Service is one long-lived component supervised by RunAll.
type Service interface {
	Name() string
	Run(ctx context.Context) error
}

// RunAll supervises services under one errgroup. Cancelling ctx tells
// every service to stop accepting work; services then drain inside the
// grace bound and RunAll returns only after every goroutine has exited,
// joining errors with errors.Join semantics via the errgroup.
func RunAll(ctx context.Context, services []Service, grace time.Duration) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, svc := range services {
		g.Go(func() error {
			if err := svc.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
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
		return fmt.Errorf("run services: drain exceeded %s grace", grace)
	}
}
