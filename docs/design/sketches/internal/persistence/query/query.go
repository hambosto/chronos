// Package query is the sqlc-generated PostgreSQL query set
// (pgx/v5). Generated from the authored SQL tree in
// internal/persistence/sql/ — never hand-edited. This sketch declares
// the generated shapes (New, WithTx) callers depend on.
package query

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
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

// The pool satisfies the generated surface by construction.
var _ DBTX = (*pgxpool.Pool)(nil)

// New constructs the generated query set over a pool or transaction
// (sqlc emits this constructor). db must be non-nil; a nil db panics
// on first use (generated-code shape, section 18a.6). DBTX stays
// confined to this generated package and is never a consumer port.
func New(db DBTX) *Queries { return &Queries{db: db} }

// WithTx returns a copy of the query set bound to tx (sqlc emits this
// method). Transactional code binds the transaction with WithTx
// rather than hand-constructing a second Queries over it.
func (q *Queries) WithTx(tx pgx.Tx) *Queries { return &Queries{db: tx} }

// ClaimWorkflowTaskRow is one generated claim result row.
type ClaimWorkflowTaskRow struct {
	ID          string
	NamespaceID string
	WorkflowID  string
	RunID       string
	Attempt     int32
	Version     int64
}

// ClaimWorkflowTaskParams carries the generated claim parameters.
type ClaimWorkflowTaskParams struct {
	NamespaceID string
	Queue       string
	Now         int64 // database timestamp, nanoseconds (section 18.6)
	LimitCount  int32
}

// ClaimWorkflowTask claims due workflow tasks (generated from
// sql/queue_tasks.sql with FOR UPDATE SKIP LOCKED).
func (q *Queries) ClaimWorkflowTask(ctx context.Context, arg ClaimWorkflowTaskParams) ([]ClaimWorkflowTaskRow, error) {
	return nil, nil
}
