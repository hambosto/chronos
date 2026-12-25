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

// Mint creates a new API key: 32 random bytes, base64url-encoded,
// stored only as its SHA-256 hash + short prefix. The plaintext is
// returned once.
func (s *Service) Mint(ctx context.Context, req MintRequest) (Key, string, error) {
	if ctx == nil {
		return Key{}, "", ErrNilContext
	}
	if err := s.RequireValidRole(req.Role); err != nil {
		return Key{}, "", err
	}
	raw := make([]byte, KeyBytes)
	if _, err := rand.Read(raw); err != nil {
		return Key{}, "", fmt.Errorf("authentication: mint key: %w", err)
	}
	plaintext := base64.RawURLEncoding.EncodeToString(raw)
	key, err := s.Store(ctx, &MintPlaintextRequest{
		Name:       req.Name,
		Role:       req.Role,
		Namespaces: req.Namespaces,
		Plaintext:  plaintext,
		TTLSeconds: req.TTLSeconds,
	})
	if err != nil {
		return Key{}, "", err
	}
	return key, plaintext, nil
}

// MintWithPlaintext stores a caller-supplied plaintext key. The
// plaintext is hashed immediately and never stored.
func (s *Service) MintWithPlaintext(ctx context.Context, req *MintPlaintextRequest) (Key, string, error) {
	if ctx == nil {
		return Key{}, "", ErrNilContext
	}
	if err := s.RequireValidRole(req.Role); err != nil {
		return Key{}, "", err
	}
	if len(req.Plaintext) < MinPlaintextLength {
		return Key{}, "", ErrInvalidKey
	}
	key, err := s.Store(ctx, req)
	if err != nil {
		return Key{}, "", err
	}
	return key, req.Plaintext, nil
}

// Store hashes the request plaintext and inserts the row; expiry
// derives from the transaction timestamp (section 18.6).
func (s *Service) Store(ctx context.Context, req *MintPlaintextRequest) (Key, error) {
	prefix := req.Plaintext
	if len(prefix) > MaxPrefixLen {
		prefix = prefix[:8]
	}
	newID := uuid.NewV7()
	var expiresAt *time.Time
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		if req.TTLSeconds != 0 {
			at := txn.Now().Add(time.Duration(req.TTLSeconds) * time.Second)
			expiresAt = &at
		}
		return txn.InsertKey(ctx, &StoredKey{
			ID:         newID,
			Name:       req.Name,
			KeyHash:    HashKey(req.Plaintext),
			Prefix:     prefix,
			Role:       req.Role,
			Namespaces: req.Namespaces,
			ExpiresAt:  expiresAt,
			CreatedAt:  txn.Now(),
		})
	})
	if err != nil {
		return Key{}, fmt.Errorf("authentication: store key: %w", err)
	}
	return Key{
		ID:         newID,
		Name:       req.Name,
		Role:       req.Role,
		Namespaces: req.Namespaces,
		Prefix:     prefix,
		ExpiresAt:  expiresAt,
	}, nil
}

// Verify checks a presented Bearer plaintext in constant time against
// the stored hash. Revoked and expired keys are rejected; expiry is
// judged in transaction time (section 18.6).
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
	if plaintext == "" {
		return Key{}, ErrInvalidKey
	}
	hash := HashKey(plaintext)
	var out Key
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.KeyByHash(ctx, hash)
		if err != nil {
			return fmt.Errorf("authentication: key by hash: %w", err)
		}
		if row.RevokedAt != nil {
			return ErrKeyRevoked
		}
		if row.ExpiresAt != nil && !txn.Now().Before(*row.ExpiresAt) {
			return ErrKeyExpired
		}
		if subtle.ConstantTimeCompare([]byte(row.KeyHash), []byte(hash)) != 1 {
			return ErrInvalidKey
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
