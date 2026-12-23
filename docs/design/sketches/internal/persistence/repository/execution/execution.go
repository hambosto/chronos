// Package execution is the execution-row repository:
// current_executions/executions state transitions at the expected
// db_version, built by the bundle's single transaction. Files:
// The sketch ships execution.go (type + constructor) only;
// execution_state.go (state reads/writes) and execution_close.go
// (close transitions) land with the implementing task (section 18.1).
package execution

import (
	"chronos/design/sketches/internal/persistence/query"
)

// Repository is the execution repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
//
// execution.go is type + constructor only; state reads/writes and
// close transitions split into execution_state.go/execution_close.go
// with the implementing task (package doc, section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
