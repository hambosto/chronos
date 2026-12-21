# Parity research tooling

All scripts live in one place: `scripts/` (`check-naming.py` at the root; parity tooling here in `scripts/parity/`, all Python). These entry points reproduce and verify the source-complete parity inventories under `docs/parity/`. Reference names inside the tools remain confined to the policy-allowed parity directory's outputs (`docs/parity/**`); the tools themselves must stay free of reference-branded names outside data they read from the pinned cache (`scripts/check-naming.py` scans everything except `docs/parity/**`). The former `docs/parity/tools/` split and the `.sh` wrappers were removed (2026-12-21, owner direction: one scripts home, Python only). No reference source code, protobuf text, comments, strings, UI assets or branding is copied into the product specifications.

## Scripts

- `scripts/parity/fetch_sources.py [cache_dir]` — clones the pinned source repositories (default cache `/tmp/opencode/parity_20261218`), downloads the documentation snapshot and release JSON snapshots, and writes `docs/urls.txt` for the cached pages. It skips already cached clones and downloads.
- `scripts/parity/generate_inventories.py [--cache-dir DIR] [--only NAME ...]` — regenerates every CSV in `docs/parity/` from the pinned snapshot. Every row has the required columns: `item`, `kind`, `source_path_or_url`, `source_version`, `notes`, `chronos_name`, `prd_location`, `status`.
- `scripts/parity/render_reference_tables.py` — deterministically renders the marked generated blocks in `docs/prd/26-appendix-a-limits-and-defaults.md` (dynamic configuration), `docs/prd/28-appendix-c-event-catalog.md` (event types), `docs/prd/29-appendix-d-commands-and-failures.md` (command types, failure causes, typed API errors) and `docs/prd/34-appendix-i-metrics-ui-security.md` (metric catalog). It is idempotent.
- `scripts/parity/build_evidence.py [--cache-dir DIR]` — builds `docs/parity/evidence/row-evidence.csv` with 150 mapped evidence rows: all 140 parity row IDs plus Appendices A-J. Mapped rows summarize inventory references and source samples; rows without natural inventory references carry curated pinned documentation/source paths; Chronos+ rows cite intentional extension in PRD section 10.
- `scripts/parity/rescan.py [--cache-dir DIR]` — independently scans the pinned source and documentation cache (RPCs, enums, messages, dynamic-config keys and feature flags, docs pages and feature markers, UI routes, cross-SDK features, CLI commands) without importing the generator and writes `docs/parity/evidence/rescan-report.md` with an explicit zero-unmapped result; exits non-zero on any unmapped or missing item.
- `scripts/parity/verify_parity.py` — checks CSV headers, nonblank cells, exact per-inventory totals and statuses, statuses and exclusion/internal justification, unique inventory items, allowed reference names, PRD path references, generated table counts, SOURCES pins and the 834-page snapshot, parity matrix row IDs/counts and milestone/TASKS coverage, evidence/rescan artifacts, PRD mirror sync, forbidden deferral wording, documented totals and the naming check.

## Order of operation

```sh
python scripts/parity/fetch_sources.py       # optional if the pinned cache already exists
python scripts/parity/generate_inventories.py
python scripts/parity/build_evidence.py
python scripts/parity/rescan.py
python scripts/parity/render_reference_tables.py
python scripts/parity/verify_parity.py
python scripts/check-naming.py
```

(Run from the repository root; the tools locate the root from `__file__`, so no `cd` is needed.)

## Inventories

There are 19 inventory CSVs under `docs/parity/` covering API RPCs, messages and enums; events/commands; failure causes; dynamic configuration; metrics; server configuration; system workflows; admin tools; CLI; UI; Go SDK API and cross-SDK features; tests; documentation pages; releases; catalog attributes; and errors/limits. Each CSV uses the statuses `covered`, `added`, `corrected`, `excluded`, `internal-only` or `unverified`; exclusions carry their reason in `notes`, and `internal-only` is restricted to non-user-reachable sentinels or metadata. The current snapshot has 27,640 rows: 26,262 covered, 52 added, 449 corrected, 489 excluded, 388 internal-only and 0 unverified. Row-level proof lives in `docs/parity/evidence/row-evidence.csv` and the independent scan report in `docs/parity/evidence/rescan-report.md`.

## Reference table locations

- `docs/prd/26-appendix-a-limits-and-defaults.md` — section A.1 dynamic configuration key/scope/default table.
- `docs/prd/28-appendix-c-event-catalog.md` — section C.1 event-type enumeration.
- `docs/prd/29-appendix-d-commands-and-failures.md` — sections D.4 command enumeration, D.5 failure-cause/resource-exhaustion catalog and D.6 typed API error-detail catalog.
- `docs/prd/34-appendix-i-metrics-ui-security.md` — section I.5 service and SDK metric reference.
