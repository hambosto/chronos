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
		NamespaceID: in.NamespaceID, RunID: in.RunID,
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
func (r Repository) InsertRow(ctx context.Context, in execution.Catalog) error {
	if err := r.q.InsertCatalog(ctx, query.InsertCatalogParams{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		Kind: in.Kind, WorkflowType: in.WorkflowType, ActivityID: in.ActivityID,
		ActivityType: in.ActivityType, Status: in.Status, TaskQueue: in.TaskQueue,
		Paused: in.Paused, ExecutionTime: in.ExecutionTime, StartTime: in.StartTime,
		CloseTime: in.CloseTime, HistoryLength: in.HistoryLength,
		HistorySizeBytes: in.HistorySizeBytes, StateTransitionCount: in.StateTransitionCount,
		ParentWorkflowID: in.ParentWorkflowID, ParentRunID: in.ParentRunID,
		RootWorkflowID: in.RootWorkflowID, RootRunID: in.RootRunID,
		Annotations: in.Annotations, IndexedAttributes: in.IndexedAttributes,
		Principal: in.Principal, ReleaseName: in.ReleaseName, Build: in.Build,
		UsedBuilds: in.UsedBuilds, VersioningBehavior: in.VersioningBehavior,
		BatchNamespace: in.BatchNamespace, BatchUser: in.BatchUser,
		ExternalPayloadCount:     in.ExternalPayloadCount,
		ExternalPayloadSizeBytes: in.ExternalPayloadSize,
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
func (r Repository) UpdateRow(ctx context.Context, in execution.Catalog) error {
	n, err := r.q.UpdateCatalog(ctx, query.UpdateCatalogParams{
		Status: in.Status, Paused: in.Paused, CloseTime: in.CloseTime,
		HistoryLength: in.HistoryLength, HistorySizeBytes: in.HistorySizeBytes,
		StateTransitionCount: in.StateTransitionCount, Annotations: in.Annotations,
		IndexedAttributes: in.IndexedAttributes, Principal: in.Principal,
		NamespaceID: in.NamespaceID, RunID: in.RunID,
	})
	if err != nil {
		return fmt.Errorf("catalog: update: %w", err)
	}
	if n == 0 {
		return persistence.ErrNoRows
	}
	return nil
}
