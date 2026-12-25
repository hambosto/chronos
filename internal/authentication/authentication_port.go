package authentication

import (
	"context"
	"time"
)

// Persistence is the authentication slice's one-method transaction
// port (section 18.2: consumer-declared, narrow). The composition
// root wires it over the repository bundle.
type Persistence interface {
	// Transact runs fn inside one transaction whose timestamp the
	// transaction itself stamps (section 18.6).
	Transact(ctx context.Context, fn func(context.Context, Transaction) error) error
}

// Transaction is the transaction-bound surface handed to
// authentication operations (section 18a.6): the persistence
// adapter supplies it bound to the open transaction, delegating
// 1:1 to the api_keys repository.
type Transaction interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
	// InsertKey stores one API key row (hash + prefix only).
	InsertKey(ctx context.Context, in *StoredKey) error
	// KeyByPrefix returns the key row for a public handle.
	KeyByPrefix(ctx context.Context, prefix string) (StoredKey, error)
	// KeysByName returns key rows newest-first, capped at limit.
	Keys(ctx context.Context, limit int32) ([]StoredKey, error)
	// RevokeKey marks the named key revoked.
	RevokeKey(ctx context.Context, name string, at time.Time) error
}
