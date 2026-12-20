// Package persistence sketches the sqlc-generated query surface (section 18.7).
//
// Product layout (normative):
//
//	internal/persistence/postgres/
//	  sql/           authored SQL statements consumed by sqlc (never Go strings)
//	  queries/       sqlc-generated Go (package queries) — never hand-edited
//	  migrations/    golang-migrate SQL (DDL + schema versions)
//
// This file declares exactly what sqlc emits (sql_package: pgx/v5 is
// used only for type mapping; the generated DBTX surface is the
// database/sql one below, per the sqlc transactions tutorial). There
// is no persistence store wrapper, no transaction helper, and no retry logic:
// queries are constructed once over the pool, and transactions are
// bound at the call site with WithTx(tx).
package persistence

import (
	"context"
	"database/sql"
)

// DBTX is the database surface sqlc generates against.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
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
func (q *Queries) WithTx(tx *sql.Tx) *Queries { return &Queries{db: tx} }
