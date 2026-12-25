// Package authentication verifies credentials (section 17.1: API keys
// today; JWT/OIDC and mTLS land at N03/N04). Ports are declared by
// consumers; this package owns API-key minting, SHA-256 hashing, and
// constant-time verification.
package authentication

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"
)

// ErrInvalidKey reports a missing, revoked, or mismatched API key.
var ErrInvalidKey = errors.New("authentication: invalid api key")

// ErrForbidden reports a key without the required role/namespace scope.
var ErrForbidden = errors.New("authentication: forbidden")

// ErrInvalidRole reports an unknown API-key role.
var ErrInvalidRole = errors.New("authentication: invalid role")

// ErrKeyRevoked reports use of a revoked key.
var ErrKeyRevoked = errors.New("authentication: api key revoked")

// ErrKeyExpired reports use of an expired key.
var ErrKeyExpired = errors.New("authentication: api key expired")

// ErrNilContext reports a nil context (section 18.3).
var ErrNilContext = errors.New("authentication: context must not be nil")

// Roles (section 7.13): Chronos API-key roles.
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleWriter   = "writer"
	RoleReader   = "reader"
	RoleWorker   = "worker"
)

// SystemNamespace is the reserved namespace whose keys carry the system
// role (section 7.13).
const SystemNamespace = "chronos-system"

// MinPlaintextLength is the minimum accepted length for a
// caller-supplied plaintext key (bootstrap keys); minted keys are
// 43 base64url characters from 32 random bytes.
const MinPlaintextLength = 16

// KeyBytes is the minted-key entropy size; MaxPrefixLen bound;
// ListKeysLimit caps one List page (section 7.13).
const (
	KeyBytes      = 32
	MaxPrefixLen  = 8
	ListKeysLimit = 100
)

// Key is a verified API key identity.
type Key struct {
	ExpiresAt  *time.Time
	Name       string
	Role       string
	Prefix     string
	Namespaces []string
	ID         uuid.UUID
	Revoked    bool
}

// StoredKey is the persisted api_keys row carried across the port.
type StoredKey struct {
	CreatedAt  time.Time
	ExpiresAt  *time.Time
	RevokedAt  *time.Time
	Name       string
	KeyHash    string
	Prefix     string
	Role       string
	Namespaces []string
	ID         uuid.UUID
}

// HasSystemRole reports whether the key scopes to every namespace.
func (k *Key) HasSystemRole() bool {
	return slices.Contains(k.Namespaces, SystemNamespace)
}

// Role hierarchy ranks (section 7.13): reader < writer < operator < admin.
const (
	RankReader   = 0
	RankWriter   = 1
	RankOperator = 2
	RankAdmin    = 3
)

// Allows reports whether the key may act in namespace for role.
// System-scoped keys allow every namespace; empty scope means all
// namespaces (section 6 api_keys.namespaces default). Role hierarchy:
// admin > operator > writer > reader; worker matches only worker.
func (k *Key) Allows(namespace, role string) bool {
	rank := map[string]int{
		RoleReader:   RankReader,
		RoleWriter:   RankWriter,
		RoleOperator: RankOperator,
		RoleAdmin:    RankAdmin,
	}
	got, isRanked := rank[k.Role]
	want, wantRanked := rank[role]
	roleOK := (isRanked && wantRanked && got >= want) || (!isRanked && k.Role == role)
	if !roleOK {
		return false
	}
	if len(k.Namespaces) == 0 || k.HasSystemRole() {
		return true
	}
	return slices.Contains(k.Namespaces, namespace)
}

// MintRequest carries one key mint. TTLSeconds <= 0 means no expiry;
// a negative TTL mints an already-expired key (test seam).
type MintRequest struct {
	Name       string
	Role       string
	Namespaces []string
	//exhaustruct:optional
	TTLSeconds int64
}

// MintPlaintextRequest carries one caller-supplied plaintext key
// (bootstrap admin key from CHRONOS_BOOTSTRAP_ADMIN_KEY, section 8).
type MintPlaintextRequest struct {
	Name       string
	Role       string
	Plaintext  string
	Namespaces []string
	//exhaustruct:optional
	TTLSeconds int64
}

// Service mints and verifies API keys over its persistence port.
type Service struct {
	persistence Persistence
}

// New constructs the authentication service over its persistence port.
func New(persistence Persistence) *Service {
	return &Service{persistence: persistence}
}

// HashKey returns the SHA-256 hex digest stored for a presented key.
// Safe only because API keys are high-entropy (>=256-bit crypto/rand),
// stated at the hashing site per section 18.9.
func HashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// RequireValidRole reports whether role is one of the Chronos
// API-key roles (section 7.13).
func (s *Service) RequireValidRole(role string) error {
	switch role {
	case RoleAdmin, RoleOperator, RoleWriter, RoleReader, RoleWorker:
		return nil
	default:
		return ErrInvalidRole
	}
}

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
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Tx) error {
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
	// Auth schemes are case-insensitive (RFC 9110): strip "Bearer "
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
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Tx) error {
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
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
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
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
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
