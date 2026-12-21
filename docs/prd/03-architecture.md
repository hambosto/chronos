## 4. Architecture

```
 Clients / CLI / Web UI              Workers (Go SDK, TS SDK, declarative runner)
        |  Connect: gRPC / gRPC-Web / JSON               ^  long-poll workflow tasks and activity tasks
        v                                      |
+--------------------------------------------------------------------+
|                           chronos server                            |
|  Gateway         Engine             Dispatcher      Background      |
|  auth, routing,  state machine,     task queues,    timers, outbox, |
|  rate limits,    event append,      pollers,        retention,      |
|  validation      CAS, outbox        affinity        schedules, jobs |
+---------------------------------+-----------------------------------+
                                  |  PostgreSQL (two stores: history/metadata + catalog; §18.7)
                                  v
                           Persistence stores (default + visibility; §18.7)
```

**Components** (one binary; `chronos server --services=gateway,engine,dispatcher,background`, default `all` — selected components run as errgroup-supervised services under the single composition root, §4.2):

1. **Gateway:** stateless API front door. Authenticates, authorizes by namespace and role, validates requests, enforces rate limits, serves the UI and the SSE stream. It owns no state transitions and no SQL.
2. **Engine:** pure workflow state machine core (`TransitionFunc(now, state, cmds)` — `now` is the database timestamp, no clock parameter, no I/O, no goroutines). Applies commands, appends events, updates mutable state, schedules tasks. Per-execution consistency comes from a row lock plus optimistic concurrency on `db_version` inside a call-site transaction bound with `WithTx`. All persistence is behind consumer-declared ports implemented by `internal/persistence`.
3. **Dispatcher:** task queues. Pollers long-poll *outside* any transaction; each claim attempt is a short `FOR UPDATE SKIP LOCKED` transaction (validate execution, append started event, delete queue row). `LISTEN/NOTIFY` on one dedicated long-lived connection per process (`pgx.Conn.WaitForNotification`; reconnect + resubscribe on loss) wakes pollers instantly, with a periodic claim sweep as fallback (correctness never depends on the wakeup); a periodic claim sweep is the fallback if a notification is missed. Direct handoff is a dispatcher-owned waiter registry (generation-numbered, sender selects on delivery/100ms timer/context) — no shared mutable queue state outside the dispatcher owner.
4. **Backgrounds (actor loops inside their owning slices, §17):** timer processor, outbox processor (child starts, external signals, parent notifications, bridge calls), schedule engine, retention pruner, archiver, jobs reaper, webhook dispatcher, replication pull loops. Every loop is a single-owner actor: claim-and-apply per row in one transaction, bounded concurrency, permits acquired before spawning, results collected by index. Loops claim work with `SKIP LOCKED`, so any replica may process any row and correctness comes from the claim transaction, not from leader election. Where a true singleton is required (schema migrations; future shard leases), the holder takes a session-level advisory lock on one dedicated, non-pooled connection and fails closed — exiting and re-acquiring — if that connection dies (section 18).

**Algorithm flows (normative shapes; behavior and numbers unchanged):**

- *Start:* gateway validates → engine transition decides → call-site transaction (`BeginTx` + `WithTx`): lock current/execution → catalog → queue/timer/outbox rows (canonical order), append events, backend wakeup inside the transaction where the backend supports transactional notification (PostgreSQL `pg_notify`; polling fallback elsewhere, §18.7) → commit. IDs are UUIDv7 generated at the edge and carried in.
- *Poll/claim:* wait outside any transaction (`LISTEN`, nearest-due timer, or context) → short `SKIP LOCKED` claim transaction (§18.7, validate, started-event, delete row) → deliver history + queries.
- *Replay:* SDK single-dispatcher scheduler (§18a.5) resumes coroutines in fixed order; primitives yield via the shared events channel; panic in a coroutine becomes a workflow-task failure, never a crash; teardown aborts and joins every coroutine.
- *Complete:* worker sends commands → engine transition → one call-site transaction applies events/state/catalog/tasks atomically at the expected `db_version`.
- *Timers/outbox:* processor wakes on NOTIFY/nearest-due → per row: select `FOR UPDATE SKIP LOCKED`, verify version/attempt against mutable state, apply effect, delete row, commit (stale row = no-op delete).
- *Shutdown:* stop accepting → drain (existing 30s bound) → cancel loop contexts → close pools/listeners (§4.2). No step reads application wall-clock; lease/timer comparisons use database time.

Tier 1 uses no shard ownership: any replica may process any task because every task claim is a single `SKIP LOCKED` statement and every state change is a single transaction. Shard ownership leases (T12) arrive in Tier 3.

### 4.1 Invariants (write tests for each)

- **I1:** history is append-only and event IDs are dense (1, 2, 3, ...) per run.
- **I2:** every state change is one database transaction that appends events, updates mutable state, inserts tasks and updates the catalog together (transactional outbox, no dual writes).
- **I3:** at most one workflow task is outstanding per execution.
- **I4:** the commands from one workflow task are applied atomically and in order.
- **I5:** activities are at-least-once; replaying a workflow never re-runs a completed activity.
- **I6:** every completion carries a task token (namespace, workflow ID, run ID, scheduled event ID, attempt). A stale or mismatched token is rejected with a precondition error, so a zombie worker cannot corrupt state.
- **I7:** closed executions are immutable except for retention deletion.

### 4.2 Lifecycle and ownership

One composition root (`internal/bootstrap`) constructs everything and owns process lifecycle via `errgroup`: every goroutine has an owner, a stop condition and an error path; channels are closed by their senders; bounded concurrency everywhere (no goroutine per request without a limit). Signal handling is `signal.NotifyContext` (SIGINT/SIGTERM) owned here in bootstrap. Dependencies point inward (section 18.1): core slices (`execution`, `dispatch`) import no pgx/transport/proto packages, adapters implement their consumer-declared ports, and this composition root is the only place that knows concrete types; `depguard` + `test/architecture/` enforce that the core compiles with adapters removed (section 17.2). The LISTEN reconnect loop and the archival retry loop share one shape (section 18.7): service context, exponential backoff with jitter, single owner. Shutdown order is: stop accepting new work, drain in-flight work (bounded by the existing 30s graceful-shutdown requirement), then close pools and listeners. Database access follows section 18: one transaction per state change (Read Committed on SQL backends), backend wakeup inside the transaction where transactional notification exists (PostgreSQL `pg_notify`; polling fallback elsewhere), and the canonical lock order current/execution row → catalog → queue/timer/outbox rows. Long-poll waiting happens outside any transaction.

---

