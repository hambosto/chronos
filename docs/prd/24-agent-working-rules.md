## 22. Agent Working Rules

- Work milestone by milestone. After each, run lint, the full test suite and the conformance suite, fix failures, update `docs/PARITY.md` and `docs/DECISIONS.md`, then commit.
- Test first for parity rows: write the failing conformance scenario, then implement.
- Follow the naming policy and Go engineering standards. Run `make lint` and the naming check before every commit.
- Use `gopls` for code intelligence: symbol references before any definition change, diagnostics after every edit, and test only the changed packages. Use `godig` (pkg.go.dev) for versions, importers, licenses and CVEs of candidate dependencies — prefer it over guessing from memory or web search. Load Go skills selectively by the routing table (relevant skill per task), never all skills at once; where a skill conflicts with this PRD, the PRD wins and the deviation is recorded in the PRD chapter itself (sections 2, 18.2, 18.9, 18.11).
- Refactoring: never mix structural and behavioral changes in one commit; prefer `gopls` Rename/Inline for multi-site renames and re-grep reflection/tag references (protojson, mapstructure, sqlc) after any rename; type aliases (`type A = B`) are used only when moving published SDK API, never for sketch promotion (sketch names are throwaway).
- Never fabricate benchmark numbers, test results or parity claims. `PARITY.md` is generated from test results.
- When behavior is ambiguous, consult the reference platform's public documentation, observable behavior and public MIT-licensed source code, choose the safest interpretation, record the decision in `docs/DECISIONS.md`, and keep the resulting requirement self-contained in Chronos names. Reading source and tests is permitted; copying source code, protobuf files, comments, strings, UI assets or branding into this repository is forbidden.
- Keep handlers thin. State transitions live in `internal/execution` and are testable without HTTP or a database.
- Every state change goes through one transaction function that takes the expected `db_version`. No code path updates executions, history, tasks and the catalog separately.
- Handle every error with context. Keep dependencies minimal and justify each in `DECISIONS.md`.
- If a requirement is infeasible or contradictory, choose the smallest safe interpretation, document it, and continue.
- **Definition of done (Tier 1 gate):** all Tier 1 rows pass in the conformance suite, the torture test passes, CI is green on Postgres 15, 16 and 17, benchmarks and docs are complete with real numbers, the README is finished, the rolling build from `main` is published, and the demo is deployed (or its deployment config and instructions are committed if credentials are unavailable).
- **Definition of done (Tier 3 gate, parity complete):** every row in section 3.1 passes its conformance test, the final audit finds no unmapped feature, the torture and replication tests pass, benchmarks are refreshed, and the README states the date of the audit.

---

