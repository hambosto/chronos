# Chronos architecture

One binary serves the API, gateway, dispatcher, background workers and
the embedded React web UI over PostgreSQL 17 (the single backend for
both stores — DECISIONS §21/53). Workflows run on developer-owned
workers; every step is an append-only event history; deterministic
replay rebuilds state after crashes, deploys or timeouts.

This document is the living architecture record. Each `internal/*`
slice documents its section-7 semantics here as it lands; M0 records
the invariants and the current skeleton.

## Invariants I1–I7 (section 4.1)

- **I1:** history is append-only and event IDs are dense (1, 2, 3, ...)
  per run.
- **I2:** every state change is one database transaction that appends
  events, updates mutable state, inserts tasks and updates the catalog
  together (transactional outbox, no dual writes).
- **I3:** at most one workflow task is outstanding per execution.
- **I4:** the commands from one workflow task are applied atomically
  and in order.
- **I5:** activities are at-least-once; replaying a workflow never
  re-runs a completed activity.
- **I6:** every completion carries a task token (namespace, workflow
  ID, run ID, scheduled event ID, attempt). A stale or mismatched token
  is rejected with a precondition error.
- **I7:** closed executions are immutable except for retention deletion.

## Components (section 4)

| Component | Owns | Landed |
| --- | --- | --- |
| Gateway | Auth, routing, validation, rate limits, UI/SSE/admin surface; no state transitions, no SQL | M0.5 (`internal/gateway`) |
| Engine | Pure workflow state machine `TransitionFunc(now, state, cmds)`; events, mutable state, CAS on `db_version` | M1.7 (`internal/execution`) |
| Dispatcher | Task queues, `SKIP LOCKED` claims, `LISTEN/NOTIFY` wakeup, affinity/priority/fairness | M2.1 (`internal/dispatch`) |
| Backgrounds | Timer processor, outbox, schedules, retention, archival, jobs reaper, webhooks, replication pull loops as single-owner actors | M3+ per slice |

## Lifecycle (section 4.2)

One composition root (`internal/bootstrap`) constructs everything and
owns lifecycle via `errgroup`: every goroutine has an owner, a stop
condition and an error path; signal handling is `signal.NotifyContext`
owned there; shutdown order is stop accepting → drain (30s bound) →
close pools/listeners. Dependencies point inward (section 17.2):
core slices import no pgx/transport/proto packages; adapters implement
consumer-declared ports; only bootstrap knows concretes.

## Persistence (sections 18.7, 18a.6)

PostgreSQL 17 only. Layout: contracts in `internal/persistence`
(`history.go` ports + `ErrNoRows` sentinel at top, `config.go`
two-store values), authored SQL in `sql/`, sqlc-generated Go in
`query/`, DDL in `migrations/`, per-domain repositories under
`repository/<domain>/`, `repository.Bundle.Transact` as the only
transaction site, `pool/` for pool wiring + wakeups only. Server time
is DB `now()`; workflow time is event-carried; IDs are UUIDv7 minted at
the edges (no clock package, no `internal/uuid`).

## Section 7 semantics index

Each item below links to its PRD chapter and lands with its milestone;
this skeleton records the map so expansion is append-only.

| PRD §7 item | Rows | Lands |
| --- | --- | --- |
| 7.1 start, ID policies, cron-on-start, start delay | W01, W02, W17, W21, W19 | M1.6, M13a.1–2, M14.1 |
| 7.2 workflow tasks, queries, updates, eager, speculative | W03, Q01, W05, W06, Q13, W31 | M2, M5, M13a.12/13 |
| 7.3 replay determinism, effects, coordinations | W03, W11, W12, W13, T19, T20 | M2.5–2.6, M5.4–5.5 |
| 7.4 activities, timeouts, heartbeats, sessions | A01–A05, A06, A07, A12, Q15 | M3, M13a.16–24/37–38 |
| 7.5 user timers and sleep | W07 | M4.1 |
| 7.6 messaging and state | W04, W05, W06, W14, W19, W20, W30, W33 | M5, M13a.4/15, M14.4 |
| 7.7 composition: children, external, annotations, headers | W08, W16, W18, W24 | M5.6, M6, M13a.5, M14.2 |
| 7.8 cancel/terminate, reset | W10, W15 | M6.3, M7.3 |
| 7.9 rollover, history guards | W09, W13, L02 | M6.4–5 |
| 7.10 versioning/replay migration | W12, Q05 | M5.5, M13a.27–28 |
| 7.11 catalog, filter, indexed attributes | V01, V02, W15, T29 | M7, M14.19 |
| 7.12 schedules | S01, S02, S03, S04, W29 | M8, M13a.42–44, M13a.9–10 |
| 7.13 namespaces, auth, attribution | N01, N02, N03, N04, N06, N08 | M1.3–4, M13b.1–3, M14.6 |
| 7.14 task queues, direct handoff, concurrency | Q03, Q04, Q06, Q07, Q08, Q12, Q13, Q18, X02 | M2.3, M10.2, M13a.25–26/31–34 |
| 7.15 activity pause/reset/options | W20, A08, A09, A10 | M13a.4, M13a.18–20 |
| 7.16 Direct Activities | A11, A12 | M13a.21–22 |
| 7.17 releases/builds, option updates, priority | Q05, Q09, Q11, W22, W25 | M13a.27–30, M14.3 |
| 7.18 bridge, callbacks | T13, T14, T31, T32, W24 | M14.11–16, M14.2 |
| 7.19 replication, failover | T11, N07 | M14.8–9 |
| 7.20 archival | N05 | M14.7 |
| 7.21 dynamic config, gateway/persistence limits | D01, L01, L02 | M13b.4, M13b.7, M1.5 |
| 7.22 start delay, metadata, upgrades, server config | W21, W23, T21, T22 | M0.3, M13a.2–3, M13b.17–18 |
| 7.23 live streams | W26 | M13a.7 |
| 7.24 payload offload | D02 | M13b.5–6 |
| 7.25 on-demand workers, release controller | T15 | M14.17–18 |
| 7.26 worker registry, settings, shutdown | Q10, Q14, T30 | M13a.35–36, M13b.8/25 |
| 7.27 extensions, agents, sessions (host) | A13, A14, T28, T33, T34 | M13a.23–24, M13b.22–24 |
| 7.28 agent toolkit | X16 | M13b.34 |
| 7.29 activity rules, virtual time | W28, W29 | M13a.8–10 |
| 7.30 namespace soft delete/restore | N09 | M14 (Tier 3) |
| 7.31 session workers | Q15 | M13a.37–38 |
| 7.32 completion pagination, early heartbeat, speculative | Q16, Q17, W31 | M13a.11–13 |
| 7.33 update completion callbacks | W30 | M14.4 |
| 7.34 task-queue drain | Q18 | M13a (Tier 2) |
| 7.35 bridge operation handler | T35 | M14.15 |
| 7.36 bridge handler callbacks | T36 | M14.16 |
| 7.37 event groups | W32 | M13a.14 |
| 7.38 diagnostic admin tool | T37 | M13b.35 |

## Current skeleton (M0)

- `cmd/chronos`: thin main → `configuration.Load` →
  `bootstrap.NewServer` → `bootstrap.Run(..., ServerConfig.ShutdownGrace)`.
- `internal/configuration`: Viper loading (flag > env > file), §7.22
  static defaults, pure `Validate()`.
- `internal/persistence`: contracts + embedded golang-migrate skeleton;
  `pool/` wiring only.
- `internal/observability`: injected zap logger + one custom
  Prometheus registry + build-info gauge.
- `internal/gateway`: single Connect handler (all codecs) + Gin REST
  slot + `/health` `/ready` `/metrics`; recovery/logging/auth
  interceptor chain.
- `internal/bootstrap`: composition root, signal ownership, errgroup
  supervision, bounded drain.
- `api/`: generated bindings module (two local plugins via remote buf
  plugins, managed mode); root consumes it via committed local
  `replace` (DECISIONS §55).
- `test/conformance` harness + `scripts/generate_parity.py` →
  `docs/PARITY.md`; `testdata/histories/` for the replay corpus.
