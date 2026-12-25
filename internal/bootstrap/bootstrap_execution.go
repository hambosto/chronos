package bootstrap

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ExecutionTransactor adapts the repository bundle to the execution
// slice's one-method Persistence port (section 18.2). Bootstrap is
// the only concrete-wiring site (section 17.1); all transition logic
// lives in internal/execution.
type ExecutionTransactor struct {
	Bundle *repository.Bundle
}

// Transact runs fn inside one bundle transaction, handing it the
// execution Transaction bundle composed here (section 17.1:
// bootstrap is the only wiring site; section 18.2: every narrow
// port rides the same Repositories value, so all ports share the
// one open transaction).
func (a ExecutionTransactor) Transact(ctx context.Context, apply func(context.Context, execution.Transaction) error) error {
	err := a.Bundle.Transact(ctx, func(ctx context.Context, repos repository.Repositories) error {
		return apply(ctx, execution.Transaction{
			Clock:         repos,
			Current:       repos,
			Rows:          repos,
			Catalog:       repos,
			WorkflowTasks: repos,
			ActivityTasks: repos,
			Observer:      repos,
			Timers:        repos,
			History:       repos,
		})
	})
	if err != nil {
		return fmt.Errorf("bootstrap: execution transact: %w", err)
	}
	return nil
}
