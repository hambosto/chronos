package repository

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// History delegates (section 18.2): the dense-history and wakeup
// methods of the execution slice's Transaction, each delegating
// 1:1 to the history or queue repository bound to this
// transaction.

// AppendEvents appends history events inside the caller's transaction.
func (r Repositories) AppendEvents(ctx context.Context, events []execution.Event) error {
	if err := r.History.AppendEvents(ctx, events); err != nil {
		return fmt.Errorf("repository: append events: %w", err)
	}
	return nil
}

// NotifyTasks issues the in-transaction chronos_tasks wakeup.
func (r Repositories) NotifyTasks(ctx context.Context, payload string) error {
	if err := r.TaskQueues.Notify(ctx, payload); err != nil {
		return fmt.Errorf("repository: notify tasks: %w", err)
	}
	return nil
}

// HistoryEvents reads dense history events from fromEventID (I1).
func (r Repositories) HistoryEvents(ctx context.Context, historyQuery execution.HistoryQuery) ([]execution.Event, error) {
	rows, err := r.History.ListEvents(ctx, query.ListHistoryEventsParams{
		NamespaceID: historyQuery.NamespaceID,
		WorkflowID:  historyQuery.WorkflowID,
		RunID:       historyQuery.RunID,
		FromEventID: historyQuery.FromEventID,
		LimitCount:  historyQuery.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("repository: read: %w", err)
	}
	out := make([]execution.Event, 0, len(rows))
	for idx := range rows {
		out = append(out, execution.Event{
			NamespaceID:       rows[idx].NamespaceID,
			WorkflowID:        rows[idx].WorkflowID,
			RunID:             rows[idx].RunID,
			EventID:           rows[idx].EventID,
			Type:              rows[idx].EventType,
			Timestamp:         rows[idx].EventTime,
			Version:           rows[idx].Version,
			Data:              rows[idx].Data,
			EventGroupMarkers: rows[idx].EventGroupMarkers,
			Principal:         rows[idx].Principal,
		})
	}
	return out, nil
}
