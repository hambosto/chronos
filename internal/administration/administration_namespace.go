package administration

import (
	"cmp"
	"context"
	"fmt"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/settings"
)

// RegisterNamespace creates a namespace with a UUIDv7 id minted here
// (section 18.6: IDs at the edges). Retention 0 selects the 72h
// default; explicit values below the local/global floors are rejected.
func (s *Service) RegisterNamespace(ctx context.Context, req RegisterRequest) (uuid.UUID, error) {
	if ctx == nil {
		return uuid.UUID{}, ErrNilContext
	}
	if req.Name == "" {
		return uuid.UUID{}, ErrInvalidName
	}
	limits := settings.Defaults()
	if verdict := limits.CheckIdentifier(len(req.Name)); verdict.Level == settings.LevelError {
		return uuid.UUID{}, fmt.Errorf("administration: %s: %w", verdict.Cause, ErrInvalidName)
	}
	retention := req.RetentionSeconds
	retention = cmp.Or(retention, DefaultRetentionSeconds)
	if retention < 0 {
		return uuid.UUID{}, ErrInvalidRetention
	}
	minimum := int64(MinRetentionLocalSeconds)
	if req.IsGlobal {
		minimum = MinRetentionGlobalSeconds
	}
	if retention < minimum {
		return uuid.UUID{}, ErrInvalidRetention
	}
	if _, err := safecast.Convert[int64](retention); err != nil {
		return uuid.UUID{}, fmt.Errorf("administration: retention overflow: %w", err)
	}
	newID := uuid.NewV7()
	namespace := Namespace{
		ID:               newID,
		Name:             req.Name,
		State:            StateRegistered,
		RetentionSeconds: retention,
		Description:      req.Description,
		IsGlobal:         req.IsGlobal,
		ActiveCluster:    req.ActiveCluster,
		Data:             req.Data,
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		return tx.InsertNamespace(ctx, &InsertNamespace{
			Namespace: namespace,
			CreatedAt: tx.Now(),
		})
	})
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("administration: register namespace: %w", err)
	}
	return newID, nil
}

// DescribeNamespace returns one namespace by name, including
// deleted rows (upstream DescribeNamespace is allowed on
// DELETED; errordetails DELETED forbidden-for-most but allowed
// for DescribeNamespace). Workflow-API resolution stays strict
// via the persistence NamespaceID resolver (deleted /
// soft-deleted do not resolve) and the gateway start gate.
func (s *Service) DescribeNamespace(ctx context.Context, name string) (Namespace, error) {
	if ctx == nil {
		return Namespace{}, ErrNilContext
	}
	var out Namespace
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		row, err := tx.NamespaceByName(ctx, name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		out = row
		return nil
	})
	if err != nil {
		return Namespace{}, fmt.Errorf("administration: describe namespace: %w", err)
	}
	return out, nil
}

// DescribeNamespaceByID returns one namespace by ID, including
// deleted rows (see DescribeNamespace).
func (s *Service) DescribeNamespaceByID(ctx context.Context, namespaceID uuid.UUID) (Namespace, error) {
	if ctx == nil {
		return Namespace{}, ErrNilContext
	}
	var out Namespace
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		row, err := tx.NamespaceByID(ctx, namespaceID)
		if err != nil {
			return fmt.Errorf("administration: namespace by id: %w", err)
		}
		out = row
		return nil
	})
	if err != nil {
		return Namespace{}, fmt.Errorf("administration: describe namespace by id: %w", err)
	}
	return out, nil
}

// ListNamespaces returns namespaces in name order.
func (s *Service) ListNamespaces(ctx context.Context, prefix string, limit int32) ([]Namespace, error) {
	return s.ListNamespacesAfter(ctx, prefix, limit, "")
}

// ListNamespacesAfter returns one keyset page of namespaces
// strictly after afterName (opaque cursor is the name itself;
// §8 pagination capped at 1,000).
func (s *Service) ListNamespacesAfter(ctx context.Context, prefix string, limit int32, afterName string, includeDeleted ...bool) ([]Namespace, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}
	var out []Namespace
	includeDeletedFlag := len(includeDeleted) > 0 && includeDeleted[0]
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		rows, err := tx.ListNamespaces(ctx, ListNamespacesQuery{
			Prefix:         prefix,
			Limit:          limit,
			NameAfter:      afterName,
			IncludeDeleted: includeDeletedFlag,
		})
		if err != nil {
			return fmt.Errorf("administration: list namespaces: %w", err)
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("administration: list namespaces: %w", err)
	}
	return out, nil
}

// UpdateNamespace updates the description by name; deleted namespaces
// cannot be updated. Retained for the description-only callers.
func (s *Service) UpdateNamespace(ctx context.Context, name, description string) error {
	_, err := s.UpdateNamespaceFull(ctx, UpdateRequest{
		Data:             nil,
		Name:             name,
		Description:      &description,
		ActiveCluster:    nil,
		RetentionSeconds: nil,
		IsGlobal:         nil,
	})
	return err
}

// UpdateNamespaceFull applies the optional-field update and
// returns the updated row: active_cluster set with any other
// field is rejected; retention floors apply when set; deleted
// namespaces cannot be updated.
func (s *Service) UpdateNamespaceFull(ctx context.Context, req UpdateRequest) (Namespace, error) {
	if ctx == nil {
		return Namespace{}, ErrNilContext
	}
	if req.ActiveCluster != nil && (req.Description != nil || req.RetentionSeconds != nil || req.IsGlobal != nil || req.Data != nil) {
		return Namespace{}, fmt.Errorf("administration: active_cluster cannot be combined with other updates: %w", ErrInvalidName)
	}
	if req.RetentionSeconds != nil {
		minimum := int64(MinRetentionLocalSeconds)
		if req.IsGlobal != nil && *req.IsGlobal {
			minimum = MinRetentionGlobalSeconds
		}
		if *req.RetentionSeconds < minimum {
			return Namespace{}, ErrInvalidRetention
		}
	}
	var out Namespace
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.NamespaceByName(ctx, req.Name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		if row.State == StateDeleted {
			return ErrNamespaceNotFound
		}
		if req.Description != nil {
			row.Description = *req.Description
		}
		if req.RetentionSeconds != nil {
			row.RetentionSeconds = *req.RetentionSeconds
		}
		if req.IsGlobal != nil {
			row.IsGlobal = *req.IsGlobal
		}
		if req.ActiveCluster != nil {
			row.ActiveCluster = *req.ActiveCluster
		}
		if req.Data != nil {
			row.Data = req.Data
		}
		if err := txn.UpdateNamespace(ctx, &row); err != nil {
			return fmt.Errorf("administration: update namespace row: %w", err)
		}
		out = row
		return nil
	})
	if err != nil {
		return Namespace{}, fmt.Errorf("administration: update namespace: %w", err)
	}
	return out, nil
}

// DeprecateNamespace marks a namespace deprecated; deleted namespaces
// cannot be deprecated.
func (s *Service) DeprecateNamespace(ctx context.Context, name string) error {
	if ctx == nil {
		return ErrNilContext
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.NamespaceByName(ctx, name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		if row.State == StateDeleted {
			return ErrNamespaceNotFound
		}
		row.State = "deprecated"
		return txn.UpdateNamespace(ctx, &row)
	})
	if err != nil {
		return fmt.Errorf("administration: deprecate namespace: %w", err)
	}
	return nil
}

// DeleteNamespace marks a namespace deleted (async purge is a
// background job; confirm=true is required, DECISIONS section 58 A2).
// Re-deleting a deleting namespace is idempotent success.
func (s *Service) DeleteNamespace(ctx context.Context, name string, confirm bool) error {
	if ctx == nil {
		return fmt.Errorf("delete namespace: %w", ErrNilContext)
	}
	if !confirm {
		return ErrDeleteNotConfirmed
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.NamespaceByName(ctx, name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		if row.State == StateDeleted {
			return nil
		}
		row.State = StateDeleted
		return txn.UpdateNamespace(ctx, &row)
	})
	if err != nil {
		return fmt.Errorf("administration: delete namespace: %w", err)
	}
	return nil
}
