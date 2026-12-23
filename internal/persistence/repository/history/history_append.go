package history

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// ListEvents reads dense history events from fromEventID (I1).
func (r Repository) ListEvents(ctx context.Context, params query.ListHistoryEventsParams) ([]query.HistoryEvent, error) {
	rows, err := r.q.ListHistoryEvents(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("history: list events: %w", err)
	}
	return rows, nil
}

// AppendEvents appends history events inside the caller's transaction.
//
// history_append.go owns only append mechanics (section 18.1).
func (r Repository) AppendEvents(ctx context.Context, events []persistence.Event) error {
	for _, event := range events {
		row := query.AppendHistoryEventParams{
			NamespaceID:       event.NamespaceID,
			WorkflowID:        event.WorkflowID,
			RunID:             event.RunID,
			EventID:           event.EventID,
			EventTime:         event.Timestamp,
			EventType:         event.Type,
			Version:           event.Version,
			Data:              event.Data,
			EventGroupMarkers: event.EventGroupMarkers,
			Principal:         event.Principal,
		}
		if err := r.q.AppendHistoryEvent(ctx, row); err != nil {
			return fmt.Errorf("history: append event %d: %w", event.EventID, err)
		}
	}
	return nil
}
