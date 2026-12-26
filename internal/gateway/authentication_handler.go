package gateway

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/internal/administration"
)

// NamespaceResolver is the shared namespace-lookup port the
// handlers resolve through (section 18.2).
type NamespaceResolver interface {
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
	DescribeNamespaceByID(ctx context.Context, id uuid.UUID) (administration.Namespace, error)
}

// RequireKey extracts and authorizes the verified identity for
// namespace+permission, returning Unauthenticated when absent.
// Shared prologue for every handler method (one spelling of the
// authentication gate, never copy-pasted).
func RequireKey(ctx context.Context, namespace, permission string) (VerifiedKey, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return VerifiedKey{}, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireNamespace(namespace, permission); err != nil {
		return VerifiedKey{}, err
	}
	return key, nil
}

// RequireSystemKey extracts the verified identity and authorizes it
// for a cluster-scoped system role, returning Unauthenticated when
// absent. Shared gate for cluster-scoped handlers (one spelling of
// the system authentication gate, never copy-pasted); operation labels the
// unauthenticated error per RPC.
func RequireSystemKey(ctx context.Context, role, operation string) error {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return fmt.Errorf("%s: %w", operation, connect.NewError(connect.CodeUnauthenticated, "missing verified identity"))
	}
	if err := key.RequireSystem(role); err != nil {
		return err
	}
	return nil
}
