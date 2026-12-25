package bootstrap

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/gateway"
)

// VerifierAdapter adapts authentication.Service to the gateway's
// consumer-declared Verifier port (section 17.1: bootstrap is the
// only concrete-wiring site).
type VerifierAdapter struct {
	Service *authentication.Service
}

// Verify delegates to the authentication service.
func (a VerifierAdapter) Verify(ctx context.Context, plaintext string) (gateway.VerifiedKey, error) {
	key, err := a.Service.Verify(ctx, plaintext)
	if err != nil {
		return gateway.VerifiedKey{}, fmt.Errorf("bootstrap: verify key: %w", err)
	}
	return gateway.VerifiedKey{
		Name:       key.Name,
		Role:       key.Role,
		Namespaces: key.Namespaces,
	}, nil
}

// SeedBootstrapAdminKey mints the system admin key on first start
// when no keys exist (section 8). The key is minted in the standard
// shape and printed once to stderr; there is no caller-supplied
// plaintext path.
func SeedBootstrapAdminKey(ctx context.Context, service *authentication.Service) error {
	if ctx == nil {
		return ErrNilContext
	}
	keys, err := service.List(ctx)
	if err != nil {
		return fmt.Errorf("bootstrap: list keys: %w", err)
	}
	if len(keys) > 0 {
		return nil
	}
	_, plaintext, err := service.Mint(ctx, authentication.MintRequest{
		Name:       "bootstrap-admin",
		Role:       authentication.RoleAdmin,
		Namespaces: []string{authentication.SystemNamespace},
	})
	if err != nil {
		// Multi-process first boot: a peer may have seeded between
		// List and Mint (unique name constraint). Re-list: if a key
		// exists now, seeding succeeded elsewhere and we are done.
		keys, keysErr := service.List(ctx)
		if keysErr == nil && len(keys) > 0 {
			return nil
		}
		return fmt.Errorf("bootstrap: seed admin key: %w", err)
	}
	fmt.Fprintln(os.Stderr, "chronos bootstrap admin key (print once):", plaintext)
	return nil
}
