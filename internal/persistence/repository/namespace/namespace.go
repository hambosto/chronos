package namespace

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/jackc/pgx/v5"
)

// Repository is the namespaces repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
//
// namespace.go is type + constructor + the single namespace lifecycle
// concern (insert, lookup, list, update) — one reason to change, kept
// whole per section 18.1(f) until a second concern appears.
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// InsertParams carries one namespace insert (fields named, never a
// private carrier — exported domain value at the repository boundary).
type InsertParams struct {
	ID            uuid.UUID
	Name          string
	RetentionDays int32
	IsGlobal      bool
	ActiveCluster string
	Data          []byte
	Now           time.Time
}

// Insert inserts one namespace row inside the caller's transaction.
// Duplicate names map to ErrNamespaceExists at the service boundary;
// the driver error is wrapped here.
func (r Repository) Insert(ctx context.Context, params InsertParams) error {
	description := ""
	activeCluster := params.ActiveCluster
	err := r.q.InsertNamespace(ctx, query.InsertNamespaceParams{
		ID: params.ID, Name: params.Name, RetentionDays: params.RetentionDays,
		Description: &description, IsGlobal: params.IsGlobal,
		ActiveCluster: &activeCluster, Archival: params.Data,
		State: "registered", CreatedAt: params.Now,
	})
	if err != nil {
		return fmt.Errorf("namespace: insert: %w", err)
	}
	return nil
}

// GetByName returns one namespace by name; not-found is pgx.ErrNoRows
// wrapped by the caller (service maps it to its sentinel).
func (r Repository) GetByName(ctx context.Context, name string) (query.Namespace, error) {
	row, err := r.q.GetNamespaceByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Namespace{}, err
		}
		return query.Namespace{}, fmt.Errorf("namespace: get by name: %w", err)
	}
	return row, nil
}

// List returns namespaces in name order. An empty prefix lists all.
func (r Repository) List(ctx context.Context, prefix string, offset, limit int32) ([]query.Namespace, error) {
	rows, err := r.q.ListNamespaces(ctx, query.ListNamespacesParams{
		NamePrefix: &prefix, LimitCount: limit, OffsetCount: offset,
	})
	if err != nil {
		return nil, fmt.Errorf("namespace: list: %w", err)
	}
	return rows, nil
}

// Update applies namespace field updates inside the caller's transaction.
func (r Repository) Update(ctx context.Context, params query.UpdateNamespaceParams) error {
	if _, err := r.q.UpdateNamespace(ctx, params); err != nil {
		return fmt.Errorf("namespace: update: %w", err)
	}
	return nil
}
