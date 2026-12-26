// Package delivery owns the transactional-outbox delivery
// loops (section 17.1): lease one outbox row, apply its
// effect in the same transaction (child starts, parent
// notifications, external signal/cancel — section 7.7), then
// delete the row after the apply commits. Delivery effects
// live in internal/execution behind consumer-declared ports;
// this package owns only the lease/apply/delete cadence and
// the one retry policy (section 7.7: 1s initial, coefficient
// 2.0, 1h cap, unlimited attempts — DECISIONS §92(8)/§93(10)).
package delivery

import (
	"context"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Persistence is the delivery slice's one-method transaction
// port (section 18.2: consumer-declared, narrow).
type Persistence interface {
	// Transact runs fn inside one transaction whose timestamp
	// the transaction itself stamps (section 18.6).
	Transact(ctx context.Context, fn func(context.Context, execution.Transaction) error) error
}

// Applier applies one leased outbox row inside the caller's
// transaction (section 7.7): child-start and
// parent-notification effects live in internal/execution.
type Applier interface {
	// DeliverChildStart applies one child-start outbox row.
	DeliverChildStart(ctx context.Context, txn *execution.Transaction, row *execution.OutboxRow) error
	// DeliverParentNotification applies one parent-
	// notification outbox row.
	DeliverParentNotification(ctx context.Context, txn *execution.Transaction, row *execution.OutboxRow) error
	// DeliverExternalSignal applies one external-signal row.
	DeliverExternalSignal(ctx context.Context, txn *execution.Transaction, row *execution.OutboxRow) error
	// DeliverExternalCancel applies one external-cancel row.
	DeliverExternalCancel(ctx context.Context, txn *execution.Transaction, row *execution.OutboxRow) error
}

// Service is the delivery slice (section 17.1): it owns the
// outbox lease/apply/delete loop only.
type Service struct {
	persistence Persistence
	applier     Applier
}

// New constructs the delivery service over its transaction
// and apply ports.
func New(persist Persistence, applier Applier) *Service {
	return &Service{persistence: persist, applier: applier}
}

// ErrNilContext reports a nil context (section 18.3).
var ErrNilContext = persistence.ErrNilContext
