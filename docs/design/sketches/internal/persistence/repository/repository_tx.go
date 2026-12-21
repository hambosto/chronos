package repository

import (
	"chronos/design/sketches/internal/persistence"
	"context"
	"time"
)

// bundleTx adapts the Repositories bundle to the shared persistence
// Tx port. Each method delegates to exactly one domain repository;
// adding a domain means adding its repository field and (where the
// shared port needs it) one delegating method — never a new tx site.
type bundleTx struct {
	repos Repositories
	now   time.Time
}

func (t bundleTx) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	return t.repos.TaskQueues.ClaimWorkflowTask(ctx, req, t.now)
}

func (t bundleTx) AppendEvents(ctx context.Context, events []persistence.Event) error {
	return t.repos.History.AppendEvents(ctx, events)
}
