// Package repository sketches the per-domain repository bundle
// (section 18.7). Each domain package owns one concern
// (namespace, execution, history, queue, timer, outbox, catalog,
// settings, worker, …) split across <domain>.go plus
// <domain>_<concern>.go files (section 18.1) — never one gigantic
// file per domain. The bundle's Transact is the ONLY transaction
// site: it opens the pgx transaction once, binds the generated
// queries once with WithTx, and hands fn a Tx whose per-domain
// repositories all share that one transaction (section 4: one
// transaction per state change). Repository packages are created
// only by the task implementing that domain (no placeholders).
//
// Files (section 18.1): repository.go (Bundle, New, Repositories), repository_transact.go (Transact, the only transaction site), repository_tx.go (Tx methods on Repositories delegating 1:1 to per-domain repositories).
package repository
