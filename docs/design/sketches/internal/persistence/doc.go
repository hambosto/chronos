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
