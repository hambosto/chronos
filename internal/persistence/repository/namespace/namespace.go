package namespace

import "github.com/hambosto/chronos/internal/persistence/query"

// Repository is the namespaces repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
