package history

import (
	"chronos/design/sketches/internal/persistence/query"
)

// Repository is the history repository bound to one transaction
// (constructed by the bundle; repositories never open transactions).
//
// history.go is type + constructor only; appends live in
// history_append.go and reads land in history_read.go with the
// implementing task (package doc, section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}
