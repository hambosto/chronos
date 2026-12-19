# Reference parity recheck ledger

Date: 2026-12-19. Branch: `audit/idiomatic-go`. Goal (user-confirmed): **100% behavioral parity with the reference platform, expressed entirely in Chronos's own architecture** (the sketch architecture in `docs/design/sketches/`: one binary, gateway/engine/dispatcher/backgrounds, Postgres-only). Any PRD text that copies the reference's internal service/architecture shape instead of mapping observable behavior onto Chronos packages is a defect; any missing observable behavior is a blocker.

This ledger was committed before any PRD edit in Phase 2. Phase 3 results are appended at the end.

## Sources fetched this pass

`scripts/parity/fetch_sources.sh` executed 2026-12-19 (user-requested source fetch):

- All 20 pinned repositories cloned to the cache outside the repo and verified `cached <name> <sha>` at the exact SHAs in `docs/parity/SOURCES.md` (e.g. api `4a4b6b7…` v1.64.6, temporal `27a8c6b…` v1.33.0, sdk-go `5c881a4…` v1.53.0, cli `956fa89…` v1.11.0 — re-verified with `git rev-parse HEAD` for api/temporal/sdk-go/cli).
- Documentation snapshot: the script's GitHub-Releases API step returned HTTP 403 (unauthenticated rate limit); the external cache only was seeded with `[]` placeholders for `gh_releases_*.json` (rebuildable cache outside the repo; committed `docs/parity/releases.csv` untouched). The docs step then fetched **835 pages, 0 errors** on re-run (first run 832/835 with 3 transient TLS/timeout errors, all filled on re-run). SOURCES.md documents 834 pages — see P-003.

## Method and bulk verification

- `scripts/parity/verify.py` (Git Bash, Python 3.15): **EXIT 0** — "verify passed: 19 inventories, 27640 rows, 140 parity rows, 10 appendices, evidence/rescan clean, generated tables and PRD checks clean". Status totals: 26,262 covered, 52 added, 449 corrected, 489 excluded, 388 internal-only, 0 unverified. This already enforces per-inventory totals, uniqueness, generated-table counts, SOURCES pins, matrix/TASKS coverage, evidence/rescan artifacts, PRD mirror sync and the naming check.
- Independent mechanical joins (scripted, this pass):
  - Appendix A.1 keys: 683 unique first-column keys, **683/683 present** in `dynamic-config.csv` (684 rows = 683 covered + 1 excluded non-PostgreSQL key). VERIFIED.
  - Parity IDs: 140 unique, no duplicates, **140/140 present** in `docs/parity/evidence/row-evidence.csv` (150 rows = 140 + Appendices A–J). VERIFIED.
  - Section 7.x references: every `section 7.N` cited anywhere in the PRD has a corresponding 7.N present in files 06–09. VERIFIED (no dangling refs at baseline).
  - Stale-name greps in `docs/prd/**`: `internal/wire` 0, `GetInfo` 0, `SdkName` 0, `NewWorkflowServiceProxyServer` 0, `client.Dial` 0. VERIFIED (previous audit's renames complete in the PRD text).
  - TASKS.md: `internal/wire` 0 hits, `internal/compat` 2 hits. VERIFIED.
- Pinned-source spot checks (grep on fetched cache):
  - `workflowservice/v1/service.proto` contains exactly **123** `rpc` declarations and `operatorservice/v1/service.proto` exactly **15** at api v1.64.6 — the claimed 138 mapping is arithmetically real. VERIFIED.
  - `common/metrics/metric_defs.go:1319-1323` (temporal v1.33.0) defines `dynamic_worker_pool_scheduler_*` with no `bridge_` segment; counters get `_total` via the Chronos translation rule. See P-001.
  - No `ApiKey` RPC exists anywhere under `temporal/api` at v1.64.6 (`grep -rln ApiKey` empty); API keys are the documented Chronos local-credential convenience (row N02). See P-004.

## Discrepancies

| ID | Class | Sev | Location | Evidence | Minimum fix |
| --- | --- | --- | --- | --- | --- |
| P-001 | WRONG-MAPPING | major | `34-appendix-i`:17 (I.1 bridge family) | 15 names invented as `chronos_bridge_*` (e.g. `chronos_bridge_dynamic_worker_pool_scheduler_enqueued_tasks`, missing `_total`; `chronos_bridge_outbound_*`, `chronos_bridge_circuit_breaker_*`, `chronos_bridge_rate_limited_*` absent from `metrics.csv` entirely). Inventory: `chronos_dynamic_worker_pool_scheduler_*` (covered); pinned source `metric_defs.go:1319-1323` has no bridge segment and no bridge outbound/circuit-breaker metric defs under those names. Generated I.5 (from `metrics.csv`) already uses the correct names — I.1 hand text disagrees with I.5. | Rename the I.1 bridge family to the inventory names (drop the invented `bridge_` segment, restore `_total`); delete bridge outbound/blocked names that have no inventory row, or reword them as Chronos+-extension metrics with the X-row citation. No behavior change: metric names are the catalog contract, and I.5 already publishes the correct ones. |
| P-002 | STALE | minor | `docs/parity/sdk-go-api.csv` (10+ rows) | `chronos_name` still carries pre-audit Go spellings (`activity.GetInfo`, `worker.GetInfo`, `*.GetLogger`, `mocks.*.GetID`); PRD §9/§9.7 and sketches use `Info`, `Logger`, `ID()`. Item coverage is unaffected (rows remain `covered`); only the Chronos-name column lags G-015. | Proposal only: update the rename table in `docs/parity/tools/generate_inventories.py` and regenerate inventories in a dedicated change with its own verify run. Not executed here (27,640-row regeneration churn is disproportionate to a name-column lag; nothing in the PRD reads the stale column). |
| P-003 | UNVERIFIED | nit | `docs/parity/SOURCES.md`:62 ("834 pages") | This pass's fetch reported 835 valid URLs / 835 fetched / 0 errors, one more than documented. Likely the top-level index URL itself is counted by the script's `valid` set; `docs-pages.csv` (834 rows) is what `verify.py` enforces and it passes. | None this pass. If the generator is ever re-run, reconcile the count definition (pages vs pages+index) in SOURCES.md. |
| P-004 | CONTRADICTION (docs clarity) | minor | `10-api.md` service table; `32-appendix-g` | Extension-only methods are interleaved with parity-mapped methods without consistent marking: `CreateApiKey/ListApiKeys/RevokeApiKey` (absent from pinned api — Chronos convenience, row N02), `AlertService.*` (X10 rows are tagged, but Admin/Bridge/Activity rows are not), Direct-Activity `ExecuteActivity`, internal `RefreshWorkflowTasks`/`CloseNamespaceRestore`. A reader cannot tell which of the ~150 listed methods are the 138 parity mappings vs Chronos extensions. | Text-only: one sentence in §8 and Appendix G stating which methods are Chronos extensions (by service family) and that the 138 parity mappings are exactly `api-rpcs.csv`. No method added/removed/renamed. |
| P-005 | CONTRADICTION (docs clarity) | minor | `34-appendix-i` I.5 scope sentence; `15-observability.md`:3 | ~70 extension metric names in §15/I.1 (`chronos_job_*`, `chronos_quota_*`, `chronos_virtual_time_*`, `chronos_early_heartbeat_*`, approvals, archival, offload, streams, session workers…) have no `metrics.csv` row (correctly — the inventory is reference-only), yet I.5's generated catalog is described as "every mapped service and SDK metric name" without saying extension families live only in I.1/§15. | Text-only scope sentence in I.5 (generated catalog = reference-mapped names from `metrics.csv`; Chronos+ extension families are defined in §15/I.1 and section 10). No names changed. |
| P-006 | VERIFIED-by-design (recorded for the goal statement) | — | `03-architecture.md`, `19-repository-structure.md` | The PRD's architecture (one binary; gateway/engine/dispatcher/backgrounds; Postgres-only; `internal/compat` only for wire translation) is already Chronos-shaped, not a copy of the reference's multi-service layout — consistent with the user's goal of 100% behavior parity on a different architecture. No reference-architecture leakage found in the sections checked. | None. Phase 2 restructuring must keep it this way (structure follows the sketches, behavior follows the inventories). |

## Proposals carried (not applied)

- P-002 generator rename-table update + inventory regeneration (dedicated change, own verify run).
- Fail-open authorizer default (DECISIONS §12 proposal) — unresolved, spec text unchanged, per instructions.
- `internal/backgrounds` plural rename and staticcheck tool pinning (SUMMARY.md open items) — out of scope here.

## Phase 3 verification results

*(appended after Phase 2 edits; see commits following this one)*

