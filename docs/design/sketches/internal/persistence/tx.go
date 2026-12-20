// Package persistence sketches the sqlc-generated query surface (section 18.7).
//
// Product layout (normative):
//
//	internal/persistence/postgres/
//	  sql/           authored SQL statements consumed by sqlc (never Go strings)
//	  queries/       sqlc-generated Go (package queries) — never hand-edited
//	  migrations/    golang-migrate SQL (DDL + schema versions)
//
// This file declares exactly what sqlc emits with sql_package: pgx/v5
// (pgx types throughout — never database/sql). There is no persistence
// store wrapper, no transaction helper, and no retry logic: queries are
// constructed once over the pool, and transactions are bound at the
// call site with WithTx(tx). pgx caches statements implicitly
// (emit_prepared_queries stays false).
package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the pgx surface sqlc generates against. Conditional members
// appear only when used: CopyFrom with :copyfrom, SendBatch with :batch*.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Queries is the sqlc-generated query set (package queries in the
// product). The product type is generated; this sketch declares the
// generated shapes (New, WithTx) callers depend on.
type Queries struct {
	db DBTX
}

// New constructs the generated query set over a pool or transaction
// (sqlc emits this constructor).
func New(db DBTX) *Queries { return &Queries{db: db} }

// WithTx returns a copy of the query set bound to tx (sqlc emits this
// method). Transactional code binds the transaction with WithTx
// rather than hand-constructing a second Queries over it.
func (q *Queries) WithTx(tx pgx.Tx) *Queries { return &Queries{db: tx} }
