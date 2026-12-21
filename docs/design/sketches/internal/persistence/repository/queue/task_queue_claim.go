package queue

import (
	"chronos/design/sketches/internal/persistence"
	"chronos/design/sketches/internal/persistence/query"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/jackc/pgx/v5"
)

// ClaimWorkflowTask claims due workflow tasks for one queue
// (FOR UPDATE SKIP LOCKED inside the caller's transaction).
// Driver not-found translates to persistence.ErrNoRows.
//
// task_queue_claim.go owns only claim mechanics (section 18.1).
func (r Repository) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest, now time.Time) (persistence.ClaimedTask, error) {
	rows, err := r.q.ClaimWorkflowTask(ctx, query.ClaimWorkflowTaskParams{
		NamespaceID: req.NamespaceID,
		Queue:       req.Queue,
		Now:         now.UnixNano(),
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
		ID:         row.ID,
		WorkflowID: row.WorkflowID,
		RunID:      row.RunID,
		Attempt:    attempt,
	}, nil
}
