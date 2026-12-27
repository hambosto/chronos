package gateway

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
)

// SecondsPerDay converts retention days to seconds.
const SecondsPerDay = 24 * 60 * 60

// DefaultNamespacePageSize / MaxNamespacePageSize bound one
// namespace list page (§8 pagination cap 1,000).
const (
	DefaultNamespacePageSize = 100
	MaxNamespacePageSize     = 1000
)

// NamespaceAdmin is the gateway's consumer-declared namespace port (section 18.2).
type NamespaceAdmin interface {
	RegisterNamespace(ctx context.Context, in administration.RegisterRequest) (uuid.UUID, error)
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
	DescribeNamespaceByID(ctx context.Context, id uuid.UUID) (administration.Namespace, error)
	ListNamespaces(ctx context.Context, prefix string, limit int32) ([]administration.Namespace, error)
	ListNamespacesAfter(ctx context.Context, prefix string, limit int32, afterName string, includeDeleted ...bool) ([]administration.Namespace, error)
	UpdateNamespaceFull(ctx context.Context, in administration.UpdateRequest) (administration.Namespace, error)
	DeprecateNamespace(ctx context.Context, name string) error
	DeleteNamespace(ctx context.Context, name string, confirm bool) error
}

// NamespaceHandler implements the generated NamespaceServiceHandler:
// thin translation between wire requests and administration calls.
type NamespaceHandler struct {
	Admin NamespaceAdmin
}

// RegisterNamespace creates a namespace; requires admin in scope.
func (h NamespaceHandler) RegisterNamespace(ctx context.Context, req *chronos.RegisterNamespaceRequest) (*chronos.RegisterNamespaceResponse, error) {
	if err := RequireSystemKey(ctx, "admin", "register namespace"); err != nil {
		return nil, err
	}
	retentionSeconds := req.GetRetentionSeconds()
	if retentionSeconds == 0 && req.GetRetentionDays() > 0 {
		retentionSeconds = req.GetRetentionDays() * SecondsPerDay
	}
	namespaceID, err := h.Admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             req.GetName(),
		Description:      req.GetDescription(),
		RetentionSeconds: retentionSeconds,
		IsGlobal:         req.GetIsGlobal(),
		ActiveCluster:    req.GetActiveCluster(),
		Data:             req.GetData(),
	})
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	return &chronos.RegisterNamespaceResponse{
		Id:   namespaceID.String(),
		Name: req.GetName(),
	}, nil
}

// DescribeNamespace describes one namespace.
func (h NamespaceHandler) DescribeNamespace(ctx context.Context, req *chronos.DescribeNamespaceRequest) (*chronos.DescribeNamespaceResponse, error) {
	if err := RequireSystemKey(ctx, "read", "describe namespace"); err != nil {
		return nil, err
	}
	// Both name and id set is ambiguous (upstream
	// errBothNamespaceIDAndNameSet, namespace_validator.go:41).
	if req.GetId() != "" && req.GetName() != "" {
		return nil, fmt.Errorf("describe namespace: %w", connect.NewError(connect.CodeInvalidArgument, "only one of namespace name or id should be set"))
	}
	if req.GetId() != "" {
		id, parseErr := uuid.Parse(req.GetId())
		if parseErr != nil {
			return nil, fmt.Errorf("describe namespace: %w", connect.NewError(connect.CodeInvalidArgument, "invalid id"))
		}
		namespace, err := h.Admin.DescribeNamespaceByID(ctx, id)
		if err != nil {
			return nil, AdminError(ctx, err)
		}
		return &chronos.DescribeNamespaceResponse{NamespaceInfo: h.Info(&namespace)}, nil
	}
	name := req.GetName()
	if name == "" {
		return nil, fmt.Errorf("describe namespace: %w", connect.NewError(connect.CodeInvalidArgument, "name or id is required"))
	}
	namespace, err := h.Admin.DescribeNamespace(ctx, name)
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	return &chronos.DescribeNamespaceResponse{NamespaceInfo: h.Info(&namespace)}, nil
}

// ListNamespaces lists namespaces; cluster-scoped (system role
// only). page_token is the opaque keyset cursor (last returned
// name); page_size is capped at 1,000 (§8).
func (h NamespaceHandler) ListNamespaces(ctx context.Context, req *chronos.ListNamespacesRequest) (*chronos.ListNamespacesResponse, error) {
	if err := RequireSystemKey(ctx, "admin", "list namespaces"); err != nil {
		return nil, err
	}
	limit := req.GetPageSize()
	if limit <= 0 {
		limit = DefaultNamespacePageSize
	}
	if limit > MaxNamespacePageSize {
		limit = MaxNamespacePageSize
	}
	rows, err := h.Admin.ListNamespacesAfter(ctx, "", limit+1, req.GetPageToken(), req.GetIncludeDeleted())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	nextToken := ""
	if len(rows) > int(limit) {
		rows = rows[:limit]
		nextToken = rows[len(rows)-1].Name
	}
	out := make([]*chronos.NamespaceInfo, 0, len(rows))
	for idx := range rows {
		out = append(out, h.Info(&rows[idx]))
	}
	return &chronos.ListNamespacesResponse{
		Namespaces:    out,
		NextPageToken: nextToken,
	}, nil
}

// UpdateNamespace updates a namespace's optional fields and
// returns the updated info.
func (h NamespaceHandler) UpdateNamespace(ctx context.Context, req *chronos.UpdateNamespaceRequest) (*chronos.UpdateNamespaceResponse, error) {
	if err := RequireSystemKey(ctx, "admin", "update namespace"); err != nil {
		return nil, err
	}
	updateReq := administration.UpdateRequest{
		Data:             nil,
		Name:             req.GetName(),
		Description:      nil,
		ActiveCluster:    nil,
		RetentionSeconds: nil,
		IsGlobal:         nil,
	}
	if req.GetDescription() != "" {
		description := req.GetDescription()
		updateReq.Description = &description
	}
	if req.RetentionDays != nil {
		seconds := req.GetRetentionDays() * SecondsPerDay
		updateReq.RetentionSeconds = &seconds
	}
	if req.IsGlobal != nil {
		updateReq.IsGlobal = req.IsGlobal
	}
	if req.ActiveCluster != nil {
		updateReq.ActiveCluster = req.ActiveCluster
	}
	if len(req.GetData()) > 0 {
		updateReq.Data = req.GetData()
	}
	updated, err := h.Admin.UpdateNamespaceFull(WithNamespaceName(ctx, req.GetName()), updateReq)
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	return &chronos.UpdateNamespaceResponse{NamespaceInfo: h.Info(&updated)}, nil
}

// DeprecateNamespace marks a namespace deprecated.
func (h NamespaceHandler) DeprecateNamespace(ctx context.Context, req *chronos.DeprecateNamespaceRequest) (*chronos.DeprecateNamespaceResponse, error) {
	if err := RequireSystemKey(ctx, "admin", "deprecate namespace"); err != nil {
		return nil, err
	}
	if err := h.Admin.DeprecateNamespace(ctx, req.GetName()); err != nil {
		return nil, AdminError(ctx, err)
	}
	return &chronos.DeprecateNamespaceResponse{}, nil
}

// DeleteNamespace marks a namespace deleted; confirm is required.
func (h NamespaceHandler) DeleteNamespace(ctx context.Context, req *chronos.DeleteNamespaceRequest) (*chronos.DeleteNamespaceResponse, error) {
	if err := RequireSystemKey(ctx, "admin", "delete namespace"); err != nil {
		return nil, err
	}
	if err := h.Admin.DeleteNamespace(ctx, req.GetName(), req.GetConfirm()); err != nil {
		return nil, AdminError(ctx, err)
	}
	return &chronos.DeleteNamespaceResponse{}, nil
}

// FailoverNamespace is not implemented yet (replication lands later).
func (h NamespaceHandler) FailoverNamespace(_ context.Context, _ *chronos.FailoverNamespaceRequest) (*chronos.FailoverNamespaceResponse, error) {
	return nil, fmt.Errorf("failover namespace: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// SoftDeleteNamespace is not implemented yet (N09).
func (h NamespaceHandler) SoftDeleteNamespace(_ context.Context, _ *chronos.SoftDeleteNamespaceRequest) (*chronos.SoftDeleteNamespaceResponse, error) {
	return nil, fmt.Errorf("soft delete namespace: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// RestoreNamespace is not implemented yet (N09).
func (h NamespaceHandler) RestoreNamespace(_ context.Context, _ *chronos.RestoreNamespaceRequest) (*chronos.RestoreNamespaceResponse, error) {
	return nil, fmt.Errorf("restore namespace: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DescribeNamespaceRestore is not implemented yet (N09).
func (h NamespaceHandler) DescribeNamespaceRestore(_ context.Context, _ *chronos.DescribeNamespaceRestoreRequest) (*chronos.DescribeNamespaceRestoreResponse, error) {
	return nil, fmt.Errorf("describe namespace restore: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// Info translates one administration view to the wire shape.
func (h NamespaceHandler) Info(namespace *administration.Namespace) *chronos.NamespaceInfo {
	return &chronos.NamespaceInfo{
		Id:               namespace.ID.String(),
		Name:             namespace.Name,
		State:            namespace.State,
		RetentionDays:    namespace.RetentionSeconds / SecondsPerDay,
		RetentionSeconds: namespace.RetentionSeconds,
		Description:      namespace.Description,
		IsGlobal:         namespace.IsGlobal,
		ActiveCluster:    namespace.ActiveCluster,
		Data:             namespace.Data,
	}
}
