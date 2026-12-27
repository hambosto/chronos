package administration

import (
	"context"
	"time"
	"uuid"
)

// Persistence is the administration slice's one-method transaction
// port (section 18.2: consumer-declared, narrow). The composition
// root wires it over the repository bundle.
type Persistence interface {
	// Transact runs fn inside one transaction whose timestamp the
	// transaction itself stamps (section 18.6).
	Transact(ctx context.Context, fn func(context.Context, Transaction) error) error
}

// Transaction is the transaction-bound surface handed to
// administration operations (section 18a.6): the persistence
// adapter supplies it bound to the open transaction, delegating
// 1:1 to the namespaces repository.
type Transaction interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
	// InsertNamespace inserts one namespace row.
	InsertNamespace(ctx context.Context, in *InsertNamespace) error
	// NamespaceByName returns one namespace by name.
	NamespaceByName(ctx context.Context, name string) (Namespace, error)
	// NamespaceByID returns one namespace by ID.
	NamespaceByID(ctx context.Context, id uuid.UUID) (Namespace, error)
	// ListNamespaces returns namespaces in name order.
	ListNamespaces(ctx context.Context, in ListNamespacesQuery) ([]Namespace, error)
	// UpdateNamespace updates one namespace row.
	UpdateNamespace(ctx context.Context, in *Namespace) error
}

// InsertNamespace carries one namespace insert.
type InsertNamespace struct {
	CreatedAt time.Time
	Namespace Namespace
}

// ListNamespacesQuery selects a namespace list page.
type ListNamespacesQuery struct {
	Prefix    string
	NameAfter string
	Offset    int32
	Limit     int32
	// IncludeDeleted mirrors upstream IncludeDeleted
	// (metadata_manager.go:195-198): deleted rows are skipped
	// unless set, with the SQL filter keeping pages full.
	IncludeDeleted bool
}
