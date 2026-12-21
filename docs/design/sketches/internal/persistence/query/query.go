// Package query is the sqlc-generated PostgreSQL query set
// (pgx/v5). Generated from the authored SQL tree in
// internal/persistence/sql/ — never hand-edited. This sketch declares
// the generated shapes (New, WithTx) callers depend on.
package query

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the pgx surface sqlc generates against. Conditional members
// appear only when used: CopyFrom with :copyfrom, SendBatch with
// :batch*.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Queries is the sqlc-generated query set.
type Queries struct {
	db DBTX
}

// New constructs the generated query set over a pool or transaction
// (sqlc emits this constructor). db must be non-nil; a nil db panics
// on first use (generated-code shape, section 18a.6). DBTX stays
// confined to this generated package and is never a consumer port.
func New(db DBTX) *Queries { return &Queries{db: db} }

// WithTx returns a copy of the query set bound to tx (sqlc emits this
// method). Transactional code binds the transaction with WithTx
// rather than hand-constructing a second Queries over it.
func (q *Queries) WithTx(tx pgx.Tx) *Queries { return &Queries{db: tx} }
