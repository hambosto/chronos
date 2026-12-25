package bootstrap

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// AdministrationTransactor adapts the repository bundle to the
// administration slice's one-method Persistence port.
type AdministrationTransactor struct {
	Bundle *repository.Bundle
}

// Transact runs fn inside one bundle transaction, handing it the
// administration Tx surface the bundle implements.
func (a AdministrationTransactor) Transact(ctx context.Context, apply func(context.Context, administration.Tx) error) error {
	err := a.Bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		return apply(ctx, repos)
	})
	if err != nil {
		return fmt.Errorf("bootstrap: administration transact: %w", err)
	}
	return nil
}
