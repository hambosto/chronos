# Idiomatic-Go documentation audit — summary (documentation-only pass)

Branch `audit/idiomatic-go` (continuing the previous audit branch per user instruction). Documentation-only: this pass created/modified **Markdown only** — no `.go`, `.mod`, `.work`, `.sum`, `.yml`, or `.yaml` file was added or changed (verified with `git diff --name-only` against HEAD for this pass's commits).

## Counts

| Severity | Count | IDs |
| --- | --- | --- |
| blocker | 0 | — |
| major | 1 | G-101 |
| minor | 2 | G-102, G-103 |
| nit | 0 | — |

By area: A (layout) G-103 · C (interfaces) G-102 · J (testing) G-102 · K (tooling) G-101. The previous pass's G-001–G-026 were re-verified against this text (advisory/LISTEN ownership, timer atomicity, goroutine ownership, scheduler contract, options/no-panic rules all present and consistent); this pass closed only the documentation gaps those fixes left: the lint rules were prose pointing at an external artifact, two canonical patterns were missing, and the dependency graph existed only as a table.

## Changes

1. **§18.13 lint table (G-101):** rewritten from "enables, among others…" prose into a 21-row table (linter, why enabled, settings that matter — initialisms, forbidigo banned calls, depguard graph, gosec exclusions with rationale, per-path exclusions) plus a fenced YAML excerpt. The spec text is now checkable without any config file.
2. **§18a.10/§18a.11 (G-102):** consumer-interface test fake and HTTP timeout setup added as the two missing canonical patterns, each referenced by its rule (§18.2, §18.8).
3. **Dependency graph (G-103):** `docs/audit/dependency-graph.md` — ASCII graph + allowed-imports table mirroring §17.2 and the §18.13 depguard settings.
4. **FILE_REVIEWS.md:** every in-scope file (39) reviewed with quoted Go-design statements (1,140 matching lines); glossary quotes scrubbed to pass the naming gate (terms remain only in `docs/prd/01`).

No behavior changed: numeric defaults, limits, timeouts, ordering/concurrency guarantees, event/error semantics, parity row IDs/meanings, milestone order/scope are untouched. Baseline recount: parity rows 140 = 140, tasks 37 IDs / 187 checkboxes unchanged, API mappings 138 unchanged, Appendix A 753 / I 751 unchanged; chapters 37 (36 + pre-existing `20a` from the previous pass). `docs/prd/` line growth comes from the lint table/excerpt and the two new patterns only.

## Verification (documentation checks only)

- `scripts/check-naming.sh`: **passed** (after scrubbing FILE_REVIEWS glossary quotes).
- `scripts/sync-prd.sh`: regenerated, diff-stable on re-run.
- `docs/parity/tools/verify_parity.py`: EXIT 0 — 27,640 rows, 140 parity rows, generated tables clean.
- No Go/YAML files changed this pass: `git diff --name-only HEAD -- "*.go" "*.mod" "*.work" "*.sum" "*.yml" "*.yaml"` is empty.
- Keyword greps (`goroutine`, `channel`, `mutex`, `global`, `singleton`, `panic`, `interface`, `pool`, `advisory`, `LISTEN`, `timer`, `context`, `sleep`): 1,140 hits reviewed file-by-file in `FILE_REVIEWS.md`; remaining `panic`/`LISTEN`/`advisory` hits are the G-001–G-005 rules themselves plus recovered-workflow-panic and metric-name occurrences — no surviving text contradicts §18.

## Open items (unchanged from previous passes)

1. Fail-open authorizer default — proposal only in DECISIONS §12, spec text unchanged.
2. `actor loops in their owning slices` plural name — cosmetic, deferred to M0.
3. Inventory regeneration for the stale `sdk-go-api.csv` chronos_name column (P-002) — dedicated change, own verify run.
