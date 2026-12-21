package queue

import (
	"chronos/design/sketches/internal/persistence"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ClaimWorkflowTask claims due workflow tasks for one queue
// (FOR UPDATE SKIP LOCKED inside the caller's transaction).
// Driver not-found translates to persistence.ErrNoRows.
//
// task_queue_claim.go owns only claim mechanics (section 18.1).
func (r Repository) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest, now time.Time) (persistence.ClaimedTask, error) {
	rows, err := r.q.ClaimWorkflowTask(ctx, queryClaimParams(req, now))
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
	return persistence.ClaimedTask{
		ID:         row.ID,
		WorkflowID: row.WorkflowID,
		RunID:      row.RunID,
		Attempt:    int(row.Attempt),
	}, nil
}
