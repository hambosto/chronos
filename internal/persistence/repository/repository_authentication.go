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

// Repositories implements the authentication slice's Tx surface
// (section 18a.6): 1:1 delegation to the api_keys repository,
// translating generated rows to authentication values at this
// adapter boundary (section 18.2).

// InsertKey stores one API key row (hash + prefix only, never plaintext).
func (r Repositories) InsertKey(ctx context.Context, in *authentication.StoredKey) error {
	return r.APIKeys.Insert(ctx, &query.InsertAPIKeyParams{
		ID:         in.ID,
		Name:       in.Name,
		KeyHash:    in.KeyHash,
		Prefix:     in.Prefix,
		Role:       in.Role,
		Namespaces: in.Namespaces,
		ExpiresAt:  in.ExpiresAt,
		CreatedAt:  in.CreatedAt,
		RevokedAt:  in.RevokedAt,
	})
}

// KeyByHash returns the key row for a stored hash.
func (r Repositories) KeyByHash(ctx context.Context, hash string) (authentication.StoredKey, error) {
	row, err := r.APIKeys.GetByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return authentication.StoredKey{}, authentication.ErrInvalidKey
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return authentication.StoredKey{}, authentication.ErrInvalidKey
		}
		return authentication.StoredKey{}, fmt.Errorf("repository: key by hash: %w", err)
	}
	return r.StoredKey(&row), nil
}

// Keys returns key rows newest-first, capped at limit.
func (r Repositories) Keys(ctx context.Context, limit int32) ([]authentication.StoredKey, error) {
	rows, err := r.APIKeys.List(ctx, limit)
	if err != nil {
		return nil, err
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
		return err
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
