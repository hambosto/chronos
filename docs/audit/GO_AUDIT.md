# Go idiomatic-design findings (documentation-only pass)

Scope: `docs/prd/00`–`35`, `PRD.md`, `TASKS.md`, `AGENTS.md`, `docs/DECISIONS.md` — read file by file (`FILE_REVIEWS.md`). This pass is documentation-only: no `.go`/`.mod`/`.work`/`.sum`/`.yml`/`.yaml` file was created or modified (verified in Phase 6). Severity: **blocker** = design cannot work / data loss / deadlock / leak; **major** = non-idiomatic with long-term cost; **minor**/**nit** = polish. Short names refer to `SOURCES.md`. Findings G-001–G-026 from the previous branch were re-verified against this text and are not re-listed; the deltas below are what this pass found beyond them.

## Already good — preserve

- One transaction per state change with expected `db_version`; history/catalog/tasks/timers/outbox together; no dual writes (`03` I2, `19` §17.1).
- `SKIP LOCKED` claims, dedicated LISTEN connection + poll fallback, session advisory locks on dedicated connections only (`03`, `20` §18.7).
- Pure engine core, thin gateway/CLI, one composition root, hand wiring (`19`).
- Injected `clock.Clock`, sender-closes-channel, bounded errgroup lifecycle, `-race`/`goleak` intent (`20`).
- Separate SDK module, nested modules for optional deps, `sdk/internal` off the public contract (`19`).
- Deterministic scheduler contract with rejection rationale for iter/state-machines (`20a` §18a.5).

## Findings

| ID | Area | Sev | Location | Finding | Why it matters (source) | Fix | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| G-101 | K | major | `20` §18.13 | Lint configuration was prose-only ("enables, among others…") pointing at an external artifact; not a normative table a reviewer can check against the code. | CodeReview (reviewable rules) | §18.13 rewritten as a 21-row linter/why/settings table plus a fenced YAML excerpt stating every rule deterministically (gofumpt/goimports formatters, errcheck `check-blank`, revive initialisms, forbidigo banned calls, depguard graph, gosec exclusions with rationale, per-path exclusions). | resolved |
| G-102 | C,J | minor | `20a` (missing patterns) | §18a lacked two required canonical patterns: consumer-interface test fake and HTTP timeout setup; rules in §18.2/§18.8 pointed at nothing. | CodeReview (examples) | Added §18a.10 (hand-written fake for `engine.TaskSource`) and §18a.11 (validated `http.Server` timeouts), each with the two-line explanation the matched rule requires. | resolved |
| G-103 | A | minor | `19` §17.2 (text table only) | Dependency graph existed only as a prose table; no graph artifact to verify cycles against. | ModuleLayout | `docs/audit/dependency-graph.md` added: ASCII graph + allowed-imports table mirroring §17.2 and the §18.13 depguard settings (including the G-010 consumer-interface fix and the `sdk/proxy` gen boundary). | resolved |
