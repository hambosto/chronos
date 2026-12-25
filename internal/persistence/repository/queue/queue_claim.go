package queue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// ClaimWorkflowTask claims due workflow tasks for one queue
// (FOR UPDATE SKIP LOCKED inside the caller's transaction). The
// claim timestamp is the database timestamp bound by Transact
// (section 18.6); attempt widths convert via safecast only
// (section 18.2). Driver not-found translates to persistence.ErrNoRows.
//
// queue_claim.go owns only claim mechanics (section 18.1).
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

// ClaimActivityTask claims due activity tasks for one queue
// (FOR UPDATE SKIP LOCKED inside the caller's transaction). Same
// evidence rules as ClaimWorkflowTask.
func (r Repository) ClaimActivityTask(ctx context.Context, req persistence.ClaimRequest, now time.Time) (persistence.ClaimedTask, error) {
	rows, err := r.q.ClaimActivityTask(ctx, query.ClaimActivityTaskParams{
		NamespaceID: req.NamespaceID,
		Queue:       req.Queue,
		Now:         now,
		LimitCount:  req.Limit,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return persistence.ClaimedTask{}, persistence.ErrNoRows
		}
		return persistence.ClaimedTask{}, fmt.Errorf("queue: claim activity task: %w", err)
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

// Lease renews one claimed activity row's due time (attempt and
// visible_at in the caller's transaction): a crashed attempt becomes
// due again exactly when its start-to-close lease lapses (§7.4).
func (r Repository) Lease(ctx context.Context, id int64, attempt int32, visibleAt time.Time) error {
	affected, err := r.q.LeaseQueueTask(ctx, query.LeaseQueueTaskParams{
		VisibleAt: visibleAt,
		Attempt:   attempt,
		ID:        id,
	})
	if err != nil {
		return fmt.Errorf("queue: lease task: %w", err)
	}
	if affected == 0 {
		return persistence.ErrNoRows
	}
	return nil
}

// Delete removes one claimed queue task inside the caller's transaction;
// zero rows affected means the task was already claimed or deleted.
func (r Repository) Delete(ctx context.Context, id int64) error {
	n, err := r.q.DeleteQueueTask(ctx, id)
	if err != nil {
		return fmt.Errorf("queue: delete task: %w", err)
	}
	if n == 0 {
		return persistence.ErrNoRows
	}
	return nil
}
