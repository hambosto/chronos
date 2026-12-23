// Package queue is the task-queue repository (queue_tasks):
// claims with FOR UPDATE SKIP LOCKED, completion, failure. The
// sketch ships task_queue.go (type + constructor) and
// task_queue_claim.go (claim mechanics, params mapping inlined —
// private helpers are banned, section 18.2); task_queue_complete.go
// (completion/failure) lands with the
// implementing task — one concern per file (section 18.1).
package queue

import (
	"chronos/design/sketches/internal/persistence/query"
)

// Repository is the task-queue repository bound to one transaction
// (constructed by the bundle with the tx-bound generated queries;
// repositories never open transactions themselves).
//
// task_queue.go is type + constructor only; claim mechanics live in
// task_queue_claim.go (section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
