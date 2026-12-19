# Independent parity rescan (2026-12-18)

This report is produced by `docs/parity/tools/rescan.py` from the pinned cache described in
`docs/parity/SOURCES.md`. The scanner walks documentation and source files directly and
compares every discovered item with the corresponding inventory CSV; it does not import the
inventory generator. Feature markers include `experimental`, `preview`, `pre-release` and
`deprecated`, plus boolean feature flags, routes, dynamic configuration keys, RPCs, messages,
enums, CLI commands and cross-SDK feature scenarios.

## Summary

- Checks run: 13
- Discovered items scanned: 3703
- Unmapped items: 0
- Missing inventory/source mismatches: 0
- Overall unmapped: 0
- Zero-unmapped result: PASS

## Checks

| Check | Source | Discovered | Mapped | Unmapped | Missing | Inventory-only | Notes | Result |
| --- | --- | ---: | ---: | ---: | ---: | --- | --- | --- |
| Documentation snapshot pages | `docs/pages/**/*.md` | 834 | 834 | unmapped=0 | 0 | 0 | every raw documentation page is listed in docs-pages.csv | PASS |
| Documentation feature-marker pages | `docs/pages/**/*.md marker scan` | 220 | 220 | unmapped=0 | 0 | n/a (subset check) | experimental/preview/pre-release/deprecated marker pages | PASS |
| Documentation feature-flag pages | `docs/pages/**/*.md feature-flag scan` | 12 | 12 | unmapped=0 | 0 | n/a (subset check) | pages mentioning feature flags | PASS |
| Documentation page marked RPCs | `api/**/service.proto comments` | 22 | 22 | unmapped=0 | 0 | n/a (subset check) | RPCs annotated experimental/preview/pre-release/deprecated | PASS |
| API service RPCs | `api/**/service.proto` | 138 | 138 | unmapped=0 | 0 | 0 | both service protos | PASS |
| API enum types | `api/temporal/api/**/*.proto` | 77 | 77 | unmapped=0 | 0 | 0 | all enum declarations | PASS |
| API enum values | `api/temporal/api/**/*.proto` | 467 | 467 | unmapped=0 | 0 | 0 | all enum constant declarations including sentinels | PASS |
| API messages (including nested) | `api/temporal/api/**/*.proto` | 726 | 726 | unmapped=0 | 0 | 0 | top-level and nested message declarations | PASS |
| Dynamic configuration keys | `temporal/common/dynamicconfig/constants.go` | 684 | 684 | unmapped=0 | 0 | 0 | all New*Setting constructor keys | PASS |
| Boolean feature flags | `temporal/common/dynamicconfig/constants.go` | 182 | 182 | unmapped=0 | 0 | n/a (subset check) | New*BoolSetting subset of dynamic configuration | PASS |
| Web UI routes | `ui/src/routes/**/+page.* and +server.ts` | 76 | 76 | unmapped=0 | 0 | 0 | route files excluding route groups | PASS |
| Cross-SDK feature scenarios | `features/features/**/feature.go` | 95 | 95 | unmapped=0 | 0 | 0 | feature directory names | PASS |
| CLI command paths | `cli/internal/temporalcli/commands.yaml` | 170 | 170 | unmapped=0 | 0 | 1 allowed | docs-only excluded managed-cloud command group | PASS |

Evidence rows for the 140 parity rows and appendices A-J are generated separately by
`docs/parity/tools/build_evidence.py` into `docs/parity/evidence/row-evidence.csv`.
