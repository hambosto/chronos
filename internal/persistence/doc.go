// Package persistence holds the shared persistence contracts (section
// 18.7): the history port and transaction surface, the two-store
// configuration values, and the embedded migrations. Chronos standardizes
// on ONE backend — PostgreSQL 17 — for both stores (DECISIONS section
// 21/53): the default history/metadata store and the catalog store share
// the one database but are configured and accessed separately.
package persistence
