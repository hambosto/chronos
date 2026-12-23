package gateway

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/hambosto/chronos/internal/administration"
)

// NamespaceResolver is the shared namespace-lookup port the
// handlers resolve through (section 18.2).
type NamespaceResolver interface {
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
}

// RequireKey extracts and authorizes the verified identity for
// namespace+permission, returning Unauthenticated when absent.
// Shared prologue for every handler method (one spelling of the
// auth gate, never copy-pasted).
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

// ResolveNamespaceName looks up a namespace by name for handler
// prologues; errors map through AdminError at the call site.
func ResolveNamespaceName(ctx context.Context, resolver NamespaceResolver, name string) (administration.Namespace, error) {
	return resolver.DescribeNamespace(ctx, name)
}
