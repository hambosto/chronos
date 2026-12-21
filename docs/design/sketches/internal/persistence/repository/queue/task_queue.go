package queue

import (
	"chronos/design/sketches/internal/persistence/query"
)

// Repository is the task-queue repository bound to one transaction
// (constructed by the bundle with the tx-bound generated queries;
// repositories never open transactions themselves).
//
// task_queue.go is type + constructor only; claim mechanics live in
// task_queue_claim.go and request mapping in task_queue_params.go
// (section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
