package repository

import (
	"context"

	"github.com/hambosto/chronos/internal/persistence"
)

// Repositories implements the shared persistence Tx port directly:
// each method delegates to exactly one domain repository. Adding a
// domain means adding its repository field and (where the shared port
// needs it) one delegating method — never a new tx site. The open
// transaction timestamp is bound per Transact call and passed
// explicitly to the queue claim (section 18.2: no private carrier
// struct). Slice Tx surfaces live in their own files next to this one.

// ClaimWorkflowTask claims due workflow tasks using the transaction
// timestamp bound by Transact.
func (r Repositories) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	return r.TaskQueues.ClaimWorkflowTask(ctx, req, r.now)
}

// ClaimActivityTask claims due activity tasks using the transaction
// timestamp bound by Transact.
func (r Repositories) ClaimActivityTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	return r.TaskQueues.ClaimActivityTask(ctx, req, r.now)
}

// AppendEvents appends history events inside the caller's transaction.
func (r Repositories) AppendEvents(ctx context.Context, events []persistence.Event) error {
	return r.History.AppendEvents(ctx, events)
}
