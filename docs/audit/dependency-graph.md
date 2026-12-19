# Dependency graph (section 17.2, verified against the sketches)

Arrows mean "imports". The graph is acyclic; the only concrete-wiring package is the composition root. This file is the human-readable twin of the `depguard` rules in `docs/design/golangci.yml` and the table in `docs/prd/19-repository-structure.md` §17.2 — keep all three in sync (G-010/G-013 fixes are marked ★).

```
cmd/chronos
  └─> internal/app ─────────────────────────────────────────────┐
internal/cli ──(its own service interfaces)──> implemented by     │
internal/diag ──> internal/admin, schema-lifecycle helpers        │
                                                               │
internal/gateway ──> internal/auth, internal/telemetry, gen, web.FS
internal/streams ──> domain ports, internal/telemetry        │
internal/engine ──> internal/clock, consumer port interfaces ★   │
feature domains (catalog, rules, virtual, releases, bridge,      │
  alerts, offload, provision, registry, sessions, completion,    │
  heartbeat, control, restore, queue, principal,                 │
  jobs, groups, approvals, declarative, archival, quotas)        │
  └─> internal/clock, consumer-declared port interfaces ★,        │
      other feature domains (acyclic order)                       │
internal/backgrounds ──> domain packages, consumer ports, clock, telemetry
internal/store/postgres ──> pgx, sqlc queries, migrations,
  consumer-declared port interfaces ★ (never a shared ports pkg)
internal/compat (T10 only) ──> gen, gateway/domain contracts ★
                                                               │
internal/app wires the sketches' shapes:                         │
  - engine.ExecutionStore implemented by store/postgres          │
  - app.RunAll supervises gateway/dispatcher/backgrounds ◀───────┘

sdk (core module): client, worker, workflow, activity, testsuite,
  interceptor, converter, approval, jobs, bridge, session,
  streams, offload, virtualtime, agent, lint
  └─> sdk/internal (replay, scheduler, wire conversion — not public)
  └─> stdlib + minimal protobuf/wire deps only
  sdk/proxy ──> gen (the one SDK package allowed to, G-013)
  sdk/local (nested module) ──> core SDK + server composition (never imported back)
  sdk/integrations/** (nested modules) ──> core SDK public packages only
deploy/controller ──> gen/public clients + Kubernetes libs (never internal/)
examples ──> public SDK only
```

## Rules verified

- **No cycles.** The previous `internal/cli → internal/app → internal/cli` cycle (G-010) is broken: `cli` declares the interfaces, `app` adapts. `store/postgres` imports consumer interfaces (engine/feature packages), never the reverse.
- **No dumping grounds.** No `utils`/`common`/`helpers`/`types`/`models`/`interfaces`/`base` package appears in section 17's tree; `internal/store/store.go` (shared ports) was deleted — `internal/store/` now contains only `postgres/`.
- **Layer-named packages:** none. `internal/backgrounds` (plural) is the one survivor; it names a responsibility group (the loops), is documented as a composition of domain loops in §17.1, and renaming it is a behavior-neutral cosmetic change deferred to M0 scaffolding rather than churned here.
- **Public vs internal:** everything under the root module's `internal/` is unimportable externally; `gen/` is importable by path of the module system but is documented unsupported-for-direct-use except `sdk/proxy` and `internal/compat` (depguard-enforced on the SDK side). The SDK core never imports `internal/` or `gen/` (depguard rules `sdk-must-not-import-server`).
- **Composition root:** exactly one (`internal/app`). `cmd/chronos` imports only `internal/app`. `web/embed.go` owns the single `//go:embed dist` in the assets' own package; `internal/gateway/ui` only serves the FS.
- **Test code:** unit tests beside code (`_test.go`, external test packages), helpers in the consuming test files; cross-package suites under `test/{conformance,torture,e2e,architecture}`. No `internal/testutil`-style dumping ground is specified; shared harness code lives in the owning suite package (section 15).
- **Sketches:** every package named in section 17 that has a public or port-shaped surface appears in `docs/design/sketches/` or is named as a consumer of a sketched port (gateway/dispatcher/store covered by `internal/app` + `internal/engine` + `internal/store` shapes). The sketches module imports nothing outside stdlib + `x/sync`/`goleak` (tools/test only).
