// Package persistence sketches the shared persistence ports
// (section 18.7). Chronos standardizes on ONE backend — PostgreSQL —
// for both stores (DECISIONS section 21): the design chose depth over
// breadth, so every mechanism (LISTEN/NOTIFY wakeups, FOR UPDATE
// SKIP LOCKED claims, advisory locks, jsonb mutable state) is tuned
// to PostgreSQL instead of being lowest-common-denominator across
// five stores.
//
// Product layout (normative):
//
//	internal/persistence/        shared ports (history.go), claim
//	                             values (history_claim.go), event values
//	                             (history_event.go), config (config.go),
//	                             errors (errors.go) — this package
//	                             holds contracts only
//	  sql/                        authored SQL (where SQL is written)
//	    executions.sql
//	    queue_tasks.sql
//	    timer_tasks.sql
//	    catalog.sql
//	  query/                      sqlc-generated Go (package query) — never hand-edited
//	  migrations/                 golang-migrate SQL (DDL + schema versions)
//	  repository/                 per-domain repositories + the single
//	    Bundle.Transact site (repository_transact.go); bundle core in
//	    repository.go, Tx methods on Repositories in repository_tx.go; domain
//	    packages split by concern (task_queue.go, task_queue_claim.go, ...)
//	  pool/                       adapter: pool wiring + LISTEN wakeups only
//
// There is no persistence store wrapper, no transaction helper, and
// no retry logic: queries are constructed once over the pool, and
// transactions are bound at the call site with the generated WithTx.
package persistence
