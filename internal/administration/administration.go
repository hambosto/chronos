// Package administration holds ordinary admin/operator application
// operations used by the API and CLI (section 17.1): namespace
// lifecycle today. Handlers stay thin; state transitions live here
// behind the persistence bundle's single transaction site.
package administration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/settings"
)

// Namespace lifecycle states (section 7.13).
const (
	StateRegistered = "registered"
	StateDeleted    = "deleted"
)

// ErrNamespaceNotFound reports an unknown namespace name or id.
var ErrNamespaceNotFound = errors.New("administration: namespace not found")

// ErrNamespaceExists reports a duplicate namespace name.
var ErrNamespaceExists = errors.New("administration: namespace already exists")

// ErrInvalidRetention reports a retention outside the allowed range.
var ErrInvalidRetention = errors.New("administration: retention must be at least 1h (local) or 24h (global), and non-zero")

// ErrDeleteNotConfirmed reports a namespace delete without confirm=true.
var ErrDeleteNotConfirmed = errors.New("administration: namespace delete requires confirm=true")

// ErrNilContext reports a nil context (section 18.3).
var ErrNilContext = errors.New("administration: context must not be nil")

// ErrInvalidName reports an empty or over-long namespace name.
var ErrInvalidName = errors.New("administration: invalid namespace name")

// Retention bounds (Appendix A): default 72h, minimum 1h local / 24h global.
const (
	DefaultRetentionSeconds   = 72 * 60 * 60
	MinRetentionLocalSeconds  = 60 * 60
	MinRetentionGlobalSeconds = 24 * 60 * 60
)

// Namespace is the administration view of a namespace row.
type Namespace struct {
	Data             map[string]string
	Name             string
	State            string
	Description      string
	ActiveCluster    string
	RetentionSeconds int64
	ID               uuid.UUID
	IsGlobal         bool
}

// RegisterRequest carries one namespace registration. RetentionSeconds
// 0 means the Appendix A default (72h).
type RegisterRequest struct {
	Data             map[string]string
	Name             string
	Description      string
	ActiveCluster    string
	RetentionSeconds int64
	IsGlobal         bool
}

// Service is the namespace administration service (section 17.1). It
// holds no state beyond its persistence port; every operation is one
// transaction stamped by the database (section 18.6).
type Service struct {
	persistence Persistence
}

// New constructs the administration service over its persistence port.
func New(persistence Persistence) *Service {
	return &Service{persistence: persistence}
}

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
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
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

// DescribeNamespace returns one namespace by name; deleted namespaces
// do not describe.
func (s *Service) DescribeNamespace(ctx context.Context, name string) (Namespace, error) {
	if ctx == nil {
		return Namespace{}, ErrNilContext
	}
	var out Namespace
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.NamespaceByName(ctx, name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		if row.State == StateDeleted {
			return ErrNamespaceNotFound
		}
		out = row
		return nil
	})
	if err != nil {
		return Namespace{}, fmt.Errorf("administration: describe namespace: %w", err)
	}
	return out, nil
}

// ListNamespaces returns namespaces in name order.
func (s *Service) ListNamespaces(ctx context.Context, prefix string, limit int32) ([]Namespace, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if limit <= 0 {
		limit = 100
	}
	var out []Namespace
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		rows, err := tx.ListNamespaces(ctx, ListNamespacesQuery{
			Prefix: prefix,
			Limit:  limit,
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
// cannot be updated.
func (s *Service) UpdateNamespace(ctx context.Context, name, description string) error {
	if ctx == nil {
		return ErrNilContext
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Tx) error {
		row, err := txn.NamespaceByName(ctx, name)
		if err != nil {
			return fmt.Errorf("administration: namespace by name: %w", err)
		}
		if row.State == StateDeleted {
			return ErrNamespaceNotFound
		}
		row.Description = description
		return txn.UpdateNamespace(ctx, &row)
	})
	if err != nil {
		return fmt.Errorf("administration: update namespace: %w", err)
	}
	return nil
}

// DeprecateNamespace marks a namespace deprecated; deleted namespaces
// cannot be deprecated.
func (s *Service) DeprecateNamespace(ctx context.Context, name string) error {
	if ctx == nil {
		return ErrNilContext
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Tx) error {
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
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Tx) error {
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
