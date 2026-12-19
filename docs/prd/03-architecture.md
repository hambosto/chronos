## 4. Architecture

```
 Clients / CLI / Web UI              Workers (Go SDK, TS SDK, declarative runner)
        |  Connect: gRPC or JSON               ^  long-poll workflow tasks and activity tasks
        v                                      |
+--------------------------------------------------------------------+
|                           chronos server                            |
|  Gateway         Engine             Dispatcher      Background      |
|  auth, routing,  state machine,     task queues,    timers, outbox, |
|  rate limits,    event append,      pollers,        retention,      |
|  validation      CAS, outbox        affinity        schedules, jobs |
+---------------------------------+-----------------------------------+
                                  |  SQL, LISTEN/NOTIFY, advisory locks
                                  v
                           PostgreSQL 15+
```

**Services** (one binary; `chronos server --services=gateway,engine,dispatcher,background`, default `all`):

1. **Gateway:** stateless API front door. Authenticates, authorizes by namespace and role, validates requests, enforces rate limits, serves the UI and the SSE stream.
2. **Engine:** owns the workflow state machine. Applies commands, appends events, updates mutable state, schedules tasks. Per-execution consistency comes from a row lock plus optimistic concurrency on `db_version`.
3. **Dispatcher:** task queues. Pollers long-poll, and tasks are claimed with `FOR UPDATE SKIP LOCKED`. `LISTEN/NOTIFY` on one dedicated long-lived connection per process (reconnect + resubscribe on loss) wakes pollers instantly; a periodic claim sweep is the fallback if a notification is missed.
4. **Background:** timer processor, outbox processor (child starts, external signals, parent notifications, bridge calls), schedule engine, retention pruner, archiver, jobs reaper, webhook dispatcher, replication pull loops. Loops claim work with `SKIP LOCKED`, so any replica may process any row and correctness comes from the claim transaction, not from leader election. Where a true singleton is required (schema migrations; future shard leases), the holder takes a session-level advisory lock on one dedicated, non-pooled connection and fails closed — exiting and re-acquiring — if that connection dies (section 18).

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

One composition root (`internal/app`) constructs everything and owns process lifecycle via `errgroup`: every goroutine has an owner, a stop condition and an error path; channels are closed by their senders; bounded concurrency everywhere (no goroutine per request without a limit). Shutdown order is: stop accepting new work, drain in-flight work (bounded by the existing 30s graceful-shutdown requirement), then close pools and listeners. Database access follows section 18: one transaction per state change at Read Committed, `pg_notify` inside the transaction, and the canonical lock order current/execution row → catalog → queue/timer/outbox rows. Long-poll waiting happens outside any transaction.

---

