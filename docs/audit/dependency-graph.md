# Dependency graph (section 17.2)

Arrows mean "imports". Acyclic; the composition root is the only concrete-wiring package. This graph is the human-readable twin of the §17.2 table and the §18.13 `depguard` settings; keep all three in sync.

```
cmd/chronos
  └─> internal/bootstrap ─────────────────────────────────────────────┐
internal/commandline ──(its own service interfaces)──> implemented by     │
internal/diagnosticsnostics ──> internal/administrationistration, schema-lifecycle helpers        │
                                                               │
internal/gateway ──> internal/auth, internal/observability, gen, web.FS
internal/stream ──> domain ports, internal/observability        │
internal/workflowexecution ──> consumer port interfaces (no clock pkg)       │
feature domains (catalog, rules, virtual, releases, bridge,      │
  alerts, offload, provision, registry, sessions, completion,    │
  heartbeat, control, restore, queue, principal,                 │
  jobs, groups, approvals, declarative, archival, quotas)        │
  └─> consumer-declared port interfaces (DB timestamps as values),│
      other feature domains (acyclic order)                       │
actor loops in their owning slices ──> domain packages, consumer ports, telemetry
internal/persistence/postgres ──> pgx, sqlc queries, migrations,
  consumer-declared port interfaces (never a shared ports pkg)
internal/wirecompatibility (T10 only) ──> gen, gateway/domain contracts
                                                               │
internal/bootstrap wires the shapes:                                   │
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
| `cmd/chronos` | `internal/bootstrap` only | other `internal/*`, `sdk`, `gen`, database |
| `internal/bootstrap` | all internal app/adapter packages, `gen`, `web` | `sdk/**`, global state |
| `internal/commandline` | its own service interfaces, `admin`, `diag`; `sdk/lint`/`integrations/check` for `chronos check` only | `store/postgres`, engine internals, SQL drivers, other `sdk` |
| `internal/diagnosticsnostics` | `admin` interfaces, schema helpers, `store/postgres` for schema lifecycle only | `gateway`, `backgrounds`, `sdk` |
| `internal/gateway`, `internal/stream` | domain interfaces, `auth`, `telemetry`, `gen`, `web.FS` | `store/postgres`, `backgrounds`, `sdk`, concrete engine state |
| `internal/workflowexecution` | consumer ports, pure helpers, `gen` value types (no clock package) | | `gateway`, `cli`, `backgrounds`, `store/postgres`, `web`, `sdk`, pgx/SQL |
| feature domains | consumer-declared ports, other domains (acyclic) | | transport, CLI, driver, `sdk`, globals |
| `internal/persistence/postgres` | pgx, sqlc, migrations, consumer port types | `gateway`, `cli`, `backgrounds`, `web`, `sdk` |
| `actor loops in their owning slices` | domains, consumer ports, `telemetry` | | `gateway`, `cli`, `store/postgres` |
| `internal/wirecompatibility` | `gen`, gateway/domain contracts | engine mutation, stores, backgrounds, product APIs |
| core `sdk/**` | stdlib, minimal wire deps, `sdk/internal` | root module, `internal/**`, `gen/**` (except `sdk/proxy`) |
| `sdk/local` | core SDK + root server packages | being imported by root/core SDK |
| `sdk/integrations/**` | core SDK, own optional deps | root module, `internal/**`, other integrations |
| `deploy/controller`, `examples` | public/gen clients | root `internal/**` |

Verified: no `pkg/`, `utils`, `common`, `helpers`, `types`, `models`, `base` package in the §17 tree; `cmd/` thin with exactly one composition root (`internal/bootstrap`); `web/embed.go` owns the single `//go:embed dist`; tests beside code plus `test/{architecture,conformance,torture,e2e}` suites.
