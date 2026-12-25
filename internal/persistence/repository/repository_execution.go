package repository

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// Repositories implements the execution slice's Tx surface
// (section 18a.3/§18a.6): each method delegates 1:1 to the per-domain
// repository bound to this transaction, translating driver rows to
// execution domain values at this adapter boundary (section 18.2).

// ClaimCurrent inserts the current pointer for our run if absent.
func (r Repositories) ClaimCurrent(ctx context.Context, in *execution.Current) error {
	return r.Executions.ClaimCurrent(ctx, in)
}

// LockCurrent locks the current-execution row for one workflow ID.
func (r Repositories) LockCurrent(ctx context.Context, in execution.CurrentKey) (execution.Current, error) {
	row, err := r.Executions.LockCurrent(ctx, in)
	if err != nil {
		return execution.Current{}, err
	}
	return execution.Current{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		State:       row.State,
		Status:      row.Status,
	}, nil
}

// LockExecution locks one execution row.
func (r Repositories) LockExecution(ctx context.Context, in execution.Key) (execution.Execution, error) {
	row, err := r.Executions.LockExecution(ctx, in)
	if err != nil {
		return execution.Execution{}, err
	}
	return r.ExecutionRow(&row), nil
}

// CurrentRun resolves the current pointer without locking.
func (r Repositories) CurrentRun(ctx context.Context, in execution.CurrentKey) (execution.Current, error) {
	row, err := r.Executions.Current(ctx, in)
	if err != nil {
		return execution.Current{}, err
	}
	return execution.Current{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		State:       row.State,
		Status:      row.Status,
	}, nil
}

// ExecutionSnapshot reads one execution row without locking.
func (r Repositories) ExecutionSnapshot(ctx context.Context, in execution.Key) (execution.Execution, error) {
	row, err := r.Executions.Snapshot(ctx, in)
	if err != nil {
		return execution.Execution{}, err
	}
	return r.ExecutionRow(&row), nil
}

// LockClosedExecutions locks retained closed executions, newest first.
func (r Repositories) LockClosedExecutions(ctx context.Context, in execution.WorkflowKey) ([]execution.Execution, error) {
	rows, err := r.Executions.LockClosedExecutions(ctx, in)
	if err != nil {
		return nil, err
	}
	out := make([]execution.Execution, 0, len(rows))
	for i := range rows {
		out = append(out, r.ExecutionRow(&rows[i]))
	}
	return out, nil
}

// ExecutionByRequestID returns the execution a transport request_id started.
func (r Repositories) ExecutionByRequestID(ctx context.Context, in execution.RequestIDKey) (execution.Execution, error) {
	row, err := r.Executions.GetByRequestID(ctx, in)
	if err != nil {
		return execution.Execution{}, err
	}
	return r.ExecutionRow(&row), nil
}

// InsertExecution inserts one execution row inside the transaction.
func (r Repositories) InsertExecution(ctx context.Context, in *execution.Execution) error {
	return r.Executions.InsertRow(ctx, in)
}

// UpdateExecution applies one CAS execution-state update.
func (r Repositories) UpdateExecution(ctx context.Context, in *execution.Write) error {
	return r.Executions.UpdateState(ctx, in)
}

// UpsertCurrent points current_executions at the given run.
func (r Repositories) UpsertCurrent(ctx context.Context, in *execution.Current) error {
	return r.Executions.UpsertCurrent(ctx, in)
}

// LockCatalog locks one catalog row.
func (r Repositories) LockCatalog(ctx context.Context, in execution.CatalogKey) (execution.Catalog, error) {
	row, err := r.Catalog.Lock(ctx, in)
	if err != nil {
		return execution.Catalog{}, err
	}
	return r.CatalogRow(&row), nil
}

// InsertCatalog inserts one catalog row inside the transaction.
func (r Repositories) InsertCatalog(ctx context.Context, in *execution.Catalog) error {
	return r.Catalog.InsertRow(ctx, in)
}

// UpdateCatalog updates one catalog row inside the transaction.
func (r Repositories) UpdateCatalog(ctx context.Context, in *execution.Catalog) error {
	return r.Catalog.UpdateRow(ctx, in)
}

// ListIndexedAttributeDefs returns one namespace's registered
// typed attributes (W14 validation input).
func (r Repositories) ListIndexedAttributeDefs(ctx context.Context, in execution.CatalogKey) ([]execution.IndexedAttributeDef, error) {
	rows, err := r.Catalog.ListDefs(ctx, in)
	if err != nil {
		return nil, err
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

// DeleteQueueTask deletes one claimed/stale queue row by id.
func (r Repositories) DeleteQueueTask(ctx context.Context, id int64) error {
	return r.TaskQueues.Delete(ctx, id)
}

// InsertQueueTask inserts one queue task inside the transaction.
func (r Repositories) InsertQueueTask(ctx context.Context, in *execution.QueueTask) error {
	return r.TaskQueues.InsertRow(ctx, in)
}

// RecordPoller upserts one poller liveness row inside the transaction.
func (r Repositories) RecordPoller(ctx context.Context, in *execution.PollerKey) error {
	return r.TaskQueues.RecordPoller(ctx, in.NamespaceID, in.Queue, in.Kind, in.Identity, in.At)
}

// RecordQueueEvent appends one queue-stats event inside the transaction.
func (r Repositories) RecordQueueEvent(ctx context.Context, in *execution.QueueEvent) error {
	return r.TaskQueues.RecordEvent(ctx, in.NamespaceID, in.Queue, in.Kind, in.Event, in.At)
}

// ListPollers returns live poller rows inside the transaction.
func (r Repositories) ListPollers(ctx context.Context, in *execution.PollerKey) ([]execution.PollerRow, error) {
	rows, err := r.TaskQueues.ListPollers(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
	if err != nil {
		return nil, err
	}
	out := make([]execution.PollerRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, execution.PollerRow{
			Identity:     row.Identity,
			LastPollAt:   row.LastPollAt,
			LastAccessAt: row.LastAccessAt,
		})
	}
	return out, nil
}

// BacklogStats returns pending count and oldest visible_at.
func (r Repositories) BacklogStats(ctx context.Context, in execution.QueueStatsKey) (int64, time.Time, error) {
	return r.TaskQueues.BacklogStats(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
}

// RateCounts returns 30-second window counts.
func (r Repositories) RateCounts(ctx context.Context, in execution.QueueStatsKey) (map[string]int64, error) {
	return r.TaskQueues.RateCounts(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
}

// DeleteQueueTaskByScheduled deletes one scheduled workflow queue row.
func (r Repositories) DeleteQueueTaskByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	return r.TaskQueues.DeleteByScheduled(ctx, in, scheduledEventID)
}

// LeaseActivityTask renews one claimed activity row's lease inside
// the transaction (execution slice surface).
func (r Repositories) LeaseActivityTask(ctx context.Context, id int64, attempt int32, visibleAt time.Time) error {
	return r.TaskQueues.Lease(ctx, id, attempt, visibleAt)
}

// DeleteActivityQueueTaskByScheduled deletes one activity queue row
// by scheduled event inside the transaction (execution surface).
func (r Repositories) DeleteActivityQueueTaskByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	return r.TaskQueues.DeleteActivityByScheduled(ctx, in, scheduledEventID)
}

// DeleteQueueTasksForRun deletes pending queue tasks for one run.
func (r Repositories) DeleteQueueTasksForRun(ctx context.Context, in execution.Key) error {
	return r.TaskQueues.DeleteForRun(ctx, in)
}

// InsertTimer inserts one timer task inside the transaction.
func (r Repositories) InsertTimer(ctx context.Context, in *execution.Timer) error {
	return r.TaskQueues.InsertTimerRow(ctx, in)
}

// DeleteTimersForRun deletes timer tasks for one run.
func (r Repositories) DeleteTimersForRun(ctx context.Context, in execution.Key) error {
	return r.TaskQueues.DeleteTimersForRun(ctx, in)
}

// ClaimDueTimer claims one due timer inside the transaction
// (execution slice surface).
func (r Repositories) ClaimDueTimer(ctx context.Context, now time.Time) (execution.TimerRow, error) {
	return r.TaskQueues.ClaimDue(ctx, now)
}

// NextTimerWait returns the DB-computed wait until the
// nearest pending claimed-kind timer inside the transaction.
func (r Repositories) NextTimerWait(ctx context.Context) (time.Duration, error) {
	return r.TaskQueues.NextWait(ctx)
}

// DeleteTimerByScheduledKind deletes pending timers of one
// kind for one scheduled event inside the transaction.
func (r Repositories) DeleteTimerByScheduledKind(ctx context.Context, in execution.Key, scheduledEventID int64, kind string) error {
	return r.TaskQueues.DeleteTimerForScheduledKind(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID, kind)
}

// DeleteTimerTask deletes one timer row by id inside the
// transaction (execution slice surface).
func (r Repositories) DeleteTimerTask(ctx context.Context, id int64) error {
	return r.TaskQueues.DeleteTimerRow(ctx, id)
}

// DeleteActivityTimers deletes all pending activity timers for
// one scheduled activity inside the transaction.
func (r Repositories) DeleteActivityTimers(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	return r.TaskQueues.DeleteTimersForActivity(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID)
}

// DeleteActivityTimerByKind deletes pending timers of one kind
// for one scheduled activity inside the transaction.
func (r Repositories) DeleteActivityTimerByKind(ctx context.Context, in execution.Key, scheduledEventID int64, kind string) error {
	return r.TaskQueues.DeleteTimerForActivityKind(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID, kind)
}

// NotifyTasks issues the in-transaction chronos_tasks wakeup.
func (r Repositories) NotifyTasks(ctx context.Context, payload string) error {
	return r.TaskQueues.Notify(ctx, payload)
}

// HistoryEvents reads dense history events from fromEventID (I1).
func (r Repositories) HistoryEvents(ctx context.Context, in execution.HistoryQuery) ([]persistence.Event, error) {
	rows, err := r.History.ListEvents(ctx, query.ListHistoryEventsParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RunID:       in.RunID,
		FromEventID: in.FromEventID,
		LimitCount:  in.Limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]persistence.Event, 0, len(rows))
	for i := range rows {
		out = append(out, persistence.Event{
			NamespaceID:       rows[i].NamespaceID,
			WorkflowID:        rows[i].WorkflowID,
			RunID:             rows[i].RunID,
			EventID:           rows[i].EventID,
			Type:              rows[i].EventType,
			Timestamp:         rows[i].EventTime,
			Version:           rows[i].Version,
			Data:              rows[i].Data,
			EventGroupMarkers: rows[i].EventGroupMarkers,
			Principal:         rows[i].Principal,
		})
	}
	return out, nil
}

// NamespaceID resolves a namespace name to its UUID.
func (r Repositories) NamespaceID(ctx context.Context, name string) (uuid.UUID, error) {
	row, err := r.Namespaces.GetByName(ctx, name)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return uuid.UUID{}, persistence.ErrNoRows
		}
		return uuid.UUID{}, fmt.Errorf("repository: namespace id: %w", err)
	}
	return row.ID, nil
}

// ExecutionRow converts one generated execution row at the adapter boundary.
func (r Repositories) ExecutionRow(row *query.Execution) execution.Execution {
	return execution.Execution{
		NamespaceID:         row.NamespaceID,
		WorkflowID:          row.WorkflowID,
		RunID:               row.RunID,
		Kind:                row.Kind,
		WorkflowType:        row.WorkflowType,
		TaskQueue:           row.TaskQueue,
		State:               row.State,
		Status:              row.Status,
		Paused:              row.Paused,
		PauseInfo:           row.PauseInfo,
		NextEventID:         row.NextEventID,
		DBVersion:           row.DbVersion,
		ExecutionTimeoutS:   row.ExecutionTimeoutS,
		RunTimeoutS:         row.RunTimeoutS,
		TaskTimeoutS:        row.TaskTimeoutS,
		StartDelayS:         row.StartDelayS,
		RetryPolicy:         row.RetryPolicy,
		Attempt:             row.Attempt,
		Parent:              row.Parent,
		FirstRunID:          row.FirstRunID,
		RolledFromRunID:     row.RolledFromRunID,
		ResetFromRunID:      row.ResetFromRunID,
		Annotations:         row.Annotations,
		IndexedAttributes:   row.IndexedAttributes,
		UserMetadata:        row.UserMetadata,
		ReleaseName:         row.ReleaseName,
		Behavior:            row.Behavior,
		PinnedBuild:         row.PinnedBuild,
		BuildOverride:       row.BuildOverride,
		ActivityID:          row.ActivityID,
		ActivityType:        row.ActivityType,
		AffinityQueue:       row.AffinityQueue,
		AffinityWorker:      row.AffinityWorker,
		SessionBinding:      row.SessionBinding,
		SpeculativeTask:     row.SpeculativeWorkflowTask,
		PriorityKey:         row.PriorityKey,
		VirtualTime:         row.VirtualTime,
		MutableState:        row.MutableState,
		HistoryLength:       row.HistoryLength,
		HistoryBytes:        row.HistoryBytes,
		Version:             row.Version,
		StartTime:           row.StartTime,
		CloseTime:           row.CloseTime,
		StartedByPrincipal:  row.StartedByPrincipal,
		LastWorkerPrincipal: row.LastWorkerPrincipal,
		ClosedByPrincipal:   row.ClosedByPrincipal,
	}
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
