package execution

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
)

// SyncCatalog is the shared tail every state transition ends
// with (section 5/7.1): lock the catalog row for (namespace, run)
// and
// applies history counters, the transition bump, and an optional
// terminal status/close time, in the caller's transaction.
func (s *Service) SyncCatalog(ctx context.Context, txn CatalogStore, key CatalogKey, historyLength, historyBytes int64, closeStatus string, closeTime *time.Time) error {
	catalog, err := txn.LockCatalog(ctx, key)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return fmt.Errorf("execution: catalog row missing for %s/%s: %w", key.NamespaceID, key.RunID.String(), persistence.ErrNoRows)
		}
		return fmt.Errorf("execution: lock catalog: %w", err)
	}
	catalog.HistoryLength = &historyLength
	catalog.HistorySizeBytes = &historyBytes
	transitions := int64(1)
	if catalog.StateTransitionCount != nil {
		transitions = *catalog.StateTransitionCount + 1
	}
	catalog.StateTransitionCount = &transitions
	if closeStatus != "" {
		catalog.Status = closeStatus
		catalog.CloseTime = closeTime
	}
	if err := txn.UpdateCatalog(ctx, &catalog); err != nil {
		return fmt.Errorf("execution: update catalog: %w", err)
	}
	return nil
}
