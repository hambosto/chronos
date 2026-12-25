package authentication

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// Mint creates a new API key in the standard shape
// `chr_<public-id>.<secret>`: an 8-byte random public handle plus a
// 32-byte (256-bit) random secret suffix, both base64url-encoded
// (DECISIONS section 91). Only the SHA-256 hash of the whole key and
// the public handle are stored; the plaintext is returned once.
func (s *Service) Mint(ctx context.Context, req MintRequest) (Key, string, error) {
	if ctx == nil {
		return Key{}, "", ErrNilContext
	}
	if err := s.RequireValidRole(req.Role); err != nil {
		return Key{}, "", err
	}
	handleRaw := make([]byte, PublicIDBytes)
	if _, err := rand.Read(handleRaw); err != nil {
		return Key{}, "", fmt.Errorf("authentication: mint key: %w", err)
	}
	secretRaw := make([]byte, KeyBytes)
	if _, err := rand.Read(secretRaw); err != nil {
		return Key{}, "", fmt.Errorf("authentication: mint key: %w", err)
	}
	plaintext := KeyPrefix + base64.RawURLEncoding.EncodeToString(handleRaw) + "." +
		base64.RawURLEncoding.EncodeToString(secretRaw)
	key, err := s.Store(ctx, plaintext, req.Name, req.Role, req.Namespaces, req.TTLSeconds)
	if err != nil {
		return Key{}, "", err
	}
	return key, plaintext, nil
}

// Store hashes one minted plaintext and inserts the row; expiry
// derives from the transaction timestamp (section 18.6). The stored
// prefix is the key's public handle — the lookup key and the only
// log-safe identifier.
func (s *Service) Store(ctx context.Context, plaintext, name, role string, namespaces []string, ttlSeconds int64) (Key, error) {
	handle, _, found := strings.Cut(plaintext, ".")
	if !found || !strings.HasPrefix(handle, KeyPrefix) {
		return Key{}, ErrInvalidKey
	}
	newID := uuid.NewV7()
	var expiresAt *time.Time
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		if ttlSeconds != 0 {
			at := txn.Now().Add(time.Duration(ttlSeconds) * time.Second)
			expiresAt = &at
		}
		return txn.InsertKey(ctx, &StoredKey{
			ID:         newID,
			Name:       name,
			KeyHash:    HashKey(plaintext),
			Prefix:     handle,
			Role:       role,
			Namespaces: namespaces,
			ExpiresAt:  expiresAt,
			CreatedAt:  txn.Now(),
		})
	})
	if err != nil {
		return Key{}, fmt.Errorf("authentication: store key: %w", err)
	}
	return Key{
		ID:         newID,
		Name:       name,
		Role:       role,
		Namespaces: namespaces,
		Prefix:     handle,
		ExpiresAt:  expiresAt,
	}, nil
}

// Verify checks a presented Bearer credential against the stored
// verifier. Only the standard shape is accepted: the public handle
// selects the row, the SHA-256 of the whole presented key must match
// the stored hash in constant time, and revoked/expired rows are
// rejected (expiry judged in transaction time, section 18.6).
func (s *Service) Verify(ctx context.Context, plaintext string) (Key, error) {
	if ctx == nil {
		return Key{}, ErrNilContext
	}
	// Authentication schemes are case-insensitive (RFC 9110): strip "Bearer "
	// in any case before hashing.
	plaintext = strings.TrimSpace(plaintext)
	if len(plaintext) > 7 && strings.EqualFold(plaintext[:7], "bearer ") {
		plaintext = strings.TrimSpace(plaintext[7:])
	}
	handle, _, found := strings.Cut(plaintext, ".")
	if !found || !strings.HasPrefix(handle, KeyPrefix) {
		return Key{}, ErrInvalidKey
	}
	hash := HashKey(plaintext)
	var out Key
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.KeyByPrefix(ctx, handle)
		if err != nil {
			return fmt.Errorf("authentication: key by prefix: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(row.KeyHash), []byte(hash)) != 1 {
			return ErrInvalidKey
		}
		if row.RevokedAt != nil {
			return ErrKeyRevoked
		}
		if row.ExpiresAt != nil && !txn.Now().Before(*row.ExpiresAt) {
			return ErrKeyExpired
		}
		out = Key{
			ID:         row.ID,
			Name:       row.Name,
			Role:       row.Role,
			Namespaces: row.Namespaces,
			Prefix:     row.Prefix,
			ExpiresAt:  row.ExpiresAt,
			Revoked:    row.RevokedAt != nil,
		}
		return nil
	})
	if err != nil {
		return Key{}, fmt.Errorf("authentication: verify key: %w", err)
	}
	return out, nil
}

// Revoke marks a key revoked by name.
func (s *Service) Revoke(ctx context.Context, name string) error {
	if ctx == nil {
		return ErrNilContext
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		return tx.RevokeKey(ctx, name, tx.Now())
	})
	if err != nil {
		return fmt.Errorf("authentication: revoke key: %w", err)
	}
	return nil
}

// List returns key metadata (never hashes or plaintexts).
func (s *Service) List(ctx context.Context) ([]Key, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	var out []Key
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		rows, err := tx.Keys(ctx, ListKeysLimit)
		if err != nil {
			return fmt.Errorf("authentication: list keys: %w", err)
		}
		out = make([]Key, 0, len(rows))
		for idx := range rows {
			out = append(out, Key{
				ID:         rows[idx].ID,
				Name:       rows[idx].Name,
				Role:       rows[idx].Role,
				Namespaces: rows[idx].Namespaces,
				Prefix:     rows[idx].Prefix,
				ExpiresAt:  rows[idx].ExpiresAt,
				Revoked:    rows[idx].RevokedAt != nil,
			})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("authentication: list keys: %w", err)
	}
	return out, nil
}
