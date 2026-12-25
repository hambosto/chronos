// Package catalog is the catalog repository: strongly consistent
// listing rows written in the same transaction as execution state
// (section 7.11, X07).
package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// Repository is the catalog repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// Lock locks one catalog row for update.
func (r Repository) Lock(ctx context.Context, in execution.CatalogKey) (query.Catalog, error) {
	row, err := r.q.LockCatalog(ctx, query.LockCatalogParams{
		NamespaceID: in.NamespaceID,
		RunID:       in.RunID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Catalog{}, persistence.ErrNoRows
		}
		return query.Catalog{}, fmt.Errorf("catalog: lock: %w", err)
	}
	return row, nil
}

// InsertRow inserts one catalog row from the core domain value
// (same transaction as execution/history/tasks, X07).
func (r Repository) InsertRow(ctx context.Context, req *execution.Catalog) error {
	if err := r.q.InsertCatalog(ctx, query.InsertCatalogParams{
		NamespaceID:              req.NamespaceID,
		WorkflowID:               req.WorkflowID,
		RunID:                    req.RunID,
		Kind:                     req.Kind,
		WorkflowType:             req.WorkflowType,
		ActivityID:               req.ActivityID,
		ActivityType:             req.ActivityType,
		Status:                   req.Status,
		TaskQueue:                req.TaskQueue,
		Paused:                   req.Paused,
		ExecutionTime:            req.ExecutionTime,
		StartTime:                req.StartTime,
		CloseTime:                req.CloseTime,
		HistoryLength:            req.HistoryLength,
		HistorySizeBytes:         req.HistorySizeBytes,
		StateTransitionCount:     req.StateTransitionCount,
		ParentWorkflowID:         req.ParentWorkflowID,
		ParentRunID:              req.ParentRunID,
		RootWorkflowID:           req.RootWorkflowID,
		RootRunID:                req.RootRunID,
		Annotations:              req.Annotations,
		IndexedAttributes:        req.IndexedAttributes,
		Principal:                req.Principal,
		ReleaseName:              req.ReleaseName,
		Build:                    req.Build,
		UsedBuilds:               req.UsedBuilds,
		VersioningBehavior:       req.VersioningBehavior,
		BatchNamespace:           req.BatchNamespace,
		BatchUser:                req.BatchUser,
		ExternalPayloadCount:     req.ExternalPayloadCount,
		ExternalPayloadSizeBytes: req.ExternalPayloadSize,
	}); err != nil {
		return fmt.Errorf("catalog: insert: %w", err)
	}
	return nil
}

// ListDefs returns every indexed-attribute definition
// registered for one namespace (section 7.11, W14).
func (r Repository) ListDefs(ctx context.Context, namespaceID execution.CatalogKey) ([]query.IndexedAttributeDef, error) {
	rows, err := r.q.ListIndexedAttributeDefs(ctx, namespaceID.NamespaceID)
	if err != nil {
		return nil, fmt.Errorf("catalog: list defs: %w", err)
	}
	return rows, nil
}

// UpdateRow updates one catalog row; zero rows affected means the row is gone.
func (r Repository) UpdateRow(ctx context.Context, req *execution.Catalog) error {
	affected, err := r.q.UpdateCatalog(ctx, query.UpdateCatalogParams{
		Status:               req.Status,
		Paused:               req.Paused,
		CloseTime:            req.CloseTime,
		HistoryLength:        req.HistoryLength,
		HistorySizeBytes:     req.HistorySizeBytes,
		StateTransitionCount: req.StateTransitionCount,
		Annotations:          req.Annotations,
		IndexedAttributes:    req.IndexedAttributes,
		Principal:            req.Principal,
		NamespaceID:          req.NamespaceID,
		RunID:                req.RunID,
	})
	if err != nil {
		return fmt.Errorf("catalog: update: %w", err)
	}
	if affected == 0 {
		return persistence.ErrNoRows
	}
	return nil
}
