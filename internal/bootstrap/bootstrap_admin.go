package bootstrap

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// AdministrationTransactor adapts the repository bundle to the
// administration slice's one-method Persistence port.
type AdministrationTransactor struct {
	Bundle *repository.Bundle
}

// Transact runs fn inside one bundle transaction, handing it the
// administration Transaction surface the bundle implements.
func (a AdministrationTransactor) Transact(ctx context.Context, apply func(context.Context, administration.Transaction) error) error {
	err := a.Bundle.Transact(ctx, func(ctx context.Context, repos repository.Repositories) error {
		return apply(ctx, repos)
	})
	if err != nil {
		return fmt.Errorf("bootstrap: administration transact: %w", err)
	}
	return nil
}
