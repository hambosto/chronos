package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository"
)

// ExecutionStore adapts the repository bundle to the engine's
// consumer-declared Store port (section 18.2). Exported per section
// 18.2's public-structs-only rule; bootstrap is the only wiring site
// (section 17.1).
type ExecutionStore struct {
	Bundle *repository.Bundle
}

// Transact runs fn in one transaction at the database timestamp.
func (s ExecutionStore) Transact(ctx context.Context, now time.Time, fn func(context.Context, persistence.Tx) error) error {
	return s.Bundle.Transact(ctx, now, fn)
}

// NamespaceID resolves a namespace name to its UUIDv7 id.
func (s ExecutionStore) NamespaceID(ctx context.Context, now time.Time, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.Bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		row, err := repos.Namespaces.GetByName(ctx, name)
		if err != nil {
			return err
		}
		id = row.ID
		return nil
	})
	return id, err
}

// CurrentRun returns the current run id and state, if any. A lookup
// failure finds nothing (the caller applies policy to "no current").
func (s ExecutionStore) CurrentRun(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string) (uuid.UUID, string, bool) {
	var runID uuid.UUID
	var state string
	var found bool
	err := s.Bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		row, err := repos.Executions.GetCurrent(ctx, namespaceID, workflowID)
		if err == nil {
			runID, state, found = row.RunID, row.State, true
		}
		return nil
	})
	if err != nil {
		return uuid.UUID{}, "", false
	}
	return runID, state, found
}

// ByRequestID returns the run started by a transport request_id.
func (s ExecutionStore) ByRequestID(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID, requestID string) (uuid.UUID, bool) {
	var runID uuid.UUID
	var found bool
	err := s.Bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		row, ok := repos.Executions.GetByRequestID(ctx, namespaceID, workflowID, requestID)
		if ok {
			runID, found = row.RunID, true
		}
		return nil
	})
	if err != nil {
		return uuid.UUID{}, false
	}
	return runID, found
}

// InsertStart writes execution + current + events + queue task +
// timers + catalog in one transaction (section 7.1).
func (s ExecutionStore) InsertStart(ctx context.Context, now time.Time, req execution.StartRequest, runID uuid.UUID) error {
	return s.Bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		annotationsJSON, err := json.Marshal(req.Annotations)
		if err != nil {
			return fmt.Errorf("bootstrap: annotations: %w", err)
		}
		indexedJSON, err := json.Marshal(req.IndexedAttributes)
		if err != nil {
			return fmt.Errorf("bootstrap: indexed attributes: %w", err)
		}
		mutableJSON, err := json.Marshal(map[string]any{
			"request_id": req.RequestID,
			"input":      json.RawMessage(req.Input),
			"identity":   req.Identity,
			"headers":    req.Headers,
		})
		if err != nil {
			return fmt.Errorf("bootstrap: mutable state: %w", err)
		}
		taskTimeout, err := safecast.Convert[int32](req.TaskTimeoutSeconds)
		if err != nil {
			return fmt.Errorf("bootstrap: task timeout: %w", err)
		}
		if taskTimeout == 0 {
			taskTimeout = 10
		}
		execTimeout, err := safecast.Convert[int32](req.ExecutionTimeoutSeconds)
		if err != nil {
			return fmt.Errorf("bootstrap: execution timeout: %w", err)
		}
		runTimeout, err := safecast.Convert[int32](req.RunTimeoutSeconds)
		if err != nil {
			return fmt.Errorf("bootstrap: run timeout: %w", err)
		}
		var execTimeoutPtr, runTimeoutPtr *int32
		if execTimeout > 0 {
			execTimeoutPtr = &execTimeout
		}
		if runTimeout > 0 {
			runTimeoutPtr = &runTimeout
		}
		if err := repos.Executions.Insert(ctx, query.InsertExecutionParams{
			NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
			Kind: "workflow", WorkflowType: req.WorkflowType, TaskQueue: req.TaskQueue,
			State: "running", Status: "running", Paused: false,
			NextEventID: 3, DbVersion: 1,
			ExecutionTimeoutS: execTimeoutPtr, RunTimeoutS: runTimeoutPtr, TaskTimeoutS: taskTimeout,
			Attempt: 1, FirstRunID: runID, Annotations: annotationsJSON,
			IndexedAttributes: indexedJSON, PriorityKey: 3,
			MutableState: mutableJSON, HistoryLength: 2, HistoryBytes: 0,
			Version: 0, StartTime: req.Now,
		}); err != nil {
			return err
		}
		if err := repos.Executions.UpsertCurrent(ctx, query.InsertCurrentExecutionParams{
			NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
			State: "running", Status: "running",
		}); err != nil {
			return err
		}
		startedData, err := json.Marshal(map[string]any{
			"workflow_type": req.WorkflowType, "task_queue": req.TaskQueue,
			"input": json.RawMessage(req.Input), "identity": req.Identity,
		})
		if err != nil {
			return fmt.Errorf("bootstrap: started data: %w", err)
		}
		if err := repos.History.AppendEvents(ctx, []persistence.Event{
			{
				NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
				EventID: 1, Type: "ExecutionStarted", Timestamp: req.Now, Data: startedData,
			},
			{
				NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
				EventID: 2, Type: "WorkflowTaskScheduled", Timestamp: req.Now, Data: []byte("{}"),
			},
		}); err != nil {
			return err
		}
		if err := repos.TaskQueues.Insert(ctx, query.InsertQueueTaskParams{
			NamespaceID: req.NamespaceID, Queue: req.TaskQueue, Kind: "workflow",
			WorkflowID: req.WorkflowID, RunID: runID, ScheduledEventID: 2,
			Attempt: 1, Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: req.Now,
		}); err != nil {
			return err
		}
		if execTimeout > 0 {
			if err := repos.TaskQueues.InsertTimer(ctx, query.InsertTimerTaskParams{
				NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
				Kind:    "execution_timeout",
				FireAt:  req.Now.Add(time.Duration(execTimeout) * time.Second),
				Version: 0,
			}); err != nil {
				return err
			}
		}
		if runTimeout > 0 {
			if err := repos.TaskQueues.InsertTimer(ctx, query.InsertTimerTaskParams{
				NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
				Kind:    "run_timeout",
				FireAt:  req.Now.Add(time.Duration(runTimeout) * time.Second),
				Version: 0,
			}); err != nil {
				return err
			}
		}
		return repos.Catalog.Insert(ctx, query.InsertCatalogParams{
			NamespaceID: req.NamespaceID, WorkflowID: req.WorkflowID, RunID: runID,
			Kind: "workflow", WorkflowType: req.WorkflowType,
			Status: "running", TaskQueue: req.TaskQueue, Paused: false,
			StartTime: req.Now, Annotations: annotationsJSON,
			IndexedAttributes: indexedJSON,
		})
	})
}

// History returns dense events from fromEventID (I1).
func (s ExecutionStore) History(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, fromEventID int64, limit int32) ([]persistence.Event, error) {
	var out []persistence.Event
	err := s.Bundle.Transact(ctx, now, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return fmt.Errorf("bootstrap: %w", ErrWrongTx)
		}
		rows, err := repos.History.ListEvents(ctx, query.ListHistoryEventsParams{
			NamespaceID: namespaceID, WorkflowID: workflowID, RunID: runID,
			FromEventID: fromEventID, LimitCount: limit,
		})
		if err != nil {
			return err
		}
		out = make([]persistence.Event, 0, len(rows))
		for _, row := range rows {
			out = append(out, persistence.Event{
				NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID,
				RunID: row.RunID, EventID: row.EventID, Type: row.EventType,
				Timestamp: row.EventTime, Version: row.Version, Data: row.Data,
			})
		}
		return nil
	})
	return out, err
}

// ErrWrongTx reports a transaction function handed a non-bundle Tx.
var ErrWrongTx = errors.New("bootstrap: wrong transaction type")
