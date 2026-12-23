// Package history is the history-events repository: append-only event
// writes (dense event IDs, one transaction with state) and history
// reads. Appends live in history_append.go (section 18.1).
package history

import "github.com/hambosto/chronos/internal/persistence/query"

// Repository is the history repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
//
// history.go is type + constructor only; appends live in
// history_append.go (section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
