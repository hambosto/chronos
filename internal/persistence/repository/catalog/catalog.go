package catalog

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence/query"
)

// Repository is the catalog repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// Insert inserts one catalog row inside the caller's transaction
// (same transaction as execution/history/tasks, X07).
func (r Repository) Insert(ctx context.Context, params query.InsertCatalogParams) error {
	if err := r.q.InsertCatalog(ctx, params); err != nil {
		return fmt.Errorf("catalog: insert: %w", err)
	}
	return nil
}

// Get returns one catalog row by namespace + run.
func (r Repository) Get(ctx context.Context, params query.GetCatalogParams) (query.Catalog, error) {
	row, err := r.q.GetCatalog(ctx, params)
	if err != nil {
		return query.Catalog{}, fmt.Errorf("catalog: get: %w", err)
	}
	return row, nil
}
