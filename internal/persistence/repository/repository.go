// Package repository is the per-domain repository bundle (section
// 18.7). Each domain package owns one concern split across
// <domain>.go plus <domain>_<concern>.go files (section 18.1). The
// bundle's Transact is the ONLY transaction site: it opens the pgx
// transaction once, binds the generated queries once with WithTx, and
// hands fn the transaction-bound Repositories whose per-domain
// repositories all share that one
// transaction (one transaction per state change, section 4).
// Repository packages are created only by the task implementing that
// domain (no placeholders, section 17.2).
package repository

import (
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository/apikey"
	"github.com/hambosto/chronos/internal/persistence/repository/catalog"
	"github.com/hambosto/chronos/internal/persistence/repository/execution"
	"github.com/hambosto/chronos/internal/persistence/repository/history"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/internal/persistence/repository/queue"
)

// Repositories is the transaction-bound bundle handed to
// transaction functions.
// Every field is bound to the SAME pgx transaction, so cross-domain
// writes commit or roll back together (section 4). Domain packages
// are added here by the task that implements them.
type Repositories struct {
	APIKeys    apikey.Repository
	Catalog    catalog.Repository
	Executions execution.Repository
	History    history.Repository
	Namespaces namespace.Repository
	TaskQueues queue.Repository

	now time.Time
}

// Now returns the transaction timestamp fetched from PostgreSQL by
// Transact (section 18.6, DECISIONS section 62): the one instant every
// stamp and expiry derivation in this transaction uses.
func (r Repositories) Now() time.Time { return r.now }

// Bundle constructs the repository bundle (wired by internal/bootstrap;
// the only concrete-wiring site, section 17.1).
type Bundle struct {
	pool    *pool.Pool
	queries *query.Queries
}

// New constructs a Bundle over a pool. pool must be non-nil. The
// raw driver pool stays adapter-internal (§18.7 single tx site).
func New(p *pool.Pool) *Bundle {
	return &Bundle{
		pool:    p,
		queries: query.New(p.Pool()),
	}
}
