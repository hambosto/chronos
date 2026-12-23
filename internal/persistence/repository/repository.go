package repository

import (
	"time"

	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository/apikey"
	"github.com/hambosto/chronos/internal/persistence/repository/catalog"
	"github.com/hambosto/chronos/internal/persistence/repository/execution"
	"github.com/hambosto/chronos/internal/persistence/repository/history"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/internal/persistence/repository/queue"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Now returns the transaction timestamp fetched from PostgreSQL by
// Transact (section 18.6, DECISIONS section 62): the one instant every
// stamp and expiry derivation in this transaction uses.
func (r Repositories) Now() time.Time { return r.now }

// Repositories is the Tx-bound bundle handed to transaction functions.
// Every field is bound to the SAME pgx transaction, so cross-domain
// writes commit or roll back together (section 4). Domain packages
// are added here by the task that implements them.
type Repositories struct {
	ApiKeys    apikey.Repository
	Catalog    catalog.Repository
	Executions execution.Repository
	History    history.Repository
	Namespaces namespace.Repository
	TaskQueues queue.Repository

	now time.Time
}

// Bundle constructs the repository bundle (wired by internal/bootstrap;
// the only concrete-wiring site, section 17.1).
type Bundle struct {
	pool    *pgxpool.Pool
	queries *query.Queries
}

// New constructs a Bundle over a pool. pool must be non-nil.
func New(pool *pgxpool.Pool) *Bundle {
	return &Bundle{pool: pool, queries: query.New(pool)}
}
