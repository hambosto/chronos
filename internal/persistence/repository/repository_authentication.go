package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository/apikey"
)

// Repositories implements the authentication slice's Transaction
// surface
// (section 18a.6): 1:1 delegation to the api_keys repository,
// translating generated rows to authentication values at this
// adapter boundary (section 18.2).

// InsertKey txn one API key row (hash + prefix only, never plaintext).
func (r Repositories) InsertKey(ctx context.Context, storedKey *authentication.StoredKey) error {
	if err := r.APIKeys.Insert(ctx, &query.InsertAPIKeyParams{
		ID:         storedKey.ID,
		Name:       storedKey.Name,
		KeyHash:    storedKey.KeyHash,
		Prefix:     storedKey.Prefix,
		Role:       storedKey.Role,
		Namespaces: storedKey.Namespaces,
		ExpiresAt:  storedKey.ExpiresAt,
		CreatedAt:  storedKey.CreatedAt,
		RevokedAt:  storedKey.RevokedAt,
	}); err != nil {
		return fmt.Errorf("repository: insert key: %w", err)
	}
	return nil
}

// KeyByPrefix returns the key row for a public handle.
func (r Repositories) KeyByPrefix(ctx context.Context, prefix string) (authentication.StoredKey, error) {
	row, err := r.APIKeys.GetByPrefix(ctx, prefix)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return authentication.StoredKey{}, authentication.ErrInvalidKey
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return authentication.StoredKey{}, authentication.ErrInvalidKey
		}
		return authentication.StoredKey{}, fmt.Errorf("repository: key by prefix: %w", err)
	}
	return r.StoredKey(&row), nil
}

// Keys returns key rows newest-first, capped at limit.
func (r Repositories) Keys(ctx context.Context, limit int32) ([]authentication.StoredKey, error) {
	rows, err := r.APIKeys.List(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("keys: %w", err)
	}
	out := make([]authentication.StoredKey, 0, len(rows))
	for i := range rows {
		out = append(out, r.StoredKey(&rows[i]))
	}
	return out, nil
}

// RevokeKey marks the named key revoked.
func (r Repositories) RevokeKey(ctx context.Context, name string, at time.Time) error {
	if err := r.APIKeys.RevokeByName(ctx, name, at); err != nil {
		if errors.Is(err, apikey.ErrNotFound) {
			return authentication.ErrInvalidKey
		}
		return fmt.Errorf("revoke key: %w", err)
	}
	return nil
}

// StoredKey converts one generated api_keys row at the adapter boundary.
func (r Repositories) StoredKey(row *query.ApiKey) authentication.StoredKey {
	return authentication.StoredKey{
		ID:         row.ID,
		Name:       row.Name,
		KeyHash:    row.KeyHash,
		Prefix:     row.Prefix,
		Role:       row.Role,
		Namespaces: row.Namespaces,
		ExpiresAt:  row.ExpiresAt,
		CreatedAt:  row.CreatedAt,
		RevokedAt:  row.RevokedAt,
	}
}
