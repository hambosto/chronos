# AGENTS.md

## Project

Chronos is a Temporal-parity durable execution platform: Go workflows run on developer-owned workers, every step is persisted as an append-only event history, and deterministic replay rebuilds state after crashes, deploys or timeouts. One binary serves the API, gateway, dispatcher, background workers and embedded React web UI, backed by PostgreSQL persistence (Temporal's two-store model: a default history/metadata store plus a catalog visibility store in the same database). The public Go SDK is a separate module, and Tier 2/3 add a TypeScript SDK, wire compatibility and further SDKs. Chronos+ adds the jobs fast path, concurrency groups, declarative workflows, approvals, triggers, visual debugging, alerting and developer tooling. The authoritative specification is split verbatim under `docs/prd/`; read this file, the relevant chapter and the relevant entries in `docs/DECISIONS.md`/`docs/PARITY_AUDIT.md` before acting.

## Tech stack, build and run

- Go 1.27.5 per `go.mod` (PRD requires Go 1.27+; install tools only with `go install <pkg>@latest` (`buf`, `sqlc`, `golangci-lint`, `goreleaser`, `gofumpt`, `goimports`, `govulncheck`, `protoc-gen-go`, `protoc-gen-connect-go`; never `go get -tool`, never pinned)); server module, separate `api/` module (generated code) and `sdk/` module joined locally by `go.work` (gitignored, never committed; committed local replaces wire the modules); examples module; TypeScript SDK on Node 26 LTS+.
- PostgreSQL 17 only via `pgx/v5` v5.13.0/`pgxpool`/`sqlc` v1.32.0/`golang-migrate` v4.20.1 (the single supported backend for both stores, DECISIONS §21 — depth over breadth; no other persistence or catalog backend is implemented); ConnectRPC `connectrpc.com/connect/v2` v2.2.0 (gRPC/gRPC-Web/JSON from one handler) + stdlib `net/http` single mux (Connect RPCs + UI/SSE/admin/health; Gin removed, DECISIONS §89) + protobuf v1.36.12 + `buf` v2 (root workspace, no external proto deps, no Nix) + Viper `github.com/spf13/viper` v1.21.0 for configuration; `go.uber.org/zap` v1.28.0, Prometheus `client_golang` v1.25.0, OpenTelemetry Go v1.48.0; React 19.3.1 + TypeScript 7.0.2 + Vite 8.4.4 + TanStack Query 5.108.8 + Tailwind CSS 4.3.5 + `@xyflow/react` 13.1.0, SSE, embedded web assets.
- Commands: `docker compose up`, `make dev`, `make generate`, `make test`, `make conformance`, `make torture`, `make bench`, `make lint`, `chronos migrate`, `chronos server`, `chronos dev [--demo] [--skip-time]`, `chronos check ./...`, `go test ./...`.

## Hard rules (never violate)

- Source-reading policy: reading the reference platform's public MIT-licensed source, API definitions, tests and docs is permitted to build inventories and understand exact externally observable behavior; never copy source code, protobuf files, comments, strings, UI assets or branding into this repository. Use Chronos names from PRD 2.1 and `docs/DECISIONS.md` everywhere in APIs, packages, tables, events, metrics, CLI and UI; reference names are allowed only in the glossary (`docs/prd/01-tech-stack-and-glossary.md`), `docs/PARITY_AUDIT.md`, `docs/parity/**` and the T10 compat layer (`internal/wire/**`). No deferrals or unverified claims.
- PostgreSQL is the only persistence and visibility backend (recorded divergence, DECISIONS §21/§56; there is no datastore plugin selection, `Plugin` field, or other-backend config). Managed-cloud-only features and `cloudUi`, and the two excluded companion tools (separate gRPC proxy and schema/code generator), are out of scope; never implement them or copy them.
- Never edit `go.mod` or `go.sum` manually. Add, upgrade or remove dependencies only with `go get` commands (`go get module@version`, `go get -u ./...`), install tools only with `go install package@latest` (never `go get -tool` — no tool directives in any `go.mod`), manage workspace files with `go work use|sync|edit`, then run `go mod tidy`; commit the resulting module files. Do not install unversioned global tools.
- One transaction function per state change with expected `db_version`; history is append-only with dense event IDs; mutable state must rebuild from history; catalog, tasks, timers and outbox change in the same transaction; never dual-write.
- Activities and jobs are at-least-once; workflows are effectively exactly-once through deterministic replay. Handlers stay thin; state transitions live in `internal/execution` and are testable without HTTP or a database.
- Test first for every parity row: write `TestConformance_<ID>_...` before implementation. `docs/PARITY.md` is generated only from test results; never fabricate benchmarks, test results or parity claims.
- Follow milestone order M0–M14 from PRD 20; M14 starts only after M13b is green and a fresh parity audit; re-audit before the Tier 3 gate. Rolling release: no versioned API packages (no v1/v2) and no release or module tags anywhere — builds are identified by VCS revision only. Do not claim 100% parity before every section 3.1 row passes plus a clean audit.
- Apply `docs/DECISIONS.md` resolutions exactly: e.g. pending bridge operations default 30 (documented) over newer 2,000; Direct bridge calls enabled by default but unsupported on global namespaces; Go/TypeScript callback handlers are required extensions; worker settings, activity-rule trigger/force-scan, durable heartbeat bindings, session workers, early heartbeat and completion pagination are fully implemented even where the reference server/SDK is partial; external-storage failures map to `OffloadFailure`/`ExternalStorageError`; `authentication_context` is never sensitive and never stored in the catalog; UI `refreshInterval` reloads config (not data).
- Respect `docs/PARITY_AUDIT.md` section 5.1 reference gaps and section 6 exclusions; keep `docs/DECISIONS.md` and `docs/PARITY_AUDIT.md` intact, appending new decisions instead of overwriting or restructuring them. Run `make lint` and the naming check before every commit.

## PRD chapter index (`docs/prd/`, numbered files are verbatim PRD sections)

Section 7 is split into four files because it is 164 KB / 293 lines: `06` covers 7.1–7.14, `07` covers 7.15–7.23, `08` covers 7.24–7.31 and `09` covers 7.32–7.37.

- `00-overview.md` Title + 1 Product Overview · `01-tech-stack-and-glossary.md` 2 Tech Stack + 2.1 Glossary
- `02-parity-matrix-and-scope.md` 3 Parity Matrix/Scope · `03-architecture.md` 4 Architecture
- `04-event-and-command-model.md` 5 Events/Commands · `05-data-model.md` 6 Data Model
- `06-execution-semantics-01-14.md` 7.1–7.14 · `07-execution-semantics-15-23.md` 7.15–7.23
- `08-execution-semantics-24-31.md` 7.24–7.31 · `09-execution-semantics-32-37.md` 7.32–7.37
- `10-api.md` 8 API · `11-go-sdk.md` 9 Go SDK
- `12-chronos-plus.md` 10 Chronos+ · `13-web-ui.md` 11 Web UI
- `14-cli.md` 12 CLI · `15-observability.md` 13 Observability
- `16-non-functional-requirements.md` 14 NFR · `17-testing-strategy.md` 15 Testing
- `18-benchmarks.md` 16 Benchmarks · `19-repository-structure.md` 17 Repository Structure
- `20-go-engineering-standards.md` 18 Go Standards · `21-delivery-and-devex.md` 19 Delivery/DevEx
- `22-milestones-and-acceptance.md` 20 Milestones · `23-readme-requirements.md` 21 README
- `24-agent-working-rules.md` 22 Agent Rules · `25-beyond-parity-and-exclusions.md` 23 Beyond Parity/Exclusions
- `26-appendix-a-limits-and-defaults.md` Appendix A · `27-appendix-b-timeouts-retries-policies.md` Appendix B
- `28-appendix-c-event-catalog.md` Appendix C · `29-appendix-d-commands-and-failures.md` Appendix D
- `30-appendix-e-catalog-and-filter.md` Appendix E · `31-appendix-f-schedules.md` Appendix F
- `32-appendix-g-api-catalog.md` Appendix G · `33-appendix-h-cli-catalog.md` Appendix H
- `34-appendix-i-metrics-ui-security.md` Appendix I · `35-appendix-j-sdk-parity.md` Appendix J

## Working rules

- Work one milestone per session: implement its `TASKS.md` items strictly in order (each item's Accept criteria verified and committed — one commit per item — before the next; never mix structural and behavioral changes in one commit); continue within the milestone without reconfirmation, stopping only on ambiguity/contradiction or a failing Accept you cannot root-cause. Every milestone starts in a fresh session: at kickoff read `AGENTS.md`, the entire `docs/DECISIONS.md`, `docs/PARITY_AUDIT.md`, `TASKS.md`, and the entire `docs/prd/` corpus completely before writing any code (PRD §22/DECISIONS §92 — agents that read only their task chapter miss cross-cutting rules and hallucinate). During implementation, re-read the relevant PRD chapter file(s) for the current item plus the referenced `docs/DECISIONS.md` and `docs/PARITY_AUDIT.md` entries fresh from disk per task. Do not rewrite unrelated chapters.
- Never implement outside the current task's scope. Complete its acceptance criteria, update the relevant conformance tests and `docs/PARITY.md` generation inputs, tick the task, and record open dependencies rather than silently expanding scope.
- Ask the user instead of guessing when a requirement is ambiguous, contradictory or missing a needed choice. After resolution, record every new technical decision in `docs/DECISIONS.md` with its rationale and affected PRD section; do not edit existing decisions to erase history.
- Preserve the PRD's fixed stack and dependency rules, keep generated code in sync via `make generate`, run relevant tests with `-race`/`goleak`, and update `docs/DECISIONS.md` for any new dependency, schema index or trade-off.
- Follow `docs/prd/20` (Go engineering standards) and the canonical patterns in `docs/prd/20a`; start implementation from the compiled sketches in `docs/design/sketches/` (promote them into the real packages; change them only via a `docs/DECISIONS.md` entry). Lint configuration is the root `.golangci.yml` (canonical, materialized from PRD §18.13; `docs/design/golangci.yml` is a synced copy).
