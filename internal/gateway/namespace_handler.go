package gateway

import (
	"context"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
)

// NamespaceAdmin is the gateway's consumer-declared administration
// port (section 18.2): the namespace operations the handler serves.
// SecondsPerDay converts retention days to seconds.
const SecondsPerDay = 24 * 60 * 60

// NamespaceAdmin is the gateway's consumer-declared namespace port (section 18.2).
type NamespaceAdmin interface {
	RegisterNamespace(ctx context.Context, in administration.RegisterRequest) (uuid.UUID, error)
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
	ListNamespaces(ctx context.Context, prefix string, limit int32) ([]administration.Namespace, error)
	UpdateNamespace(ctx context.Context, name, description string) error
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
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("admin"); err != nil {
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
		return nil, AdminError(err)
	}
	return &chronos.RegisterNamespaceResponse{Id: namespaceID.String(), Name: req.GetName()}, nil
}

// DescribeNamespace describes one namespace.
func (h NamespaceHandler) DescribeNamespace(ctx context.Context, req *chronos.DescribeNamespaceRequest) (*chronos.DescribeNamespaceResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("read"); err != nil {
		return nil, err
	}
	name := req.GetName()
	if name == "" {
		// id lookup lands with the describe-by-id surface; name is
		// the M1 path.
		return nil, connect.NewError(connect.CodeInvalidArgument, "name is required")
	}
	ns, err := h.Admin.DescribeNamespace(ctx, name)
	if err != nil {
		return nil, AdminError(err)
	}
	return &chronos.DescribeNamespaceResponse{NamespaceInfo: h.Info(ns)}, nil
}

// ListNamespaces lists namespaces; cluster-scoped (system role only).
func (h NamespaceHandler) ListNamespaces(ctx context.Context, req *chronos.ListNamespacesRequest) (*chronos.ListNamespacesResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("admin"); err != nil {
		return nil, err
	}
	limit := req.GetPageSize()
	if limit <= 0 {
		limit = 100
	}
	rows, err := h.Admin.ListNamespaces(ctx, "", limit)
	if err != nil {
		return nil, AdminError(err)
	}
	out := make([]*chronos.NamespaceInfo, 0, len(rows))
	for _, ns := range rows {
		out = append(out, h.Info(ns))
	}
	return &chronos.ListNamespacesResponse{Namespaces: out}, nil
}

// UpdateNamespace updates a namespace description.
func (h NamespaceHandler) UpdateNamespace(ctx context.Context, req *chronos.UpdateNamespaceRequest) (*chronos.UpdateNamespaceResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("admin"); err != nil {
		return nil, err
	}
	if err := h.Admin.UpdateNamespace(ctx, req.GetName(), req.GetDescription()); err != nil {
		return nil, AdminError(err)
	}
	return &chronos.UpdateNamespaceResponse{}, nil
}

// DeprecateNamespace marks a namespace deprecated.
func (h NamespaceHandler) DeprecateNamespace(ctx context.Context, req *chronos.DeprecateNamespaceRequest) (*chronos.DeprecateNamespaceResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("admin"); err != nil {
		return nil, err
	}
	if err := h.Admin.DeprecateNamespace(ctx, req.GetName()); err != nil {
		return nil, AdminError(err)
	}
	return &chronos.DeprecateNamespaceResponse{}, nil
}

// DeleteNamespace marks a namespace deleted; confirm is required.
func (h NamespaceHandler) DeleteNamespace(ctx context.Context, req *chronos.DeleteNamespaceRequest) (*chronos.DeleteNamespaceResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireSystem("admin"); err != nil {
		return nil, err
	}
	if err := h.Admin.DeleteNamespace(ctx, req.GetName(), req.GetConfirm()); err != nil {
		return nil, AdminError(err)
	}
	return &chronos.DeleteNamespaceResponse{}, nil
}

// FailoverNamespace is not implemented yet (replication lands later).
func (h NamespaceHandler) FailoverNamespace(_ context.Context, _ *chronos.FailoverNamespaceRequest) (*chronos.FailoverNamespaceResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// SoftDeleteNamespace is not implemented yet (N09).
func (h NamespaceHandler) SoftDeleteNamespace(_ context.Context, _ *chronos.SoftDeleteNamespaceRequest) (*chronos.SoftDeleteNamespaceResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// RestoreNamespace is not implemented yet (N09).
func (h NamespaceHandler) RestoreNamespace(_ context.Context, _ *chronos.RestoreNamespaceRequest) (*chronos.RestoreNamespaceResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// DescribeNamespaceRestore is not implemented yet (N09).
func (h NamespaceHandler) DescribeNamespaceRestore(_ context.Context, _ *chronos.DescribeNamespaceRestoreRequest) (*chronos.DescribeNamespaceRestoreResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// Info translates one administration view to the wire shape.
func (h NamespaceHandler) Info(namespace administration.Namespace) *chronos.NamespaceInfo {
	return &chronos.NamespaceInfo{
		Id: namespace.ID.String(), Name: namespace.Name, State: namespace.State,
		RetentionDays:    namespace.RetentionSeconds / SecondsPerDay,
		RetentionSeconds: namespace.RetentionSeconds,
		Description:      namespace.Description, IsGlobal: namespace.IsGlobal,
		ActiveCluster: namespace.ActiveCluster, Data: namespace.Data,
	}
}
