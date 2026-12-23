package execution

import (
	"context"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// GetHistory returns dense history events (I1) from fromEventID.
// now is the caller-supplied database timestamp (section 18.6).
func (s *Service) GetHistory(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, fromEventID int64, limit int32) ([]persistence.Event, error) {
	if ctx == nil {
		return nil, persistence.ErrNilContext
	}
	return s.store.History(ctx, now, namespaceID, workflowID, runID, fromEventID, limit)
}
