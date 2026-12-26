package execution

// Clock and Transaction composition (section 18.2): the
// transaction-timestamp surface and the concrete bundle handed
// to transition functions (section 18a.3).

import "time"

// Clock is the transaction-timestamp surface (section 18.6):
// the one instant every stamp and expiry derivation in this
// transaction uses.
type Clock interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
}

// Transaction is the concrete transaction-bound bundle handed to
// transition functions (section 18a.3): one named field per
// single-responsibility port (section 18.2), so every call
// site names the store it touches. The persistence adapter
// supplies it bound to the open transaction, delegating 1:1 to
// per-domain repositories (section 18a.6). Every method runs
// inside that one transaction.
type Transaction struct {
	Clock         Clock
	Current       CurrentPointerStore
	Rows          RowStore
	Catalog       CatalogStore
	WorkflowTasks WorkflowQueueStore
	ActivityTasks ActivityQueueStore
	Observer      QueueObserver
	Timers        TimerStore
	History       HistoryStore
	Outbox        OutboxStore
}
