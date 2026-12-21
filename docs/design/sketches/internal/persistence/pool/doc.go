// Package pool is the PostgreSQL adapter: pgx pool wiring,
// LISTEN/NOTIFY wakeups, advisory locks, and the claim transaction.
// The query surface is generated from the single authored SQL tree
// (internal/persistence/sql/) into internal/persistence/query/
// (package query) by sqlc — this package holds only what sqlc
// cannot express.
//
// Files (section 18.1): pool.go (pgx pool wiring only), wakeup.go (LISTEN/NOTIFY wakeup surface only) — no queries and no transactions in this package.
package pool
