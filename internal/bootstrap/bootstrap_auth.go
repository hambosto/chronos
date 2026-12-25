package bootstrap

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/gateway"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// SeedKeyBytes is the bootstrap admin key entropy size (matches
// authentication's minted-key size).
const SeedKeyBytes = 32

// VerifierAdapter adapts authentication.Service to the gateway's
// consumer-declared Verifier port (section 17.1: bootstrap is the
// only concrete-wiring site).
type VerifierAdapter struct {
	Svc *authentication.Service
}

// Verify delegates to the authentication service.
func (a VerifierAdapter) Verify(ctx context.Context, plaintext string) (gateway.VerifiedKey, error) {
	key, err := a.Svc.Verify(ctx, plaintext)
	if err != nil {
		return gateway.VerifiedKey{}, fmt.Errorf("bootstrap: verify key: %w", err)
	}
	return gateway.VerifiedKey{
		Name:       key.Name,
		Role:       key.Role,
		Namespaces: key.Namespaces,
	}, nil
}

// AuthenticationTransactor adapts the repository bundle to the
// authentication slice's one-method Persistence port.
type AuthenticationTransactor struct {
	Bundle *repository.Bundle
}

// Transact runs fn inside one bundle transaction, handing it the
// authentication Tx surface the bundle implements.
func (a AuthenticationTransactor) Transact(ctx context.Context, apply func(context.Context, authentication.Tx) error) error {
	err := a.Bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		return apply(ctx, repos)
	})
	if err != nil {
		return fmt.Errorf("bootstrap: authentication transact: %w", err)
	}
	return nil
}

// SeedBootstrapAdminKey mints the system admin key on first start when
// no keys exist (section 8). Plaintext comes from
// CHRONOS_BOOTSTRAP_ADMIN_KEY when set, otherwise it is minted and
// printed once to stderr.
func SeedBootstrapAdminKey(ctx context.Context, svc *authentication.Service) error {
	if ctx == nil {
		return ErrNilContext
	}
	keys, err := svc.List(ctx)
	if err != nil {
		return fmt.Errorf("bootstrap: list keys: %w", err)
	}
	if len(keys) > 0 {
		return nil
	}
	envKey := os.Getenv("CHRONOS_BOOTSTRAP_ADMIN_KEY")
	if envKey == "" {
		raw := make([]byte, SeedKeyBytes)
		if _, err := rand.Read(raw); err != nil {
			return fmt.Errorf("bootstrap: admin key: %w", err)
		}
		envKey = base64.RawURLEncoding.EncodeToString(raw)
		fmt.Fprintln(os.Stderr, "chronos bootstrap admin key (print once):", envKey)
	}
	_, _, err = svc.MintWithPlaintext(ctx, &authentication.MintPlaintextRequest{
		Name:       "bootstrap-admin",
		Role:       authentication.RoleAdmin,
		Namespaces: []string{authentication.SystemNamespace},
		Plaintext:  envKey,
	})
	if err == nil {
		return nil
	}
	// Multi-process first boot: a peer may have seeded between
	// List and Mint (unique name constraint). Re-list: if a key
	// exists now, seeding succeeded elsewhere and we are done.
	keys, listErr := svc.List(ctx)
	if listErr == nil && len(keys) > 0 {
		return nil
	}
	return fmt.Errorf("bootstrap: seed admin key: %w", err)
}
