# Dependency graph (section 17.2)

Arrows mean "imports". Acyclic; the composition root is the only concrete-wiring package. This graph is the human-readable twin of the §17.2 table and the §18.13 `depguard` settings; keep all three in sync.

```
cmd/chronos
  └─> internal/app ─────────────────────────────────────────────┐
internal/cli ──(its own service interfaces)──> implemented by     │
internal/diag ──> internal/admin, schema-lifecycle helpers        │
                                                               │
internal/gateway ──> internal/auth, internal/telemetry, gen, web.FS
internal/streams ──> domain ports, internal/telemetry        │
internal/engine ──> internal/clock, consumer port interfaces      │
feature domains (catalog, rules, virtual, releases, bridge,      │
  alerts, offload, provision, registry, sessions, completion,    │
  heartbeat, control, restore, queue, principal,                 │
  jobs, groups, approvals, declarative, archival, quotas)        │
  └─> internal/clock, consumer-declared port interfaces,          │
      other feature domains (acyclic order)                       │
internal/backgrounds ──> domain packages, consumer ports, clock, telemetry
internal/store/postgres ──> pgx, sqlc queries, migrations,
  consumer-declared port interfaces (never a shared ports pkg)
internal/compat (T10 only) ──> gen, gateway/domain contracts
                                                               │
internal/app wires the shapes:                                   │
  - engine ports implemented by store/postgres                   │
  - app.RunAll supervises gateway/dispatcher/backgrounds ◀───────┘

sdk (core module): client, worker, workflow, activity, testsuite,
  interceptor, converter, approval, jobs, bridge, session,
  streams, offload, virtualtime, agent, lint
  └─> sdk/internal (replay, scheduler, wire conversion — not public)
  └─> stdlib + minimal protobuf/wire deps only
  sdk/proxy ──> gen (the one SDK package allowed to)
  sdk/local (nested module) ──> core SDK + server composition (never imported back)
  sdk/integrations/** (nested modules) ──> core SDK public packages only
deploy/controller ──> gen/public clients + Kubernetes libs (never internal/)
examples ──> public SDK only
```

## Allowed imports (summary)

| Package | May depend on | Must not depend on |
| --- | --- | --- |
| `cmd/chronos` | `internal/app` only | other `internal/*`, `sdk`, `gen`, database |
| `internal/app` | all internal app/adapter packages, `gen`, `web` | `sdk/**`, global state |
| `internal/cli` | its own service interfaces, `admin`, `diag`; `sdk/lint`/`integrations/check` for `chronos check` only | `store/postgres`, engine internals, SQL drivers, other `sdk` |
| `internal/diag` | `admin` interfaces, schema helpers, `store/postgres` for schema lifecycle only | `gateway`, `backgrounds`, `sdk` |
| `internal/gateway`, `internal/streams` | domain interfaces, `auth`, `telemetry`, `gen`, `web.FS` | `store/postgres`, `backgrounds`, `sdk`, concrete engine state |
| `internal/engine` | `clock`, consumer ports, pure helpers, `gen` value types | `gateway`, `cli`, `backgrounds`, `store/postgres`, `web`, `sdk`, pgx/SQL |
| feature domains | `clock`, consumer-declared ports, other domains (acyclic) | transport, CLI, driver, `sdk`, globals |
| `internal/store/postgres` | pgx, sqlc, migrations, consumer port types | `gateway`, `cli`, `backgrounds`, `web`, `sdk` |
| `internal/backgrounds` | domains, consumer ports, `clock`, `telemetry` | `gateway`, `cli`, `store/postgres` |
| `internal/compat` | `gen`, gateway/domain contracts | engine mutation, stores, backgrounds, product APIs |
| core `sdk/**` | stdlib, minimal wire deps, `sdk/internal` | root module, `internal/**`, `gen/**` (except `sdk/proxy`) |
| `sdk/local` | core SDK + root server packages | being imported by root/core SDK |
| `sdk/integrations/**` | core SDK, own optional deps | root module, `internal/**`, other integrations |
| `deploy/controller`, `examples` | public/gen clients | root `internal/**` |

Verified: no `pkg/`, `utils`, `common`, `helpers`, `types`, `models`, `base` package in the §17 tree; `cmd/` thin with exactly one composition root (`internal/app`); `web/embed.go` owns the single `//go:embed dist`; tests beside code plus `test/{architecture,conformance,torture,e2e}` suites.
