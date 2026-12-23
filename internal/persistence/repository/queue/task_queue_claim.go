package queue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/jackc/pgx/v5"
)

// ClaimWorkflowTask claims due workflow tasks for one queue
// (FOR UPDATE SKIP LOCKED inside the caller's transaction). The
// claim timestamp is the database timestamp bound by Transact
// (section 18.6); attempt widths convert via safecast only
// (section 18.2). Driver not-found translates to persistence.ErrNoRows.
//
// task_queue_claim.go owns only claim mechanics (section 18.1).
func (r Repository) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest, now time.Time) (persistence.ClaimedTask, error) {
	rows, err := r.q.ClaimWorkflowTask(ctx, query.ClaimWorkflowTaskParams{
		NamespaceID: req.NamespaceID,
		Queue:       req.Queue,
		Now:         now,
		LimitCount:  req.Limit,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return persistence.ClaimedTask{}, persistence.ErrNoRows
		}
		return persistence.ClaimedTask{}, fmt.Errorf("queue: claim workflow task: %w", err)
	}
	if len(rows) == 0 {
		return persistence.ClaimedTask{}, persistence.ErrNoRows
	}
	row := rows[0]
	attempt, err := safecast.Convert[int](row.Attempt)
	if err != nil {
		return persistence.ClaimedTask{}, fmt.Errorf("queue: attempt overflow: %w", err)
	}
	return persistence.ClaimedTask{
		ID:               row.ID,
		NamespaceID:      row.NamespaceID,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: row.ScheduledEventID,
		Attempt:          attempt,
	}, nil
}

// Insert inserts one queue task inside the caller's transaction.
func (r Repository) Insert(ctx context.Context, task query.InsertQueueTaskParams) error {
	if err := r.q.InsertQueueTask(ctx, task); err != nil {
		return fmt.Errorf("queue: insert task: %w", err)
	}
	return nil
}

// InsertTimer inserts one timer row inside the caller's transaction.
func (r Repository) InsertTimer(ctx context.Context, params query.InsertTimerTaskParams) error {
	if err := r.q.InsertTimerTask(ctx, params); err != nil {
		return fmt.Errorf("queue: insert timer: %w", err)
	}
	return nil
}

// Delete removes one claimed queue task inside the caller's transaction.
func (r Repository) Delete(ctx context.Context, id int64) error {
	if _, err := r.q.DeleteQueueTask(ctx, id); err != nil {
		return fmt.Errorf("queue: delete task: %w", err)
	}
	return nil
}
