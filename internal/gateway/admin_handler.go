package gateway

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/authentication"
)

// APIKeyAdmin is the gateway's consumer-declared authentication port
// (section 18.2): the key operations the admin handler serves.
type APIKeyAdmin interface {
	Mint(ctx context.Context, in authentication.MintRequest) (authentication.Key, string, error)
	List(ctx context.Context) ([]authentication.Key, error)
	Revoke(ctx context.Context, name string) error
}

// AdminHandler implements the generated AdminServiceHandler: thin
// translation between wire requests and authentication calls. Key
// management is cluster-scoped (system role, section 7.13).
type AdminHandler struct {
	Authentication APIKeyAdmin
}

// CreateApiKey mints a new API key; plaintext returned once.
func (h AdminHandler) CreateApiKey(ctx context.Context, req *chronos.CreateApiKeyRequest) (*chronos.CreateApiKeyResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	identity, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("create api key: %w", connect.NewError(connect.CodeUnauthenticated, "missing verified identity"))
	}
	if err := identity.RequireSystem("admin"); err != nil {
		return nil, err
	}
	key, plaintext, err := h.Authentication.Mint(ctx, authentication.MintRequest{
		Name:       req.GetName(),
		Role:       req.GetRole(),
		Namespaces: req.GetNamespaces(),
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		return nil, AuthenticationError(err)
	}
	return &chronos.CreateApiKeyResponse{
		Id:     key.ID.String(),
		Key:    plaintext,
		Prefix: key.Prefix,
	}, nil
}

// ListApiKeys lists key metadata (never hashes or plaintexts).
func (h AdminHandler) ListApiKeys(ctx context.Context, _ *chronos.ListApiKeysRequest) (*chronos.ListApiKeysResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	identity, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("list api keys: %w", connect.NewError(connect.CodeUnauthenticated, "missing verified identity"))
	}
	if err := identity.RequireSystem("admin"); err != nil {
		return nil, err
	}
	keys, err := h.Authentication.List(ctx)
	if err != nil {
		return nil, AuthenticationError(err)
	}
	out := make([]*chronos.ApiKeyInfo, 0, len(keys))
	for _, key := range keys {
		out = append(out, &chronos.ApiKeyInfo{
			Id:         key.ID.String(),
			Name:       key.Name,
			Prefix:     key.Prefix,
			Role:       key.Role,
			Namespaces: key.Namespaces,
			Revoked:    key.Revoked,
		})
	}
	return &chronos.ListApiKeysResponse{Keys: out}, nil
}

// RevokeApiKey revokes one key by name.
func (h AdminHandler) RevokeApiKey(ctx context.Context, req *chronos.RevokeApiKeyRequest) (*chronos.RevokeApiKeyResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	identity, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("revoke api key: %w", connect.NewError(connect.CodeUnauthenticated, "missing verified identity"))
	}
	if err := identity.RequireSystem("admin"); err != nil {
		return nil, err
	}
	if err := h.Authentication.Revoke(ctx, req.GetName()); err != nil {
		return nil, AuthenticationError(err)
	}
	return &chronos.RevokeApiKeyResponse{}, nil
}

// AddIndexedAttributes is not implemented yet (V02).
func (h AdminHandler) AddIndexedAttributes(_ context.Context, _ *chronos.AddIndexedAttributesRequest) (*chronos.AddIndexedAttributesResponse, error) {
	return nil, fmt.Errorf("add indexed attributes: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// RemoveIndexedAttributes is not implemented yet (V02).
func (h AdminHandler) RemoveIndexedAttributes(_ context.Context, _ *chronos.RemoveIndexedAttributesRequest) (*chronos.RemoveIndexedAttributesResponse, error) {
	return nil, fmt.Errorf("remove indexed attributes: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListIndexedAttributes is not implemented yet (V02).
func (h AdminHandler) ListIndexedAttributes(_ context.Context, _ *chronos.ListIndexedAttributesRequest) (*chronos.ListIndexedAttributesResponse, error) {
	return nil, fmt.Errorf("list indexed attributes: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetClusterInfo is not implemented yet (cluster info lands later).
func (h AdminHandler) GetClusterInfo(_ context.Context, _ *chronos.GetClusterInfoRequest) (*chronos.GetClusterInfoResponse, error) {
	return nil, fmt.Errorf("get cluster info: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListClusters is not implemented yet.
func (h AdminHandler) ListClusters(_ context.Context, _ *chronos.ListClustersRequest) (*chronos.ListClustersResponse, error) {
	return nil, fmt.Errorf("list clusters: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// AddOrUpdateRemoteCluster is not implemented yet.
func (h AdminHandler) AddOrUpdateRemoteCluster(_ context.Context, _ *chronos.AddOrUpdateRemoteClusterRequest) (*chronos.AddOrUpdateRemoteClusterResponse, error) {
	return nil, fmt.Errorf("add or update remote cluster: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// RemoveRemoteCluster is not implemented yet.
func (h AdminHandler) RemoveRemoteCluster(_ context.Context, _ *chronos.RemoveRemoteClusterRequest) (*chronos.RemoveRemoteClusterResponse, error) {
	return nil, fmt.Errorf("remove remote cluster: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetReplicationMessages is not implemented yet.
func (h AdminHandler) GetReplicationMessages(_ context.Context, _ *chronos.GetReplicationMessagesRequest) (*chronos.GetReplicationMessagesResponse, error) {
	return nil, fmt.Errorf("get replication messages: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListOverrides is not implemented yet (D01).
func (h AdminHandler) ListOverrides(_ context.Context, _ *chronos.ListOverridesRequest) (*chronos.ListOverridesResponse, error) {
	return nil, fmt.Errorf("list overrides: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetOverride is not implemented yet (D01).
func (h AdminHandler) GetOverride(_ context.Context, _ *chronos.GetOverrideRequest) (*chronos.GetOverrideResponse, error) {
	return nil, fmt.Errorf("get override: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// SetOverride is not implemented yet (D01).
func (h AdminHandler) SetOverride(_ context.Context, _ *chronos.SetOverrideRequest) (*chronos.SetOverrideResponse, error) {
	return nil, fmt.Errorf("set override: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DeleteOverride is not implemented yet (D01).
func (h AdminHandler) DeleteOverride(_ context.Context, _ *chronos.DeleteOverrideRequest) (*chronos.DeleteOverrideResponse, error) {
	return nil, fmt.Errorf("delete override: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetQuota is not implemented yet.
func (h AdminHandler) GetQuota(_ context.Context, _ *chronos.GetQuotaRequest) (*chronos.GetQuotaResponse, error) {
	return nil, fmt.Errorf("get quota: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// SetQuota is not implemented yet.
func (h AdminHandler) SetQuota(_ context.Context, _ *chronos.SetQuotaRequest) (*chronos.SetQuotaResponse, error) {
	return nil, fmt.Errorf("set quota: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// AuthenticationError translates authentication sentinels to wire codes.
func AuthenticationError(err error) error {
	switch {
	case errors.Is(err, authentication.ErrInvalidRole), errors.Is(err, authentication.ErrInvalidKey):
		return connect.NewError(connect.CodeInvalidArgument, "invalid api key request")
	case errors.Is(err, authentication.ErrForbidden):
		return WithDetail(connect.NewError(connect.CodePermissionDenied, PermissionDenialReason), &chronos.PermissionDeniedFailure{Reason: PermissionDenialReason})
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
