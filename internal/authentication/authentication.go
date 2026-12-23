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

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ErrInvalidKey reports a missing, revoked, or mismatched API key.
var ErrInvalidKey = errors.New("authentication: invalid api key")

// ErrForbidden reports a key without the required role/namespace scope.
var ErrForbidden = errors.New("authentication: forbidden")

// ErrInvalidRole reports an unknown API-key role.
var ErrInvalidRole = errors.New("authentication: invalid role")

// ErrKeyRevoked reports use of a revoked key.
var ErrKeyRevoked = errors.New("authentication: api key revoked")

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

// Key is a verified API key identity.
type Key struct {
	ID         uuid.UUID
	Name       string
	Role       string
	Namespaces []string
}

// HasSystemRole reports whether the key scopes to every namespace.
func (k Key) HasSystemRole() bool {
	return slices.Contains(k.Namespaces, SystemNamespace)
}

// Allows reports whether the key may act in namespace for role.
// System-scoped keys allow every namespace; empty scope means all
// namespaces (section 6 api_keys.namespaces default). Role hierarchy:
// admin > operator > writer > reader; worker matches only worker.
func (k Key) Allows(namespace, role string) bool {
	rank := map[string]int{
		RoleReader: 0, RoleWriter: 1, RoleOperator: 2, RoleAdmin: 3,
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

// Service mints and verifies API keys over the bundle's single
// transaction site.
type Service struct {
	bundle *repository.Bundle
}

// New constructs the authentication service.
func New(bundle *repository.Bundle) *Service {
	return &Service{bundle: bundle}
}

// HashKey returns the SHA-256 hex digest stored for a presented key.
// Safe only because API keys are high-entropy (>=256-bit crypto/rand),
// stated at the hashing site per section 18.9.
func HashKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// Mint creates a new API key: 32 random bytes, base64url-encoded,
// stored only as its SHA-256 hash + short prefix. The plaintext is
// returned once.
func (s *Service) Mint(ctx context.Context, now time.Time, name, role string, namespaces []string) (Key, string, error) {
	if ctx == nil {
		return Key{}, "", persistence.ErrNilContext
	}
	switch role {
	case RoleAdmin, RoleOperator, RoleWriter, RoleReader, RoleWorker:
	default:
		return Key{}, "", ErrInvalidRole
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Key{}, "", fmt.Errorf("authentication: mint key: %w", err)
	}
	plaintext := base64.RawURLEncoding.EncodeToString(raw)
	prefix := plaintext[:8]
	id := uuid.NewV7()
	hash := HashKey(plaintext)
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("authentication: %w", ErrWrongTx)
		}
		return repos.ApiKeys.Insert(ctx, query.InsertAPIKeyParams{
			ID: id, Name: name, KeyHash: hash, Prefix: prefix, Role: role,
			Namespaces: namespaces, CreatedAt: now,
		})
	})
	if err != nil {
		return Key{}, "", err
	}
	return Key{ID: id, Name: name, Role: role, Namespaces: namespaces}, plaintext, nil
}

// MintWithPlaintext stores a caller-supplied plaintext key (bootstrap
// admin key from CHRONOS_BOOTSTRAP_ADMIN_KEY, section 8). The plaintext
// is hashed immediately and never stored.
func (s *Service) MintWithPlaintext(ctx context.Context, now time.Time, name, role string, namespaces []string, plaintext string) (Key, string, error) {
	if ctx == nil {
		return Key{}, "", persistence.ErrNilContext
	}
	switch role {
	case RoleAdmin, RoleOperator, RoleWriter, RoleReader, RoleWorker:
	default:
		return Key{}, "", ErrInvalidRole
	}
	if plaintext == "" {
		return Key{}, "", ErrInvalidKey
	}
	id := uuid.NewV7()
	prefix := plaintext
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("authentication: %w", ErrWrongTx)
		}
		return repos.ApiKeys.Insert(ctx, query.InsertAPIKeyParams{
			ID: id, Name: name, KeyHash: HashKey(plaintext), Prefix: prefix,
			Role: role, Namespaces: namespaces, CreatedAt: now,
		})
	})
	if err != nil {
		return Key{}, "", err
	}
	return Key{ID: id, Name: name, Role: role, Namespaces: namespaces}, plaintext, nil
}

// Verify checks a presented Bearer plaintext in constant time against
// the stored hash. Revoked keys are rejected.
func (s *Service) Verify(ctx context.Context, now time.Time, plaintext string) (Key, error) {
	if ctx == nil {
		return Key{}, persistence.ErrNilContext
	}
	plaintext = strings.TrimSpace(strings.TrimPrefix(plaintext, "Bearer "))
	if plaintext == "" {
		return Key{}, ErrInvalidKey
	}
	hash := HashKey(plaintext)
	var out Key
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("authentication: %w", ErrWrongTx)
		}
		row, err := repos.ApiKeys.GetByHash(ctx, hash)
		if err != nil {
			return ErrInvalidKey
		}
		if row.RevokedAt != nil {
			return ErrKeyRevoked
		}
		if subtle.ConstantTimeCompare([]byte(row.KeyHash), []byte(hash)) != 1 {
			return ErrInvalidKey
		}
		out = Key{ID: row.ID, Name: row.Name, Role: row.Role, Namespaces: row.Namespaces}
		return nil
	})
	if err != nil {
		return Key{}, err
	}
	return out, nil
}

// Revoke marks a key revoked by name.
func (s *Service) Revoke(ctx context.Context, now time.Time, name string) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("authentication: %w", ErrWrongTx)
		}
		return repos.ApiKeys.RevokeByName(ctx, name, now)
	})
}

// List returns key metadata (never hashes or plaintexts).
func (s *Service) List(ctx context.Context, now time.Time) ([]Key, error) {
	if ctx == nil {
		return nil, persistence.ErrNilContext
	}
	var out []Key
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("authentication: %w", ErrWrongTx)
		}
		rows, err := repos.ApiKeys.List(ctx, 100)
		if err != nil {
			return err
		}
		out = make([]Key, 0, len(rows))
		for _, row := range rows {
			out = append(out, Key{ID: row.ID, Name: row.Name, Role: row.Role, Namespaces: row.Namespaces})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ErrWrongTx reports a transaction function handed a non-bundle Tx.
var ErrWrongTx = errors.New("authentication: wrong transaction type")
