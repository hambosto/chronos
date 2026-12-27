// Package namespace is the namespaces repository: register, describe,
// list, update and delete of namespace rows, bound to the caller's
// transaction (section 18.1).
package namespace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// ErrNameTaken reports a namespace insert colliding with an existing name.
var ErrNameTaken = errors.New("namespace: name already taken")

// StateRegistered is the initial namespace lifecycle state.
const StateRegistered = "registered"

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
// CreatedAt is the transaction timestamp from Repositories.Now(); no
// caller supplies a clock value (section 18.6).
type InsertParams struct {
	CreatedAt                     time.Time
	Name                          string
	Description                   string
	Archival                      []byte
	RestoreRecord                 []byte
	CapabilityOverrides           []byte
	CustomIndexedAttributeAliases []byte
	ActiveCluster                 string
	Data                          []byte
	RetentionSeconds              int64
	ID                            uuid.UUID
	IsGlobal                      bool
}

// Insert inserts one namespace row inside the caller's transaction.
// Duplicate names map to ErrNameTaken at this boundary; the service
// maps that to its own sentinel.
func (r Repository) Insert(ctx context.Context, params *InsertParams) error {
	activeCluster := params.ActiveCluster
	err := r.q.InsertNamespace(ctx, query.InsertNamespaceParams{
		ID:                            params.ID,
		Name:                          params.Name,
		RetentionSeconds:              params.RetentionSeconds,
		Description:                   &params.Description,
		IsGlobal:                      params.IsGlobal,
		ActiveCluster:                 &activeCluster,
		Archival:                      params.Archival,
		Data:                          params.Data,
		State:                         StateRegistered,
		RestoreRecord:                 params.RestoreRecord,
		CapabilityOverrides:           params.CapabilityOverrides,
		CustomIndexedAttributeAliases: params.CustomIndexedAttributeAliases,
		CreatedAt:                     params.CreatedAt,
	})
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return ErrNameTaken
		}
		return fmt.Errorf("namespace: insert: %w", err)
	}
	return nil
}

// GetByName returns one namespace by name; not-found is
// persistence.ErrNoRows at this boundary.
func (r Repository) GetByName(ctx context.Context, name string) (query.Namespace, error) {
	row, err := r.q.GetNamespaceByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Namespace{}, persistence.ErrNoRows
		}
		return query.Namespace{}, fmt.Errorf("namespace: get by name: %w", err)
	}
	return row, nil
}

// GetByID returns one namespace by ID; not-found is
// persistence.ErrNoRows at this boundary.
func (r Repository) GetByID(ctx context.Context, id uuid.UUID) (query.Namespace, error) {
	row, err := r.q.GetNamespaceByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Namespace{}, persistence.ErrNoRows
		}
		return query.Namespace{}, fmt.Errorf("namespace: get by id: %w", err)
	}
	return row, nil
}

// List returns namespaces in name order. An empty prefix lists
// all. nameAfter is pushed into the SQL keyset predicate (token
// filter before LIMIT, upstream metadata.go:232-235) and
// deleted rows are excluded in-query unless includeDeleted —
// pages stay full with no Go-side refill.
func (r Repository) List(ctx context.Context, prefix string, offset, limit int32) ([]query.Namespace, error) {
	return r.ListAfter(ctx, prefix, offset, limit, "", false)
}

// ListAfter is List with the keyset token and deleted toggle.
func (r Repository) ListAfter(ctx context.Context, prefix string, offset, limit int32, nameAfter string, includeDeleted bool) ([]query.Namespace, error) {
	// LIKE-prefix escaping for the ESCAPE '\' predicate
	// (%, _, \ literal).
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)
	params := query.ListNamespacesParams{
		NamePrefix:     &escaped,
		IncludeDeleted: &includeDeleted,
		LimitCount:     limit,
		OffsetCount:    offset,
	}
	if nameAfter != "" {
		params.NameAfter = &nameAfter
	}
	rows, err := r.q.ListNamespaces(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("namespace: list: %w", err)
	}
	return rows, nil
}

// Update applies namespace field updates inside the caller's
// transaction; zero rows affected means the namespace is gone.
func (r Repository) Update(ctx context.Context, params *query.UpdateNamespaceParams) error {
	n, err := r.q.UpdateNamespace(ctx, *params)
	if err != nil {
		return fmt.Errorf("namespace: update: %w", err)
	}
	if n == 0 {
		return persistence.ErrNoRows
	}
	return nil
}
