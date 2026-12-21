# PRD: Chronos, a Postgres-native Durable Execution Platform

**Audience:** an autonomous AI coding agent. Build the whole project end to end. Where this document is explicit, follow it exactly. Where it is silent, choose the simplest option that meets the acceptance criteria and record the decision in `docs/DECISIONS.md`.

**Portfolio goal:** a repo a recruiter understands in 30 seconds and an engineer respects after 10 minutes. Every requirement serves one of: correctness, demonstrability, measurability.

**Parity policy (read first).** Chronos targets the full feature set of the open-source reference platform's server, API, CLI, Web UI, Go SDK and language-neutral SDK behaviors as documented in `docs/PARITY_AUDIT.md` and `docs/parity/`: the same programming model (durable workflows rebuilt by replaying an event history, activities, signals, queries, updates, timers, child workflows, schedules, versioning) and the same delivery guarantees. Reading the reference platform's public MIT-licensed source code, API definitions, tests and documentation is permitted for building inventories and understanding exact externally observable behavior. Copying source code, protobuf files, comments, strings, UI assets or branding into this repository is forbidden. Every requirement in this PRD is written in Chronos's own words and names and must be self-contained; never require a reader to consult reference source or documentation to implement it. Chronos claims 100% parity only when every inventory item pinned in `docs/parity/` is mapped, every row in section 3 passes its conformance test, and the final parity audit finds no unmapped feature. Parity is gated in three tiers (Tier 1, then 2, then 3) under a rolling-release model — there are no versioned releases or tags (section 19) — and is tracked row by row in `docs/PARITY.md`.

**Naming policy.** Chronos uses its own names for concepts that are specific or branded in the reference platform (glossary in section 2.1). Generic words such as workflow, activity, timer, signal, query, update, schedule, namespace and task queue are kept. Reference names may appear only in the glossary (`docs/prd/01-tech-stack-and-glossary.md`), `docs/PARITY_AUDIT.md`, `docs/parity/**`, and the wire compatibility layer (T10, `internal/wire/`); short field or enum identifiers in `docs/parity/**` are allowed for traceability. No Chronos API, package, table, event, metric, command or CLI flag may use a reference-branded name; compensation helpers are always a compensation plan. `scripts/check-naming.py` enforces these locations for code surfaces (documentation prose is governed by review, not the gate).

---

## 1. Product Overview

Chronos lets developers write long-running, reliable business logic as ordinary Go code. The code (a *workflow*) runs on the developer's own workers. Chronos persists every step as an append-only event history in PostgreSQL. After a crash, deploy or timeout, the worker re-executes the code deterministically against that history to rebuild its state and carry on. Side effects such as API calls run as *activities* with retries and timeouts. Persistence follows Temporal's two-store model on one backend: PostgreSQL serves both the default history/metadata store and the catalog visibility store (section 18.7; DECISIONS §21 — depth over breadth), and one binary runs the server, the API and the embedded web UI.

**One-line pitch:** *"Durable execution with just Postgres: reliable long-running workflows in a single binary, with a live dashboard and a high-throughput jobs API."*

### 1.1 Goals

1. Durable execution through event sourcing and deterministic replay, with every feature in section 3, delivered through three tier gates (rolling builds, section 19).
2. Chronos+ features that the reference platform does not offer (section 3.2).
3. Postgres as the only dependency, with strongly consistent listings (the catalog changes in the same transaction as execution state).
4. Excellent developer experience: single binary, dev mode, test environment with time skipping, determinism linter, scaffolding, clear docs.
5. Proven guarantees: conformance suite, replay corpus, chaos and torture tests, published benchmarks.
6. A live demo, CI, rolling releases, and a README that sells the project in 30 seconds.

### 1.2 Non-goals

- Any persistence/visibility backend other than PostgreSQL (single PostgreSQL backend for both stores — depth over breadth, recorded divergence DECISIONS §21) and managed-cloud-only features (section 3.3).
- Exactly-once activity execution. Activities are at-least-once; workflows are effectively exactly-once through replay.
- Running user code inside the server.
- SDKs for other languages before the Tier 3 gate (Go is Tier 1, TypeScript Tier 2, the rest Tier 3).

### 1.3 Personas

- **Application developer:** writes workflows and activities in Go, wants simple typed APIs and fast local testing.
- **Operator:** watches executions, debugs failures, resets and replays, manages namespaces, releases and limits.
- **Recruiter or interviewer:** opens the README, sees the demo, reads the architecture and benchmark pages.

---

