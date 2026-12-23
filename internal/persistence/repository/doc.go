// Package repository is the per-domain repository bundle (section
// 18.7). Each domain package owns one concern split across
// <domain>.go plus <domain>_<concern>.go files (section 18.1). The
// bundle's Transact is the ONLY transaction site: it opens the pgx
// transaction once, binds the generated queries once with WithTx, and
// hands fn a Tx whose per-domain repositories all share that one
// transaction (one transaction per state change, section 4).
// Repository packages are created only by the task implementing that
// domain (no placeholders, section 17.2).
package repository
