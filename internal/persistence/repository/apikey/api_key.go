// Package apikey is the api_keys repository: insert, lookup by
// public prefix, list, and revoke inside the caller's transaction
// (section 18.1).
package apikey

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// ErrNotFound reports a missing key name.
var ErrNotFound = errors.New("apikey: not found")

// Repository is the api_keys repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// Insert stores one API key row (hash + prefix only, never plaintext).
func (r Repository) Insert(ctx context.Context, params *query.InsertAPIKeyParams) error {
	if err := r.q.InsertAPIKey(ctx, *params); err != nil {
		return fmt.Errorf("apikey: insert: %w", err)
	}
	return nil
}

// GetByPrefix returns the key row for a public handle; driver
// not-found translates to persistence.ErrNoRows at this boundary.
func (r Repository) GetByPrefix(ctx context.Context, prefix string) (query.ApiKey, error) {
	row, err := r.q.GetAPIKeyByPrefix(ctx, prefix)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.ApiKey{}, persistence.ErrNoRows
		}
		return query.ApiKey{}, fmt.Errorf("apikey: get by prefix: %w", err)
	}
	return row, nil
}

// GetByName returns the key row for a name.
func (r Repository) GetByName(ctx context.Context, name string) (query.ApiKey, error) {
	row, err := r.q.GetAPIKeyByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.ApiKey{}, ErrNotFound
		}
		return query.ApiKey{}, fmt.Errorf("apikey: get by name: %w", err)
	}
	return row, nil
}

// List returns key rows newest-first.
func (r Repository) List(ctx context.Context, limit int32) ([]query.ApiKey, error) {
	rows, err := r.q.ListAPIKeys(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("apikey: list: %w", err)
	}
	return rows, nil
}

// RevokeByName marks the named key revoked at now.
func (r Repository) RevokeByName(ctx context.Context, name string, now time.Time) error {
	row, err := r.GetByName(ctx, name)
	if err != nil {
		return err
	}
	affected, err := r.q.RevokeAPIKey(ctx, query.RevokeAPIKeyParams{
		RevokedAt: &now,
		ID:        row.ID,
	})
	if err != nil {
		return fmt.Errorf("apikey: revoke: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
