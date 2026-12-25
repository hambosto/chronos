package repository

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// Catalog delegates (section 18.2): the visibility-catalog methods
// of the execution slice's Transaction, each delegating 1:1 to the
// catalog repository bound to this transaction.

// LockCatalog locks one catalog row.
func (r Repositories) LockCatalog(ctx context.Context, in execution.CatalogKey) (execution.Catalog, error) {
	row, err := r.Catalog.Lock(ctx, in)
	if err != nil {
		return execution.Catalog{}, fmt.Errorf("repository: lock catalog: %w", err)
	}
	return r.CatalogRow(&row), nil
}

// InsertCatalog inserts one catalog row inside the transaction.
func (r Repositories) InsertCatalog(ctx context.Context, in *execution.Catalog) error {
	if err := r.Catalog.InsertRow(ctx, in); err != nil {
		return fmt.Errorf("repository: insert catalog: %w", err)
	}
	return nil
}

// UpdateCatalog updates one catalog row inside the transaction.
func (r Repositories) UpdateCatalog(ctx context.Context, in *execution.Catalog) error {
	if err := r.Catalog.UpdateRow(ctx, in); err != nil {
		return fmt.Errorf("repository: update catalog: %w", err)
	}
	return nil
}

// ListIndexedAttributeDefs returns one namespace's registered
// typed attributes (W14 validation input).
func (r Repositories) ListIndexedAttributeDefs(ctx context.Context, in execution.CatalogKey) ([]execution.IndexedAttributeDef, error) {
	rows, err := r.Catalog.ListDefs(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("repository: list attribute defs: %w", err)
	}
	out := make([]execution.IndexedAttributeDef, 0, len(rows))
	for _, row := range rows {
		out = append(out, execution.IndexedAttributeDef{
			Name: row.Name,
			Type: row.Type,
		})
	}
	return out, nil
}

// CatalogRow converts one generated catalog row at the adapter boundary.
func (r Repositories) CatalogRow(row *query.Catalog) execution.Catalog {
	return execution.Catalog{
		NamespaceID:          row.NamespaceID,
		WorkflowID:           row.WorkflowID,
		RunID:                row.RunID,
		Kind:                 row.Kind,
		WorkflowType:         row.WorkflowType,
		ActivityID:           row.ActivityID,
		ActivityType:         row.ActivityType,
		Status:               row.Status,
		TaskQueue:            row.TaskQueue,
		Paused:               row.Paused,
		ExecutionTime:        row.ExecutionTime,
		StartTime:            row.StartTime,
		CloseTime:            row.CloseTime,
		HistoryLength:        row.HistoryLength,
		HistorySizeBytes:     row.HistorySizeBytes,
		StateTransitionCount: row.StateTransitionCount,
		ParentWorkflowID:     row.ParentWorkflowID,
		ParentRunID:          row.ParentRunID,
		RootWorkflowID:       row.RootWorkflowID,
		RootRunID:            row.RootRunID,
		Annotations:          row.Annotations,
		IndexedAttributes:    row.IndexedAttributes,
		Principal:            row.Principal,
		ReleaseName:          row.ReleaseName,
		Build:                row.Build,
		UsedBuilds:           row.UsedBuilds,
		VersioningBehavior:   row.VersioningBehavior,
		BatchNamespace:       row.BatchNamespace,
		BatchUser:            row.BatchUser,
		ExternalPayloadCount: row.ExternalPayloadCount,
		ExternalPayloadSize:  row.ExternalPayloadSizeBytes,
	}
}
