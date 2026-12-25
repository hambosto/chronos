package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ErrWrongTx reports a transaction function handed a non-bundle Tx.
// The bundle always supplies repository.Repositories; anything else
// is a wiring bug in bootstrap.
var ErrWrongTx = errors.New("bootstrap: wrong transaction type")

// ExecutionTransactor adapts the repository bundle to the execution
// slice's one-method Persistence port (section 18.2). Bootstrap is
// the only concrete-wiring site (section 17.1); all transition logic
// lives in internal/execution.
type ExecutionTransactor struct {
	Bundle *repository.Bundle
}

// Transact runs fn inside one bundle transaction, handing it the
// execution Transaction bundle the adapter binds (section 18.2).
func (a ExecutionTransactor) Transact(ctx context.Context, apply func(context.Context, execution.Transaction) error) error {
	err := a.Bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		return apply(ctx, repos.Transaction())
	})
	if err != nil {
		return fmt.Errorf("bootstrap: execution transact: %w", err)
	}
	return nil
}
