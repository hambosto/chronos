package administration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/internal/settings"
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

// ErrWrongTx reports a transaction function handed a non-bundle Tx.
// The bundle always supplies repository.Repositories; anything else
// is a wiring bug in bootstrap.
var ErrWrongTx = errors.New("administration: wrong transaction type")

// Namespace is the administration view of a namespace row.
type Namespace struct {
	ID            uuid.UUID
	Name          string
	State         string
	RetentionDays int64
	Description   string
	IsGlobal      bool
	ActiveCluster string
	Data          map[string]string
}

// Service is the namespace administration service (section 17.1). It
// holds no state beyond the bundle; every operation is one
// Bundle.Transact call at a caller-supplied database timestamp
// (section 18.6: no wall-clock reads in domain code).
type Service struct {
	bundle *repository.Bundle
}

// New constructs the administration service over the bundle.
func New(bundle *repository.Bundle) *Service {
	return &Service{bundle: bundle}
}

// RegisterNamespace creates a namespace with a UUIDv7 id minted here
// (section 18.6: IDs at the edges). Retention 0 is rejected.
func (s *Service) RegisterNamespace(ctx context.Context, now time.Time, name string, retentionDays int64, isGlobal bool, activeCluster string, data map[string]string) (uuid.UUID, error) {
	if ctx == nil {
		return uuid.UUID{}, ErrNilContext
	}
	if retentionDays <= 0 {
		return uuid.UUID{}, ErrInvalidRetention
	}
	if verdict := settings.Defaults().CheckIdentifier(len(name)); verdict.Level == settings.LevelError {
		return uuid.UUID{}, fmt.Errorf("administration: %s: %w", verdict.Cause, ErrInvalidRetention)
	}
	retention, err := safecast.Convert[int32](retentionDays)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("administration: retention overflow: %w", err)
	}
	id := uuid.NewV7()
	var dataJSON []byte
	if data != nil {
		var err error
		dataJSON, err = json.Marshal(data)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("administration: marshal data: %w", err)
		}
	}
	err = s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		return repos.Namespaces.Insert(ctx, namespace.InsertParams{
			ID: id, Name: name, RetentionDays: retention,
			IsGlobal: isGlobal, ActiveCluster: activeCluster,
			Data: dataJSON, Now: now,
		})
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	return id, nil
}

// DescribeNamespace returns one namespace by name.
func (s *Service) DescribeNamespace(ctx context.Context, now time.Time, name string) (Namespace, error) {
	if ctx == nil {
		return Namespace{}, ErrNilContext
	}
	var out Namespace
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		row, err := repos.Namespaces.GetByName(ctx, name)
		if err != nil || row.State == "deleted" {
			return ErrNamespaceNotFound
		}
		out = Namespace{
			ID: row.ID, Name: row.Name, State: row.State,
			RetentionDays: int64(row.RetentionDays),
			IsGlobal:      row.IsGlobal,
		}
		if row.Description != nil {
			out.Description = *row.Description
		}
		if row.ActiveCluster != nil {
			out.ActiveCluster = *row.ActiveCluster
		}
		if row.Archival != nil {
			// archival is the JSONB data map carrier in this slice.
			if err := json.Unmarshal(row.Archival, &out.Data); err != nil {
				return fmt.Errorf("administration: decode data: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Namespace{}, err
	}
	return out, nil
}

// ListNamespaces returns namespaces in name order.
func (s *Service) ListNamespaces(ctx context.Context, now time.Time, prefix string, limit int32) ([]Namespace, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	if limit <= 0 {
		limit = 100
	}
	var out []Namespace
	err := s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		rows, err := repos.Namespaces.List(ctx, prefix, 0, limit)
		if err != nil {
			return fmt.Errorf("administration: list namespaces: %w", err)
		}
		out = make([]Namespace, 0, len(rows))
		for _, row := range rows {
			out = append(out, Namespace{
				ID: row.ID, Name: row.Name, State: row.State,
				RetentionDays: int64(row.RetentionDays),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateNamespace updates the description by name.
func (s *Service) UpdateNamespace(ctx context.Context, now time.Time, name, description string) error {
	if ctx == nil {
		return ErrNilContext
	}
	return s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		row, err := repos.Namespaces.GetByName(ctx, name)
		if err != nil {
			return ErrNamespaceNotFound
		}
		return repos.Namespaces.Update(ctx, query.UpdateNamespaceParams{
			RetentionDays: row.RetentionDays, Description: &description,
			IsGlobal: row.IsGlobal, ActiveCluster: row.ActiveCluster,
			Archival: row.Archival, State: row.State,
			RestoreRecord:                 row.RestoreRecord,
			CapabilityOverrides:           row.CapabilityOverrides,
			CustomIndexedAttributeAliases: row.CustomIndexedAttributeAliases,
			ID:                            row.ID,
		})
	})
}

// DeprecateNamespace marks a namespace deprecated.
func (s *Service) DeprecateNamespace(ctx context.Context, now time.Time, name string) error {
	if ctx == nil {
		return ErrNilContext
	}
	return s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		row, err := repos.Namespaces.GetByName(ctx, name)
		if err != nil {
			return ErrNamespaceNotFound
		}
		return repos.Namespaces.Update(ctx, query.UpdateNamespaceParams{
			RetentionDays: row.RetentionDays, Description: row.Description,
			IsGlobal: row.IsGlobal, ActiveCluster: row.ActiveCluster,
			Archival: row.Archival, State: "deprecated",
			RestoreRecord:                 row.RestoreRecord,
			CapabilityOverrides:           row.CapabilityOverrides,
			CustomIndexedAttributeAliases: row.CustomIndexedAttributeAliases,
			ID:                            row.ID,
		})
	})
}

// DeleteNamespace marks a namespace deleted (async purge is a
// background job; confirm=true is required, DECISIONS §58 A2).
// Re-deleting a deleting namespace is idempotent success.
func (s *Service) DeleteNamespace(ctx context.Context, now time.Time, name string, confirm bool) error {
	if ctx == nil {
		return ErrNilContext
	}
	if !confirm {
		return ErrDeleteNotConfirmed
	}
	return s.bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("administration: %w", ErrWrongTx)
		}
		row, err := repos.Namespaces.GetByName(ctx, name)
		if err != nil {
			return ErrNamespaceNotFound
		}
		if row.State == "deleted" {
			return nil
		}
		return repos.Namespaces.Update(ctx, query.UpdateNamespaceParams{
			RetentionDays: row.RetentionDays, Description: row.Description,
			IsGlobal: row.IsGlobal, ActiveCluster: row.ActiveCluster,
			Archival: row.Archival, State: "deleted",
			RestoreRecord:                 row.RestoreRecord,
			CapabilityOverrides:           row.CapabilityOverrides,
			CustomIndexedAttributeAliases: row.CustomIndexedAttributeAliases,
			ID:                            row.ID,
		})
	})
}
