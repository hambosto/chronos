package execution

import (
	"context"
	"uuid"
)

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// Tx is the transaction-scoped write surface handed to Apply's
// function. The persistence adapter for this slice supplies a Tx
// bound to the open transaction (WithTx binding, section 18a.6);
// execution declares only the surface its transitions call and
// never imports pgx or any driver type.
type Tx any

// ExecutionPersistence is the execution slice's narrow view of
// persistence, declared by the consumer (this package), never by the
// persistence package (G-010). The product adapter in
// internal/persistence translates Tx onto the pgx transaction
// it opened (WithTx binding, section 18a.6).
type ExecutionPersistence interface {
	Apply(ctx context.Context, key ExecutionKey, expectedVersion int64, fn func(Tx) error) error
}
