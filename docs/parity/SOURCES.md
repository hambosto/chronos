# Parity Research Sources (pinned snapshot)

Fetch date for every entry: **2026-12-18** (UTC). Clones and raw documentation pages live outside the repository at `/tmp/opencode/parity_20261218` and are reproduced by `docs/parity/tools/fetch_sources.sh`. Stable release tags are pinned as primary source versions; `main` branch commits are also recorded so changes merged after the latest tag remain traceable. Only publicly available MIT-licensed source, API definitions, tests and documentation were read. No source code, protobuf text, comments, UI assets or branding was copied into the repository.

## Repositories

| Repository | Ref used | Commit SHA | Role in inventories |
| --- | --- | --- | --- |
| `temporalio/api` | tag `v1.64.6` | `4a4b6b7f797bab07566b5cf314f4565fefbbbea5` | API RPCs, messages, enums, error details, failure model, search-attribute proto |
| `temporalio/temporal` | tag `v1.33.0` | `27a8c6b8ba594e23f2664f08d59dc4c5255c8c5b` | dynamic config, static server config, metrics, system workflows, admin diagnostics, search attributes, limits, tests |
| `temporalio/cli` | tag `v1.11.0` | `956fa894aeadb1b4697efa33d41fe0eaa71878c1` | CLI command tree, CLI tests |
| `temporalio/sdk-go` | tag `v1.53.0` | `5c881a4c9b5e729968ff4a6229a47860f4409ad0` | Go SDK API surface, SDK metrics, tests |
| `temporalio/ui` | tag `v2.61.0` | `c6d1aa5241bad0651215c935ba18fcca237f8733` | Web UI routes and UI tests |
| `temporalio/ui-server` | tag `v2.61.0` | `db64b46ebea3fc66dda189f6e2ebbd9bf3ae5120` | Web UI server API routes, auth/OIDC routes, tests |
| `temporalio/sdk-core` | tag `v1.4.0` | `7b3b3f47bfa49240a5bb07ed328ab277860ad3f6` (see note) | cross-language core behavior reference |
| `temporalio/features` | `main` | `5ce4b34960fa413473ff96fbfea150cb2b769b0b` | cross-SDK feature scenarios |
| `nexus-rpc/api` | `main` | `494165f890be9418c67dfce9c138694fe5c27855` | bridge protocol contract reference |
| `temporalio/helm-charts` | tag `v1.22.4` | `445620e05c0b57141cb3b4523e276a97ce9c9fc7` | deployment/operations reference |
| `temporalio/samples-go` | tag `v1.3.0` | `1dd7ba9cdf240e96a2665d83ddd072e645739e1b` | Go examples and client usage reference |
| `temporalio/omes` | `main` | `fd9c5de609877bee57070055e2b3ca4c8fb38fc1` | load/benchmark harness reference |
| `temporalio/temporal-worker-controller` | `main` | `1f9b4306cd0d7071f6c9686ca744271f0bebd123` | Kubernetes release controller reference |
| `temporalio/sdk-typescript` | `main` | `c706c8ee84d4920f8f650746695236501412a7fa` | cross-SDK behavior reference (T09/T23–T25) |
| `temporalio/sdk-python` | `main` | `0f207b6ce50f0e2eb2f8b5aecbe887ffeb6d920e` | cross-SDK behavior reference |
| `temporalio/sdk-java` | `main` | `5cd7c75ac475cfffc34420aa2cb8df69439651d1` | cross-SDK behavior reference |
| `temporalio/sdk-dotnet` | `main` | `df145dae9247c9a862d52d5c8225bcc70813d360` | cross-SDK behavior reference |
| `temporalio/sdk-php` | `main` | `b3fa829028ba553282a0a2332f3f0ddd1a363dc7` | cross-SDK behavior reference |
| `temporalio/sdk-ruby` | `main` | `cd4846cec1feac4644fd4127df569a7829a97ac7` | cross-SDK behavior reference |
| `temporalio/sdk-rust` | `main` | `10b3f0694408305959da3409f11f3f2d9f476054` | cross-SDK behavior reference |

Note: `sdk-core` v1.4.0 corresponds to Core v0.13.0; its commit was verified locally against the pinned tag.

Note: namespace restore job implementation (`service/worker/restorenamespace`) was observed on the recorded `main` SHA `e489b718cc6c3226a983152371f1c36c3c97fe71` but is absent from the pinned stable tag `v1.33.0`; this is recorded as a reference version gap in `docs/PARITY_AUDIT.md` and `docs/parity/system-workflows.csv` uses the `main` SHA as its source version for that row.

### Latest `main` branch SHAs observed at fetch time (2026-12-18; for drift tracking)

| Repository | `main` SHA observed |
| --- | --- |
| `temporalio/api` | `13ddbfdd06c1d987be9e07c2820150f6500b5655` |
| `temporalio/temporal` | `e489b718cc6c3226a983152371f1c36c3c97fe71` |
| `temporalio/cli` | `956fa894aeadb1b4697efa33d41fe0eaa71878c1` |
| `temporalio/sdk-go` | `bdf032d7008bd2fde2a9018672e44ef7d852d31a` |
| `temporalio/ui` | `7b7e4b048b349391e1fad624d6df2430d6cad60a` |
| `temporalio/ui-server` | `9ec2467b8a0b606c5e9ae910d0767c65f1399c66` |
| `temporalio/sdk-core` | `10b3f0694408305959da3409f11f3f2d9f476054` |
| `temporalio/features` | `5ce4b34960fa413473ff96fbfea150cb2b769b0b` |
| `temporalio/helm-charts` | `a8fa6ba5f7f6ad4f652c15f0c0f965a854ab1434` |
| `temporalio/samples-go` | `75ab4f1c6bfb0a3d2d7aac7e9c2c2f91a54f954b` |
| `temporalio/omes` | `fd9c5de609877bee57070055e2b3ca4c8fb38fc1` |
| `nexus-rpc/api` | `494165f890be9418c67dfce9c138694fe5c27855` |
| `temporalio/temporal-worker-controller` | `1f9b4306cd0d7071f6c9686ca744271f0bebd123` |
| `temporalio/sdk-typescript` | `c706c8ee84d4920f8f650746695236501412a7fa` |
| `temporalio/sdk-python` | `0f207b6ce50f0e2eb2f8b5aecbe887ffeb6d920e` |
| `temporalio/sdk-java` | `5cd7c75ac475cfffc34420aa2cb8df69439651d1` |
| `temporalio/sdk-dotnet` | `df145dae9247c9a862d52d5c8225bcc70813d360` |
| `temporalio/sdk-php` | `b3fa829028ba553282a0a2332f3f0ddd1a363dc7` |
| `temporalio/sdk-ruby` | `cd4846cec1feac4644fd4127df569a7829a97ac7` |
| `temporalio/sdk-rust` | `10b3f0694408305959da3409f11f3f2d9f476054` |

## Documentation

- Index: `https://docs.temporal.io/llms.txt` (fetched 2026-12-18; 22 section indexes under `docs/indexes/`).
- Raw Markdown pages: **834** pages fetched into `docs/pages/` from the index and every linked section index (`https://docs.temporal.io/<path>.md`).
- URLs in the index intentionally not fetched: malformed prose/example links (`/api/feedback'`, `/api/feedback?...`, backtick-punctuated `workflows.md` and `llms-full.txt`), the aggregate `https://docs.temporal.io/llms-full.txt` (about 7 MB; individual raw pages were used instead), `https://docs.temporal.io/api/mcp` (not a Markdown page), and the three `/api/retrieve?...` prompt/API query links (index examples, not documentation pages). No documentation page required for a parity item was inaccessible.
- Documentation snapshot details: 834 raw pages fetched across 22 section indexes (`llms.txt` and section index pages); every page is recorded in `docs/parity/docs-pages.csv` with fetch date and one-line feature-or-none note. No page failed to fetch.
- Primary documentation pages used for the mapping include the events, commands, failures, workflow-task errors, dynamic configuration, self-hosted defaults, workflow execution limits, catalog/filter, indexed attributes, schedules, releases/builds, worker registry, custom bridge operations/callbacks, Direct Activities, payload offload, live streams, release controller, Web UI configuration, security, embedded server, upgrade, archival, multi-cluster replication and all Go/CLI/SDK reference pages linked from `llms.txt`.

## Release history snapshots

- `docs/parity/releases.csv` indexes server releases from `v1.20.0` through `v1.33.0` (including patch releases) plus the last 100 releases of the Go SDK, CLI, Web UI and Web UI Server fetched from the GitHub Releases API on 2026-12-18. JSON snapshots are stored in `/tmp/opencode/parity_20261218/gh_releases_*.json` and are refreshed by `docs/parity/tools/fetch_sources.sh`.
- Server `v1.33.0` was published on 2026-12-17 and is the first stable tag containing namespace-scoped indexed-attribute aliases work, relative-time catalog filtering, standalone bridge operations GA flags, time-skipping pre-release, poller-autoscaling default changes and gradual partition movement. All are mapped in the inventories and audit.
