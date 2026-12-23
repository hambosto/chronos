package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"time"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/gateway"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// VerifierAdapter adapts authentication.Service to the gateway's
// consumer-declared Verifier port (section 17.1: bootstrap is the only
// concrete-wiring site). Exported per section 18.2's public-structs-
// only rule — no private named struct types.
type VerifierAdapter struct {
	Svc *authentication.Service
}

// Verify delegates to the authentication service.
func (a VerifierAdapter) Verify(ctx context.Context, now time.Time, plaintext string) (gateway.VerifiedKey, error) {
	key, err := a.Svc.Verify(ctx, now, plaintext)
	if err != nil {
		return gateway.VerifiedKey{}, err
	}
	return gateway.VerifiedKey{Name: key.Name, Role: key.Role, Namespaces: key.Namespaces}, nil
}

// SeedBootstrapAdminKey mints the system admin key on first start when
// no keys exist (section 8). Plaintext comes from
// CHRONOS_BOOTSTRAP_ADMIN_KEY when set, otherwise it is minted and
// printed once to stderr.
func SeedBootstrapAdminKey(ctx context.Context, svc *authentication.Service, bundle *repository.Bundle) error {
	if ctx == nil {
		return ErrNilContext
	}
	now := time.Now() // edge minting (section 18.6: timestamps at edges)
	keys, err := svc.List(ctx, now)
	if err != nil {
		return fmt.Errorf("bootstrap: list keys: %w", err)
	}
	if len(keys) > 0 {
		return nil
	}
	envKey := os.Getenv("CHRONOS_BOOTSTRAP_ADMIN_KEY")
	if envKey == "" {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return fmt.Errorf("bootstrap: admin key: %w", err)
		}
		envKey = base64.RawURLEncoding.EncodeToString(raw)
		fmt.Fprintln(os.Stderr, "chronos bootstrap admin key (print once):", envKey)
	}
	_, _, err = svc.MintWithPlaintext(ctx, now, "bootstrap-admin", authentication.RoleAdmin,
		[]string{authentication.SystemNamespace}, envKey)
	return err
}
