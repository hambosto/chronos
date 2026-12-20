# Go Skills Audit — PRD + Design Sketches vs `samber/cc-skills-golang`

- **Date:** 2026-12-20 · **Baseline commit:** `59892ec` · **Auditor:** OpenCode agent (5 parallel audit subagents + main-agent verification)
- **Method:** every installed skill's `SKILL.md` was read in full before judging (main agent re-read the core skills per phase; subagents read their clusters in full, cluster 1 also read `references/*.md`). The entire `docs/prd/` (37 files, ~731 KB) and all sketch files were audited rule-by-rule. Ambiguity counted as Silent. Sketch stub bodies (`return nil`) were not counted as violations; sketches were flagged only where the shape contradicted its own stated contract.
- **Result:** the PRD text mostly complied (often stricter than the skills). Real defects were concentrated in (a) missing normative rules (Silent), (b) sketch shapes contradicting the PRD, and (c) eight skill-vs-PRD conflicts resolved by owner decision and recorded in the PRD (see §5). All Violates/Silent document items were fixed in Part 3 (§6); filesystem items outside the permitted edit scope are listed in §6.3.

## 1. Install verification (Part 1)

- **Method:** repository README's official installation — `npx skills add https://github.com/samber/cc-skills-golang --all` (skills.sh CLI, universal/agent-compatible; fits this OpenCode environment).
- **Location:** project-local `.agents/skills/` (symlinked/copied per-agent by the CLI: `.claude/`, `agent/`, plus `skills-lock.json`).
- **Verified:** 46 skills installed, every directory has a valid `SKILL.md` frontmatter (`name`/`description`):

`golang-benchmark golang-cli golang-code-style golang-concurrency golang-context golang-continuous-integration golang-data-structures golang-database golang-dependency-injection golang-dependency-management golang-design-patterns golang-documentation golang-error-handling golang-google-wire golang-gopls golang-graphql golang-grpc golang-how-to golang-lint golang-modernize golang-naming golang-observability golang-performance golang-pkg-go-dev golang-popular-libraries golang-project-layout golang-refactoring golang-safety golang-samber-do golang-samber-hot golang-samber-lo golang-samber-mo golang-samber-oops golang-samber-ro golang-samber-slog golang-security golang-spf13-cobra golang-spf13-viper golang-stay-updated golang-stretchr-testify golang-structs-interfaces golang-swagger golang-testing golang-troubleshooting golang-uber-dig golang-uber-fx`

Each skill was used read-only as the audit yardstick; per owner instruction the local copies are removed when the task finishes (§6.3).

## 2. Summary (pre-fix state)

Counts are computed from the table in §3 (rows tagged `[Cx]` are the conflict decisions of §5).

| Status | Count |
| --- | --- |
| Violates | 64 |
| Silent | 125 |
| Conflict (owner decision, §5) | 22 |
| Complies (grouped, §4) | 9 skill clusters, ~90 rules |
| N/A (justified, §4/§7) | see Skill coverage |

| Severity | Count |
| --- | --- |
| High | 18 |
| Medium | 101 |
| Low | 89 (+3 Info) |

**Top 5 issues**

1. **No CI exists at all** — `.github/workflows/` is empty while §19/§21 mandate race/goleak/coverage/gosec/govulncheck/naming/benchstat gates (High, FS — spec completed in Part 3; files are outside the permitted edit scope, §6.3).
2. **Serialized/config structs had no tags at all** — `json:"` occurred 0 times in the PRD; Viper key mapping was unspecified (High).
3. **20a canonical samples did not compile** — wrong context in `ShutdownConnect` (the cancelled ctx passed to `srv.Shutdown`), uninstantiated generic `Future`, `t.Context(t)` typo, package splits (`engine`/`app`/`config`) contradicting §17 (High).
4. **Sketch lifecycle/security shapes** — empty `worker.Stop()`, unbounded `io.ReadAll` + raw error echo in `proxy`, activity handlers wearing the wrong context type so heartbeat APIs were unreachable (High).
5. **Enum zero-values made behavior unrepresentable** — `PollerBehaviorFixed=0` made §7.34 auto-enrollment undetectable; `ApplicationErrorNormal=0` silently defaulted (High; owner decision C6).

## 3. Findings table (pre-fix)

Legend: CS code-style · NM naming · EH error-handling · SF safety · SI structs-interfaces · DOC documentation · LN lint · MZ modernize · CC concurrency · CX context · DS data-structures · DB database · DP design-patterns · DI dependency-injection · TS testing · TF testify · BM benchmark · PF performance · TR troubleshooting · SEC security · OB observability · PL project-layout · DM dependency-management · CI continuous-integration · CLI cli · GR grpc · CB cobra · VP viper · POP popular-libraries · GP gopls · PK pkg-go-dev · RF refactoring · HT how-to. `[Cx]` = owner conflict decision (§5) resolving the row as a recorded deviation.

| # | Skill | Rule | Status | File:section | Sev | Required fix |
|---|---|---|---|---|---|---|
| 1 | CS | Lines >~120 chars MUST break at semantic boundaries; 4+ params one-per-line | Violates | sketches `internal/configuration/configuration.go:60`, `virtual/virtual.go:84,89`, `workflow/workflow.go:49`; `20a:459,644` | Med | Break lines; add §18.1 line/param rule |
| 2 | CS | `:=` nonzero/`var` zero; returned/serialized slices & maps non-nil; composite literals name fields | Violates | §18 silent; `sketches/activity/activity.go:35` returned nil | Med | §18.1 non-nil + named-field rules; sketch returns `[]any{}` |
| 3 | CS | Early return, drop `else`, default-then-override switch, if-init scoping | Silent | §18.1/§18.2 | Low | Add §18.1 paragraph (enum `default:` returns error, never panics) |
| 4 | CS | `if` with 3+ operands MUST extract named booleans | Violates | `configuration.go:60`; `20a:459` | Med | Extract `poolInvalid`; add rule |
| 5 | CS | ≤4 parameters (options struct beyond); named returns docs-only | Violates | `20a:644` 6-param `NewConnectServer` | Med | Options struct or one-per-line; §18.1 rule |
| 6 | CS | Value args for small types; pointer only mutate/~128B+/meaningful nil | Silent | §18.1 (receivers only) | Low | One §18.1 sentence |
| 7 | CS | File order doc→imports→consts→types→ctors→methods→helpers; no dot imports; blank only main/test; unexport aggressively | Violates | `sketches/workflow/workflow.go:190` `ErrCanceled` last | Low | Move sentinel up; §18.1 bullet |
| 8 | CS | `strconv` simple / `Sprintf` complex / `%q` in errors / `strings.Builder` in loops | Silent | §18.1 | Low | §18.1 string-handling bullet |
| 9 | CS | Copy a little > depend a little; `samber/lo` exception | Silent | §18.2; `lo` absent from §2 stack | Low | §18.2 sentence: `lo` not in fixed stack `[C3]` |
| 10 | CS | Ignoring a rule requires a comment naming it | Silent | §18 (only `//chronos:allow`) | Low | §18.1 deviation-comment rule |
| 11 | NM | MixedCaps, never underscores (except `TestFoo_Sub`, generated, cgo); constants by role | Silent | §18.1 (package names only) | Med | Mirror skill §MixedCaps in §18.1 |
| 12 | NM | Bool fields/methods MUST read `Is/Has/Can` `[C6]` | Violates | `approval.go:21 Approved()`, `workflow.go:59 NonRetryable()`, `virtual.* Enabled/Completed`, `bridge.Retryable` | Med | Rename `IsApproved()`, `IsNonRetryable()`, `IsEnabled`, `IsCompleted` (owner chose skill names) |
| 13 | NM/DP | Enum Unknown sentinel at iota 0, "not optional" `[C6]` | Violates | `worker.go:20 PollerBehaviorFixed=iota`, `workflow.go:25 ApplicationErrorNormal=iota`; breaks §7.34 auto-enroll | High | Add `PollerBehaviorUnspecified`/`ApplicationErrorUnknown` at 0; constructors map to defaults |
| 14 | NM/SI | Single-method iface = method+`-er`; canonical stdlib signatures | Violates | `internal/coroutine.Ctx` abbreviation; §18.2 silent | Low | §18.2 naming bullet; rename `Ctx`→`Scope` |
| 15 | NM | Error strings fully lowercase incl. acronyms; sentinels prefixed `"pkg: …"` | Violates | `client.go:66,69` `"RPCTimeout…"`, `configuration.go:58,67` `RPC`/`DSN`, bare sentinels in client/activity/session/workflow sketches | Med | Rewrite lowercase; prefix sentinels; §18.1 clauses |
| 16 | NM | Named returns docs-only; `f`-suffixed format funcs; scope-proportional names; no type-in-name; one concept one name | Silent | §18.1/§18.2 | Low | One-liners in §18.1 |
| 17 | NM/TS | Test names `TestX`/`TestT_M`, lowercase subtest phrases, table fields `input`/`expected…`, `mustXxx` helpers | Violates (sample) | `20a:539-546` fields `in`/`want`, cases `"first"` | Low | §18.11 sentences; fix snippet to `input`/`expected` |
| 18 | NM | File names lowercase underscore-separated; dir = package | Silent | §18.1 | Low | §18.1 sentence |
| 19 | NM/DP | Functional-option naming (`XOption`, `With*`, `DefaultXOptions`) `[C3]` | Conflict | §18.2 mandates `Option func(*options)` for `local` only | Low | §18.2 supersession note (Options structs rule) |
| 20 | EH | Wrap `%w` every layer; `%v` only at public boundaries `[C1]` | Violates | `bootstrap.go:44` no `%w`; `configuration.go:61` `Errorf` without wrap | Med | Wrap `context.DeadlineExceeded`; `errors.New` for static; §18.4 unwrap exception for SDK typed errors |
| 21 | EH | Never panic for expected errors; non-`Must` Examples must not panic | Conflict | all 3 sketch `Example*` files `panic(err)` | Low | §18.11: Examples may panic on setup only; add `// Output:` |
| 22 | EH/OB | `slog` mandatory; `samber/oops` for prod errors `[C1]` | Conflict | §2/§18.9 mandate `zap` | Med | §18.9 supersession sentence; zap-translated rules (levels, correlation fields, low-cardinality templates) |
| 23 | EH/SEC | Never expose technical errors to users; handle once (log XOR return) | Violates | `sketches/proxy/proxy.go:40,45` `http.Error(w, err.Error(), …)`; `:48` write error swallowed | Med | Generic client message + server-side zap log |
| 24 | EH | Stable low-cardinality log message templates | Silent | §18.9 | Low | §18.9 sentence |
| 25 | SF | Typed-nil trap; no methods on nil receivers/funcs; return untyped nil | Silent | §18.4 | Med | §18.2 safety paragraph |
| 26 | SF | Nil-map panic; useful zero values; `sync.Once` lazy init | Silent | §18.2 (intent only) | Med | §18.2 lazy-init/`OnceValue` sentences |
| 27 | SF | `append` aliasing — full-slice/`slices.Clone`; retained subslice clone | Silent | §18.2/§18.10 | Med | §18.2 rules |
| 28 | SF/DS | Defensive copies on slice/map boundaries | Silent | `client.WorkflowOptions.Args`, `Description.RawResponse`, `converter.Payload`, `HeartbeatDetails`; `20a:599` fake returns internal slice | Med | §18.2 clone rules; fix fake to `slices.Clone` |
| 29 | SF | `defer` in loop; int truncation bounds; float `==`; div-by-zero | Silent | §18.2 | Med | §18.2 numeric/resource paragraph |
| 30 | SF | Map order randomized — sort keys; `slices.DeleteFunc`; `slices.Equal`/`maps.Equal` | Silent | §18.2 (workflow determinism only) | Low | §18.2 sentences |
| 31 | SF | Comma-ok assertions; `reflect.TypeAssert[T]` | Silent | §18.2; `forcetypeassert` not enabled | Low | §18.2 sentence; enable linter (§18.13) |
| 32 | SI | Interfaces 1–3 methods, compose small ones | Violates | `workflow.Context` (4), `converter.StorageDriver` (4) | Low | §18.2 cap + workflow.Context exception; split `StorageDriver`/`StorageDriverSelector` |
| 33 | SI | Accept interfaces, return concrete types | Violates | `proxy.NewHandler (…) (http.Handler, error)`; `converter.NewPayloadValidationError (…) error` | Low | §18.2 stdlib-interface exception; return `*PayloadValidationError` |
| 34 | SI/DP | Compile-time checks `var _ Iface = (*T)(nil)` | Violates | zero in all 22 sketches + PRD | Med | §18.2 rule; add checks to error types, `SessionMode`, `DBTX` pool check |
| 35 | SI/MZ | Serialized structs MUST have explicit tags; `omitzero`/pointer absent-vs-zero | Violates | `json:"` ×0 in PRD; `converter.Payload`, all config structs untagged | High | Tag table in §18.2/§18.9 (`mapstructure:"snake_case"`); tag sketch structs; round-trip tests |
| 36 | SI | `noCopy` sentinel for lock-bearing structs | Silent | §18.5 | Low | §18.5 sentence |
| 37 | SI | Embed (promote) vs named field (has-a); assert smallest interface | Silent | §18.2 | Low | §18.2 sentences |
| 38 | DOC | Doc template: Parameters/Returns/Panics/concurrency; why not paraphrase | Silent | §18.1 (one-line rule only); sketch comments paraphrase | Med | §18.1 doc template for error/panic/concurrent APIs |
| 39 | DOC | Interface methods documented per-method | Violates | `converter`, `workflow`, `bootstrap`, `execution` interfaces | Low | Per-method comments in sketches |
| 40 | DOC/TS | `ExampleXxx` MUST carry `// Output:` when observable | Violates | all 3 sketch example files lack it | Med | §18.11 rule; prints + `// Output:` in sketches |
| 41 | DOC | README order incl. Contributors + License; badges; CHANGELOG; `llms.txt`; `// Play:` | Silent | §21 omits Contributors/License; §19:7 "no changelog" | Low | §21: License section, badges expanded, changelog N/A exception `[C2]`, root `llms.txt`, deliberate no-Contributors note |
| 42 | DOC/NM | `doc.go` package comment (3+ files/>10 lines, `# Heading`); file why-comments; `TODO(#issue)` | Silent | §18.1 mandates `doc.go` but sketches put comments in feature files (0 `doc.go`) | Low | §18.1 heading/TODO sentences; move sketch package comments to `doc.go` (19 files) |
| 43 | LN | `.golangci.yml` v2 source of truth with tuned multi-group set | Silent (partial) | §18.13 enabled 21 linters; missing `nilerr forcetypeassert errname godot thelper usetesting testifylint nolintlint copyloopvar durationcheck reassign modernize`; `errcheck` lacked `check-type-assertions` | Med | Add linters to §18.13 table + `docs/design/golangci.yml`; `errcheck.check-type-assertions: true` |
| 44 | LN | `//nolint` MUST name linter + justification; never suppress security linters lightly | Silent | §18.13 (single sample only) | Med | §18.13 four rules verbatim + `nolintlint` settings |
| 45 | LN | Run after every change; `--fix`; `golangci-lint fmt`; `run.timeout/tests`; uncapped CI issues | Silent | §18.13 excerpt lacked `run:`/`issues:` | Low | §18.13 run-settings + `lint-fix`/`fmt` Makefile targets |
| 46 | LN | Disable conflicting linter only with comment; skill-default-disabled linters | Conflict | §18.13 enables `depguard/contextcheck/tparallel/unparam` deliberately | Low | §18.13 intentional-enablement sentence |
| 47 | MZ | `t.Context()` (1.24+) in tests | Violates | §18.11 literally "`t.Context(t)`" — does not compile | Med | Fix to `t.Context()` |
| 48 | MZ | Iterator forms (`slices.Collect/Chunk`, `SplitSeq`), `cmp.Or`, `clear` | Silent | §18.7 (core analyzers present) | Low | §18.7 sentence |
| 49 | MZ | `sync.OnceValue/OnceFunc`; `os.Root` paths; `omitzero` | Silent | §18.2/§18.6/§18.12 | Med | Add rules (see #26, #35, #71) |
| 50 | MZ | Deprecated migrations (`math/rand/v2`, `JoinHostPort`, `Appendf`, `json/v2`, …) | Silent | §18.7 | Low | §18.7 deprecated-API paragraph (`sql.Null[T]` superseded by pointer rule) |
| 51 | MZ/DM | `tool` directives in `go.mod` `[C2]` | Conflict | §2/§17.2/§21 forbid forever | Med | §2 explicit supersession sentence |
| 52 | CC | Every goroutine: owner, stop path, error path | Violates | `sketches/worker/worker.go:97,111,134,138` — `stop` never closed, `Stop(){}` empty | High | `sync.Once` close in `Stop`; `Run` selects `ctx.Done()`/`stop` |
| 53 | CC | All selects include `ctx.Done()`; no exit-less goroutine | Violates | `sketches/internal/bootstrap/bootstrap.go:37-45` select without ctx; `grace<=0` unvalidated | Med | Add `ctx.Done()` case; validate `grace>0`; cancel errgroup ctx on expiry |
| 54 | CC | No unbounded spawning; limit everything | Violates `[C7]` | `06:152`/`11:62` eager size default 0 = unlimited; App.B attempts 0 | Med | Keep parity defaults; state explicitly (App.B + §18.2 record) |
| 55 | CC | Retry loops check ctx between attempts (backoff+jitter) | Silent | `17:31` archival "retries indefinitely"; `03:23` LISTEN reconnect | Med | §18.7 loop shape: service ctx, backoff+jitter, `ctx.Done()` select, single owner |
| 56 | CC/SF | `sync.Once` for idempotent close | Silent | zero `sync.Once`; `Stop`/`Close` required idempotent (§9.7) | Medium→Med | §18.5 rule; sketch `Stop` |
| 57 | CC | `wg.Add` before `go`, never inside | Silent | `20a:269` unstated | Low | §18a.5 clause |
| 58 | CC | Send copies, not pointers, on channels | Silent | `20:32` confinement only | Low | §18.5 sentence |
| 59 | CC | No repeated `time.After`; `NewTimer`+`Stop` | Silent | `06:152` handoff timer API unstated | Low | Name `time.NewTimer`+`Stop` in §7.14 text |
| 60 | CC | Goroutine-leak profile as production signal | Silent | §13 pprof only | Low | N/A accepted: loopback pprof already covers goroutine dumps (§13) — recorded, no new endpoint `[decision: no-op]` |
| 61 | CC | Scheduler owns `Spawn` without data race | Violates | `internal/coroutine/coroutine.go:36` unsynchronized append vs dispatcher iteration | Med | §18a.5 confinement: slice dispatcher-owned; runtime spawns via events channel |
| 62 | CX | `context.TODO()` placeholder, never nil; `Background()` entry-only | Silent | zero `context.TODO` in docs/sketches; §18.3 covered first-param only | Med | §18.3 TODO/Background + uniform nil-ctx-reject rule |
| 63 | CX | Unexported typed keys for context values | Silent | `activity.*`/`workflow.WithActivityOptions` key types unspecified | Med | §18.3 mandate; string keys banned |
| 64 | CX | `workflow.Context` is not `context.Context` `[C7]` | Conflict | `workflow.go:13-18`; §9.7 deliberate | Info | Keep; record deviation; specify `coroutine.Scope` adapter (sketch comment) |
| 65 | CX/DP | Blocking constructors take ctx first | Conflict | `client.New`/`worker.New` ctx-less (lazy, documented) | Info | Keep documented carve-out (§18.3 already scopes to blocking fns) |
| 66 | DP | Shutdown under bounded derived ctx (`WithoutCancel`) | Violates | `20a:674-676` declares `shutdownCtx`, calls `srv.Shutdown(ctx)` | High | `srv.Shutdown(shutdownCtx)` |
| 67 | DP | Functional options MUST return error on validation failure | Silent | `local.go:22 Option func(*options)` no error path | Low | `Option func(*options) error`, first-error return in `Start` |
| 68 | DP | Bounded resources; external calls timed out | Violates | `proxy.go:38` unbounded `io.ReadAll` | Med | `http.MaxBytesReader` with Appendix-A-derived cap; 413-class generic error |
| 69 | DP | RetryPolicy complete vs Appendix B | Silent | sketch lacked `MaximumInterval`, `NonRetryableErrorTypes` | Low | Add fields with zero semantics |
| 70 | DP/DS | Regex compiled once at package level | Silent | zero `MustCompile`; wildcard→regexp sites unspecified | Low | §18.10 compile-once rule |
| 71 | SEC/MZ | `os.Root` for user paths (never `Clean`+prefix) | Silent | FS drivers, import/export, `apply -f`, `StaticFS` surfaces unspecified | High | §18.12 path rule + traversal tests |
| 72 | DP | No finalizer-based cleanup (prefer not at all; `AddCleanup` if ever) | Silent | §18.5 | Low | §18.5 ban sentence |
| 73 | DI | 20+ services + lifecycle → DI library `[C3]` | Conflict | §18.2/§17.2 manual wiring for >20-component system | Med | §18.2 deviation record with rationale |
| 74 | DI | Accept interfaces not concretes; interfaces at consumer | Violates | `worker.New(c *client.Client)` concrete; `converter.StorageDriver` producer-placed | Med | Document boundary exception (public ctor accepts concrete, internal seam narrow); sketch comment records `StorageDriver` split (§9.7 owns placement) |
| 75 | DI | `DBTX` producer-side (sqlc-generated) `[C7]` | Silent | `tx.go:27-31` | Low | §18a.6 confinement sentence |
| 76 | DB | `pgx.ErrNoRows` → domain error via `errors.Is` | Silent | zero mentions; §18.7 never mapped `:one` not-found | Med | §18.7 bullet |
| 77 | DB | Pool fully configured + validated | Violates | `configuration.Validate` omitted `PingTimeout>0`, lifetimes, `MaxStreamBytes` | Med | Extend sketch + §18a.7 snippet validation |
| 78 | DB | Rollback under cancelled ctx | Silent | `20a:386 defer tx.Rollback(ctx)` | Low | `WithoutCancel` + bounded cleanup (§18.3/§18.7) |
| 79 | DB | Custom isolation when RC insufficient | Silent | §18.7 promised `40001` retries; all txs `ReadCommitted` | Low | Delete `40001` clause; keep `40P01`/`55P03`; name any future serializable tx |
| 80 | DB | No hidden SQL (triggers/views/procs/RLS) | Silent | §6 clean; no prohibition sentence for "shape left to you" tables | Low (gap) | §6 + §18.7 prohibition sentences |
| 81 | DB | "Never create/modify schemas" `[C7]` | Conflict | §6 is a normative human-authored schema | Info | §6 normative-schema note; implementers must not improvise |
| 82 | TS | Integration tests behind `//go:build integration`, exact invocation | Silent (invocation) | `17:10` tag exists; §19 CI prose lacks `-tags=integration`; conformance/torture/replication untagged | Med | §19/§15 exact invocation + suite tags |
| 83 | TS | Tests independent, no order dependence | Silent | implied by clone-per-test only | Med | §15 explicit rule |
| 84 | TS | `t.Parallel` exceptions enumerated in §15 | Silent | exceptions only in lint table | Low | §15 enumeration |
| 85 | TS | Assert scope must not leak into subtests | Silent | absent; `20a` samples correct | Med | §18.11 subtest-scoped instances rule |
| 86 | TS | Pure unit tests fast (<1ms) | Silent | no budget in §15 | Low | §18.11 budget + integration exemption |
| 87 | TS | Examples as executable documentation (output-checked) | Silent | see #40 | Low | §18.11 `// Output:` |
| 88 | TS | Test file named after source; order mirrors source | Silent | §17.3 "next to code" only | Low | §18.11 naming/order sentences |
| 89 | TS | HTTP handlers via `httptest` (table-driven) | Silent | only synctest case mandated | Low | §18.11 httptest-vs-real-server guidance |
| 90 | TS | Test-timeout helper with caller location | Silent | no `-timeout` rule | Low | §18.11 sentence |
| 91 | TS/MZ | `t.ArtifactDir()` for inspection artefacts | Silent | `testdata/` only | Low | §18.11 sentence; corpora stay `testdata/` |
| 92 | TS/MZ | Go 1.27 `stdversion`: fix, don't silence | Silent | never mentioned | Low | §18.11 sentence |
| 93 | TS | Coverage is gap-finder, not target `[C4]` | Conflict | §15 ≥80% CI gate | Med | Keep gate; §15/§18.11 record floor-not-quality |
| 94 | TS/LN | Enable `thelper`, `testifylint` (+`paralleltest` present) | Violates (partial) | absent from §18.13 despite manual `t.Helper()` mandate | Med | Enable in §18.13 + yaml |
| 95 | TF | `require`=setup, `assert`=verify; `is`/`must` instances; (expected, actual) | Silent | spirit present; naming/order unstated | Low | §18.11 sentences |
| 96 | TF | `ErrorIs` on wrapped errors | Silent | general rule complies | Low | §18.11 note |
| 97 | TF | No `testify/mock`, no `testify/suite` `[C5]` | Conflict (ban deliberate) | hand fakes per §18a.10; suite never mentioned | Med | Explicit bans + depguard deny `testify/mock/**`, `testify/suite/**` |
| 98 | TF/TS | Pointer-comparison pitfalls in assertions | Silent | mitigated by `cmp.Diff`/`protocmp` ban | Low | Covered by §18.11 `cmp.Diff` rule (existing) |
| 99 | BM | `_bench_test.go` naming/order; `b.Run` sub-benchmarks | Silent | §16 hot paths only | Med | §16 sentences |
| 100 | BM | `-benchtime`/`-cpu`/`ReportMetric` for throughput claims | Silent | absent §16 | Low | §16 sentence |
| 101 | BM/PF | benchstat CI gate (tool + threshold + fail rule); serial worktree measurement; same-toolchain caveat | Silent | nightly intent only, no gate rule | Med | §16/§19: significant micro-regression fails nightly; scenarios report-only |
| 102 | BM/PF | Perf-commit doc (`perf(scope):`, benchstat in body, never `~`) | Silent | hardware line present only | Med | §16 commit rule |
| 103 | BM | Profiles from benchmarks (`-cpuprofile`, mem `alloc_objects` vs `inuse_space`, `-trace`) | Silent | live pprof only | Med | §16 profiling commands |
| 104 | PF | Profile-before-optimizing cycle; external bottlenecks first; ONE change + benchstat; why-comments with numbers | Silent | evidence norms partial (§18.10, §16, §6) | Med | §18.10 cycle paragraph |
| 105 | PF | No premature pooling/caching; `unsafe` >10% proof | Silent | no `sync.Pool` mandate (good); `unsafe` unruled | Low | §18.10 guardrail sentences |
| 106 | TR | Debugging methodology (read error→failing test→minimise→bisect; measure first; one hypothesis; root cause) | Silent | §15/§18a.9 tooling fragments only | Med | §15 item 15 methodology |
| 107 | TR | Tool escalation (Delve/GODEBUG/GOTRACEBACK, flaky `-count=10`) | Silent | no `dlv` in §2 tool list | Med | §15 item 15 + `dlv`/`gopls`/`godig` in §2 tooling row |
| 108 | TR/EH | Start-simple local prints OK; ban scoped to product code `[C1]` | Conflict (minor) | `forbidigo` bans `fmt.Print*` everywhere | Low | §15 item 15 scopes ban to product code; tests may debug-print |
| 109 | SEC | STRIDE per trust boundary + DREAD priorities | Silent | no threat model anywhere (§I.4 is auth description) | High | §18.12 threat-model paragraph (7 boundaries) |
| 110 | SEC | Research-before-reporting (trace origin/upstream validation) | Silent | checklist Q9 only | Low | §18.14 item 9 |
| 111 | SEC | Command injection: separate argv, never `bash -c` | Silent | no exec surface specified | Low | §18.12 sentence |
| 112 | SEC | XSS/rendering sinks (`html/template`; React sink rules) | Silent (partial) | markdown sanitized; React sinks + Go-template rule unspecified | Med | §18.12 headers/escaping paragraph (no raw-HTML sinks; `html/template` mandatory if ever used) |
| 113 | SEC | Constant-time compare primitive named | Silent | constant-time stated; primitive unnamed | Low | §18.12 `hmac.Equal`/`subtle.ConstantTimeCompare`; §10 webhook note |
| 114 | SEC | Crypto normative: AEAD codecs, no password storage, fail-closed | Silent | `crypto/rand` present; codec algorithm unspecified | Med | §18.12 AEAD + no-passwords + fail-closed sentences |
| 115 | SEC | HTTP security headers (CSP/XFO/nosniff/Referrer/HSTS) | Silent | TLS/CORS specified; headers absent | Med | §18.12 headers middleware spec |
| 116 | SEC | Cookie attrs (Secure/HttpOnly/SameSite/rotation) | Silent | only `cookieInsecure` default | Med | §18.12 + App.I.3 sentences |
| 117 | SEC | Open-redirect allowlist (OIDC callback) | Silent | `callbackUrl` rules absent | Low | §18.12 + App.I.3 sentences |
| 118 | SEC | Secrets: bootstrap key to operator stdout only, never logs/CI | Silent | one caveat sentence missing | Low | Covered by §18.12 secrets sentences (env/file only, never logged) |
| 119 | SEC | PII/log-injection redaction (principal emails, `auth_context`) | Silent (partial) | payload/secret ban present; PII rule absent | Med | §18.9/§13 field rules (fixed vocabulary carries IDs, never payloads/PII) |
| 120 | SEC/LN | `nilerr` among security-adjacent linters | Violates (partial) | absent §18.13 | Low | Enable (see #43) |
| 121 | OB | Log levels defined per component | Silent | §18.9 defers to §13; §13 defines none | Med | §13 level semantics |
| 122 | OB | Trace correlation into logs (trace_id/span_id) | Silent | zap fields present; trace fields not mandated | Med | §13 + §18.9 mandatory fields |
| 123 | OB | Latency = Histogram (not Summary); percentiles | Silent | families listed; type unstated ("timer") | Med | §13 Histogram mandate + I.1 note |
| 124 | OB | Low label cardinality, NEVER unbounded `[C8]` | Violates (partial) | tenant labels `namespace/task_queue/endpoint/rule_id` unbounded | Med | App.I.1 cardinality budget + 4 named parity exceptions with caps |
| 125 | OB | Exemplars metrics→traces | Silent | zero mentions | Low | §13 exemplar sentence |
| 126 | OB | DoD: feature observable (metrics/PromQL/alerts/spans) `[C8]` | Violates (partial) | dashboards ✓; no DoD; no alert rules anywhere | Med | §13 DoD + shipped `deploy/` alert rules; central catalog kept |
| 127 | OB | Prometheus alert rules (golden signals, `for:`, `rate()`) | Silent | Grafana only; product alerts ≠ service alerts | Med | §13 alert-rules sentence |
| 128 | OB | Continuous profiling decision | Silent | on-demand pprof only | Low | §13 explicit on-demand-only decision |
| 129 | OB | RUM/GDPR exclusion recorded | Silent | absent | Low | §13 exclusion sentence `[C8]` |
| 130 | OB | Span error recording + outbound spans | Silent | DB spans only via pgxpool tracers | Low | §13 `RecordError`/status + outbound sentence |
| 131 | PL | Essential root files (`Makefile`, `.gitignore`, `.golangci.yml`) `[FS]` | Violates (FS) | PRD §17.3 compliant; repo root has none | High | Files scheduled at M0 (§19); outside `docs/` edit scope — §6.3 |
| 132 | PL | Module path matches repo URL | Violates | `sketches/go.mod module chronos/design/sketches` | Med | Sketch module is throwaway by design; promotion rewrites (§17) — recorded in audit §6.3, no sketch rename (would break 19 imports for a non-published module) |
| 133 | PL | Root `.golangci.yml` canonical vs `docs/design/golangci.yml` | Violates | §18.13/§17.3 say root canonical; `AGENTS.md:54` says design copy *is* the config | Med | PRD side already canonical-stated; `AGENTS.md` is outside permitted edit scope — flagged §6.3 |
| 134 | PL | All `main` in `cmd/` thin `[FS]` | Violates (FS) | §17 compliant; no code yet | High | First implementation milestone; outside scope — §6.3 |
| 135 | DM | Ask user before adding any new dependency | Silent | DECISIONS justification only, no pre-`go get` gate | Med | §2 confirmation-gate sentence |
| 136 | DM/POP | pkg.go.dev pre-check (versions/importers/CVEs/license) before pinning | Silent | CI license+govulncheck only | Med | §2 `godig` pre-check sentence |
| 137 | DM | Patch-first routine upgrades | Silent | `go get -u ./...` only | Low | §2 `go get -u=patch` sentence |
| 138 | DM | Vendoring decision explicit | Silent | `modules-download-mode: readonly` only | Low | §2 no-vendor sentence |
| 139 | DM | `go mod edit -go=` retarget sanctioned? `[C2]` | Silent | "never edit go.mod manually" ambiguous | Low | §2 sanctions `go mod edit -go=` as the one allowed retarget |
| 140 | DM | Commit `go.sum` `[FS]` | Violates (FS) | root has `go.mod`, no `go.sum` (dep-free today) | Low | First `go mod tidy` at implementation — §6.3 |
| 141 | CI | Workflows exist; pinned `@vN` actions; least-privilege `permissions:` `[FS]` | Violates (FS) | `.github/workflows/` empty | High | §17.3/§19 spec sentences added; files outside scope — §6.3 |
| 142 | CI | `-shuffle=on`, `fail-fast: false`, Go matrix | Silent | §19 silent | Med | §17.3/§19 sentences |
| 143 | CI | Coverage service config or recorded omission `[C4]` | Silent | 80% gate, no service | Low | §17.3 recorded omission (gate in CI) |
| 144 | CI | SAST leg/CodeQL decision | Silent | gosec-via-lint only | Low | §17.3 recorded CodeQL omission |
| 145 | CI | Dependabot/Renovate: pick one, grouping, auto-merge policy | Silent | "Renovate or Dependabot" generic | Med | §2 picks Renovate, grouped, no auto-merge |
| 146 | CI | GoReleaser tag/semver model `[C2]` | Conflict | rolling snapshot on `main`-merge instead | High | Keep rolling; recorded §2/§19 |
| 147 | CI | Docker: Trivy, provenance, `push: false` on PRs | Silent | §19 build+SBOM only | Med | §17.3 Docker sentences |
| 148 | CI | AI-review in CI adopt/reject decision | Silent | absent | Low | §17.3 deferred-by-decision sentence |
| 149 | CLI | Exit-code table (0/1/2/64-78/126/127/128+N) | Silent | §12 "exit codes from main only" | High | §12 table sentence |
| 150 | CLI | `signal.NotifyContext` for SIGINT/SIGTERM | Silent | §17.1/§4.2 ownership only | Med | §12 + §4.2 + §18.5 sentences |
| 151 | CLI | stdout=data, stderr=diagnostics; `OutOrStdout/ErrOrStderr` in tests | Silent | §12 output formats only | Med | §12 sentences |
| 152 | CLI/CB | `PersistentPreRunE` owns config; hook-chain ownership | Silent | §12 persistent *flags* only | Med | §12 hook sentences |
| 153 | CLI/CB | `Args` validators; never `len(args)` in `RunE` | Silent | constraints catalogued, mechanism unnamed | Med | §12 validator sentence |
| 154 | CLI/CB | `MarkFlagRequired`/mutual-exclusion groups; completion funcs | Silent | App.H catalogues constraints | Low | §12 mechanism sentence |
| 155 | CLI/VP | Missing config file → ignore `ConfigFileNotFoundError` | Silent | §18.9 unnamed branch | Med | §18.9 + §12 sentences |
| 156 | CLI | `cmd/{app}/` one file per command + `init()` registration `[C7]` | Conflict | §17 split (`cmd/chronos` thin, tree in `internal/command`); `init()` banned | Med | Keep PRD split; §18.2 bans `init()` registration |
| 157 | CLI | Version via ldflags-from-tags `[C2]` | Conflict | `ReadBuildInfo` VCS revision | High | Keep; §12 sentence |
| 158 | GR | `google.golang.org/grpc` literals `[C7]` | Conflict | ConnectRPC one-handler transport | High | Connect-adapted mapping recorded (§18.8 keepalive sentence; §2 stack) |
| 159 | GR | Versioned proto dirs `proto/…/v1/` `[C2]` | Conflict | unversioned `proto/chronos`, `buf breaking` FILE | High | Keep unversioned (§2/§17.3 existing) |
| 160 | GR | Service-config retryPolicy per procedure `[C7]` | Conflict | §18.8 "no service-config retry" | Med | Keep; §18.8 sentence strengthened |
| 161 | GR | Handler test transport (bufconn-equivalent) | Silent | real-server conformance only | Med | §18.11 httptest guidance (#89) |
| 162 | GR | Keepalive/max-size numbers | Silent | Appendix A caps; keepalive absent | Low | §18.8 keepalive sentence |
| 163 | CB | Cobra version recorded | Silent | viper pinned, cobra unversioned | Low | Resolved by `go get` at implementation (§2 rules cover once deps land) — no text change needed beyond §2 |
| 164 | VP | `mapstructure` tags always; `UnmarshalKey` > `Sub` | Silent | §18.9 unnamed | Low | §18.9 sentence |
| 165 | VP | Bind flags in `init()` `[C7]` | Conflict | bind in `PersistentPreRunE`/bootstrap only | Med | §18.2 record |
| 166 | VP | `WatchConfig` hot reload `[C7]` | Conflict (intentional) | §18.9 "never used for static config" | Low | Keep; §18.9 already explicit |
| 167 | VP | `viper.New()` per test (test isolation sentence) | Silent | per-instance stated generally | Low | §18.9 per-instance rule already covers tests `[no-op, compliant]` |
| 168 | POP | Maintenance/license/importer check before recommending | Silent | see #136 | Med | §2 `godig` sentence |
| 169 | POP | Stdlib-first; Gin external `[C8-adjacent]` | Violates (literal SHOULD) | Gin justified §18.8 | Low | §2 records Gin deviation rationale |
| 170 | GP | Adopt `gopls` (tool list + edit workflow) | Silent | absent §2/§22 | Med | §2 tool row + §22 gopls workflow |
| 171 | PK | Adopt `godig` for package lookup | Silent | absent | Med | §2 tool row + §22 sentence |
| 172 | RF | No mixed structural+behavioral commits; PR size discipline | Silent | scope discipline only | Med | §22 refactoring sentence |
| 173 | RF | gopls Rename/Inline preferred; rewrite-tool ladder | Silent | `go fix` spirit present | Low | §22 sentence |
| 174 | RF | Type alias on every cross-package move `[C7]` | Conflict | clean sketch promotion required | Med | §22: aliases only for published SDK moves |
| 175 | RF | Grep tag/reflection refs after rename | Silent | absent | Low | §22 sentence |
| 176 | RF | Blast-radius coverage tiers vs flat gate `[C4]` | Silent | flat 80% gate §15 | Low | Keep flat gate (C4); no text change |
| 177 | HT | Always-load directive + load-all-skills `[C7]` | Conflict | AGENTS minimal-context rule | Med | §22 selective-loading sentence |
| 178 | HT/GP/PK | Tool-routing matrix as agent rule | Silent | §22 absent | Low | §22 gopls/godig sentences |
| 179 | SK | Flat sketch `internal/` conflates server `internal/` + `sdk/internal/coroutine`; `order` top-level vs `examples` module | Violates (promotion) | §17.1/§17.2 module split | High | Promotion debt recorded (§6.3): split on promotion, rewrite imports; sketch-internal legality verified (no cycles) |
| 180 | SK | Activity handlers wear `workflow.Context` — heartbeat APIs unreachable | Violates | `order.go:28,33` vs `activity.go:29` (`context.Context`); §9.7 | High | `ChargeCard/RefundCard(ctx context.Context, …)` |
| 181 | SK | `session.Create` takes `context.Context` unlike `approval.Request` | Violates | `session.go:25` vs §9.7/§7.31 (schedules an activity) | Med | `Create(ctx workflow.Context, …)`; delete duplicate free `Complete` |
| 182 | SK | `CanceledError` claims `ErrCanceled` matching, no `Is`/`Unwrap` | Violates | `workflow.go:65-68,189` — `errors.Is` false | High | Add `Is(target)`; covered already by EH `errors.Is` rule |
| 183 | SK | Typed-error cause chains absent (only `ServerError`) | Violates | `workflow.go`, `converter.go` error types | Med | Sketch + §9.7: `ServerError.Cause` exported + `Unwrap()` (aligned) |
| 184 | SK | Five error-construction styles coexist | Silent | §9.7 "never struct literals" vs exported-field errors | Med | Discipline recorded: unexported fields + concrete-returning constructors (`NewPayloadValidationError` → `*T`); value receivers for field-only errors |
| 185 | SK | `ExecutionPersistence` "consumer=engine" vs package `execution` | Violates | sketch comment + `20a:156 package engine` vs §17 `execution` | Med | Keep `execution`; fix `20a` package/comments to execution slice |
| 186 | SK | `execution.Tx` vs `persistence.WithTx(pgx.Tx)` glue gap | Silent | two incompatible tx concepts, no adapter | Med | Port doc: persistence adapter translates `*Tx`→`pgx.Tx` (§18a.6) |
| 187 | SK | `ExecutionKey` string IDs vs uuid columns | Violates | `execution.go:17-19` vs §6 uuid + §17.3 `uuid.UUID` at edges | Med | `NamespaceID/RunID uuid.UUID` (stdlib `uuid`) |
| 188 | SK | `persistence` package vs product `postgres/queries` | Violates (promotion) | `tx.go` header acknowledges | Med | Promotion rename recorded §6.3; sketch header already normative |
| 189 | SK | `bridge.NewOperation(name, handler any)` discards handler, no options/typed facade | Violates | vs §9.3 T13/T35 + §9.7 Options rule | Med | `NewOperation(OperationOptions[TIn,TOut])` typed facade + `NewDynamicOperation` core; store handler |
| 190 | SK | `worker` lifecycle lies: `Info` "under one lock" with no lock; `Stop` empty | Violates | `worker.go:83,97,111,134,138` | Med | Mutex-guarded counters; `sync.Once` stop (see #52) |
| 191 | SK | `RegisterBridge` nil unchecked (siblings check) | Violates | `worker.go:115-131` vs §18.2 validate | Low | Mirror nil checks |
| 192 | SK | `worker.Options` missing §9.3 fields; `Validate` gaps | Violates | vs `11:62` (cache, affinity, governor fields, eager) | Med | Add named fields + zero semantics; validate bridge poller + negatives |
| 193 | SK | `client.Options` three divergent lists; `Identity` on client (PRD: worker) | Violates | sketch vs `11:60` vs `20a:19-26` | Med | One canonical list (sketch expanded to §9.3; `Identity` removed — already on worker) |
| 194 | SK | Per-field zero semantics missing on ctor structs | Violates | `client/worker/approval` Options vs §9.7 | Low | Comment every field's zero meaning |
| 195 | SK | Client surface gaps (`Description` name, load-options ghost) | Violates | `client.go:97,154` vs `11:60` `WorkflowExecutionDescription` | Med | Rename type; drop ghost `LoadClientOptions` name from §9.3 |
| 196 | SK | `proxy` placeholder `Forward([]byte)`, `DisableHeaderForwarding` unread, errors echoed | Violates | vs `11:60,97` Connect handler mandate | High | Sketch: bounded body + generic errors + logging (see #68); product Connect handler already mandated in §9.7 — promotion item §6.3 |
| 197 | SK | `local` same-module + `InterruptOn(nil)` semantics broken | Violates | `local.go:34-52` vs `11:70` "nil blocks until killed" | Med | `interruptSet` bool; nested-module split on promotion (§6.3) |
| 198 | SK | `converter.StorageDriver` 4-method + `Select` returns self; `ExternalStorage` non-PRD fields | Violates | vs `11:78` selector split | Med | Split `StorageDriverSelector`; align fields (no `MaxPayloadSize`) |
| 199 | SK | Converter interfaces provider-placed (consumer = client) | Silent | SI define-at-consumer vs §17.2 self-split | Med | Documented: converter owns the port shapes (extension points); client consumes — recorded in sketch §18a.3 pattern |
| 200 | SK | `testsuite` no ctx; asymmetric `ExecuteWorkflow→any` / `ExecuteActivity→error` | Violates | vs `11:63,94` + §18.3 | Med | `(ctx, …) (any, error)` both; §9.7 testsuites take `context.Context` |
| 201 | SK | `virtual` missing `SetScheduleVirtualTime`/`*VirtualTimeInfo` funcs; poll result lacks `FastForwardInfo` | Violates | vs `11:61` | Med | Add funcs + field |
| 202 | SK | Three context shapes, no adapter; `Spawn` race | Silent | `coroutine.Scope` vs `workflow.Context` vs `context.Context` | Med | Adapter documented in sketch; confinement rule (§18a.5) |
| 203 | SK | `bootstrap.RunAll` grace path abandons goroutines, no `%w` | Silent | vs `20a:226` + §18.5 ownership | Med | Retain cancel, call on expiry, wrap `DeadlineExceeded`; validate grace (see #53) |
| 204 | SK | `configuration.Validate` reads `os.Getenv` (impure) | Violates | `configuration.go:53-66`; `20a:465` same flaw | Low | Pure `Validate`; loader substitutes dev DSN first |
| 205 | SK | `session.Complete` method + forwarding free func duplicate | Violates | vs §18.2 no-pass-through | Low | Keep method only (see #181) |
| 206 | SK | Constructor return-pattern inconsistency | Silent | `(T,error)` vs bare `T` across sketches | Low | §18.2 documented rule already ("validate→error") — sketch aligned where validation exists |
| 207 | SK | Zero compile-time interface checks | Violates (skill) | see #34 | Low | Add checks (see #34) |
| 208 | SK | Package comments in feature files, PRD requires `doc.go` | Violates | 0 `doc.go` in sketches | Low | Move to `doc.go` ×19 (see #42) |
| 209 | SK | Examples only for 3 packages | Violates | PRD wants per-constructor examples | Low | Promotion item: add per-package `Example<Constructor>` during promotion (§6.3) |
| 210 | SK | `FastForwardWorkflow` bool return unexpressible | Silent | sketch `error`-only vs `08:118` true/false | Low | Poll result carries completion (§7.29 text aligned) |
| 211 | SK | Viper loading owner: sketch says bootstrap, PRD §18.9 says configuration | Violates | `configuration` sketch doc vs `19:27`/`20:58` | Med | Fix sketch doc; loader in `internal/configuration`, bootstrap wires |

## 4. Complies (grouped — checked and passing pre-fix)

- **Code style/naming:** ctx-first parameter order; options-struct-over-parameter-lists; early-return shapes; named composite fields; single-word lowercase singular package names, no stutter; initialisms list + `revive var-naming`; 1–2 letter consistent receivers; `ErrX`/`XError` shapes; no-`Get` accessors; `New`/`NewTypeName` constructors; `With*` option naming in `local`; import-alias-on-collision only.
- **Error handling:** never discard `_` (`errcheck check-blank`); `%w` + `errorlint`; `errors.Is/As` never string matching; `errors.Join`; single-handling log-xor-return + single-layer recovery; sentinel-vs-typed decision rule; `ServerError` unwrap preserving `Is`; panic only programmer/`main`/tests/`MustX` + goroutine-boundary recovery; no `fmt.Print*`/zap globals (spirit of the slog rule).
- **Safety:** comma-ok assertion in generic facade; zero-value-usable Options intent; no `init()` side effects; map-order determinism for workflow code; `cmp.Diff` (never `reflect.DeepEqual`); goroutine ownership/`goleak` gates.
- **Structs/interfaces:** consumer-defined narrow ports, no giant persistence interface; accept-interfaces/return-concrete as stated rule; no premature interfaces (≥2 impls/boundary/test seam); hand constructor DI, no framework `[C3]`; `any` confined to dynamic core, zero `interface{}` in sketches; canonical `Error()` signatures; consistent receivers per type.
- **Documentation:** `doc.go`-per-package and exported-doc rules (§18 mandate); runnable-Example mandate; `// Deprecated:` + migrate-callers-first; MIT `LICENSE` + CI license check; README order mostly (§21); Docker+source delivery paths; protobuf-as-contract covers API docs for this architecture.
- **Lint:** root `.golangci.yml` v2 canonical + `config verify`; `govet/staticcheck/errcheck/errorlint/revive/gocritic/gosec` (reasoned G401/G101 exclusions kept), `bodyclose/sqlclosecheck/rowserrcheck`, `noctx/contextcheck`, `exhaustive`, `paralleltest/tparallel`, `misspell/unused/unparam/ineffassign`, `depguard`, `forbidigo`, `gofumpt` extra rules; `make lint` pre-commit.
- **Modernize:** Go 1.27.5 target; mandatory `go fix` + CI `-diff` with named analyzers; stdlib `uuid.NewV7()`; `b.Loop()`; `synctest.Test/Wait/Sleep` + `httptest.NewTestServer`; `iter.Seq2` with reasoned coroutine rejection; stdlib mux patterns; `WithoutCancel`/`WithCancelCause`; container-aware `GOMAXPROCS` + `SetMemoryLimit`; PGO-from-profiles only; golangci-lint v2 + govulncheck in CI.
- **Concurrency/context:** every goroutine owned/stoppable/error-returning; `errgroup`+`SetLimit`+permit-before-spawn, results by index; `TryGo` for best-effort; singleflight transient-only; sender-closes + typed direction + justified buffers; scheduler single-dispatcher contract; `NewTimer`+`Stop`; `-race`+`goleak` gates; ctx first + propagated, never stored (sketches clean, request structs ctx-free by rule); deadlines at boundaries; `WithCancel`+`defer cancel()`; `r.Context()` propagation; `WithoutCancel` bounded-cleanup subset.
- **Data structures:** preallocation where sizes known (`order.go` exemplary); stdlib `slices`/`maps` check-first; generics only at SDK boundary; zero `unsafe`; `[]byte` for payloads/wire.
- **Database:** pgx-only + sqlc-generated access, no hand SQL; parameterized-only with `= ANY($n)` lists; ctx+timeout on every generated call; one tx per state change, canonical `BeginTx`→`WithTx`→commit, deferred rollback; `FOR UPDATE [SKIP LOCKED]` + version CAS + canonical lock order; explicit `ReadCommitted`; pointer-nullable builtins, no `pgtype.*`/`sql.Null*`; full pool pinning; golang-migrate with driver lock; bounded batches/pages; §6 DDL free of triggers/views/procs.
- **Design patterns/DI:** early-return validation; validating constructors returning `(T,error)`, panic only in documented `MustX`; `crypto/rand` secrets; `//go:embed` for UI + migrations; bounded-drain shutdown; consumer-defined narrow ports (`ExecutionPersistence`, `proxy.Client`, `TestingT`); concrete returns; lazy client/pool; hand fakes at ports; acyclic graph via depguard + architecture tests.
- **Testing/benchmark:** named-subtest table-driven tests; `<1ms` intent via integration tagging; qualified `t.Parallel` + `paralleltest`; `goleak.VerifyTestMain`-only with exact-function ignores; observable-behaviour/external `_test`; `synctest` bubble rules + `rapid.SyncTest`; `t.Context()`; fuzz nightly + seeds + rapid bridge; testcontainers template-clone design; `b.Loop()`+`ReportAllocs`+`-benchmem`; ≥10-run significance protocol; p50/p99 reporting; hardware context in `BENCHMARKS.md`; scenario-output≠benchstat guard.
- **Performance:** benchmark-evidence-over-taste norms; raised `MaxIdleConnsPerHost`; sampled hot-path logging; bounded caches/singleflight; `GOMEMLIMIT≈90%`; no `DeepEqual`; no mandated `sync.Pool`.
- **Security:** parameterized sqlc-only SQL (sole LISTEN literal exemption validated); SSRF policy exceeding the skill; constant-time key compare; `crypto/rand` + no-custom-crypto; secrets-by-reference/env never logged; sanitized Markdown; server-side authorizer/principal (no client-header trust); `SetTrustedProxies` nil default; rate limits; `gosec`+`govulncheck` specified; race+fuzz as security testing.
- **Observability:** structured zap JSON, fixed field vocabulary, sampled hot paths; separate Prometheus registry + Go/Process collectors; route-not-raw-path labels; OTel builtins-only pipeline + workflow propagation; dashboards shipped; pprof loopback/auth/off-by-default (exceeds skill); log-or-return rule; per-call ctx+timeouts.
- **Layout/dependencies:** thin `cmd/` + private `internal/` + public only in SDK modules; no root `pkg/`; `go.work` dev-only, gitignored, never published (absence compliant); module paths mirror directories; never hand-edit `go.mod`/`go.sum`; `go get`+`tidy`+commit; dirty-tree/`go mod verify`/`govulncheck` CI guards; stdlib-first helper rule.
- **CI/CLI/Cobra/Viper:** `-race`+`-count=1` in CI spec; golangci-lint every gate; generated-diff checks incl. untracked files; Cobra `RunE`-only, `SilenceUsage`/`SilenceErrors`, persistent root flags, completion; Viper `viper.New()` per-instance, precedence flag>env>file>default, env prefix+replacer+`AutomaticEnv`, `BindPFlags` before `RunE`, `SetDefault` before `Unmarshal`; SDK Viper-free by design.
- **gRPC (Connect-adapted):** health + unserving-on-shutdown; interceptor chain (recovery/logging/auth); bounded drain then force-close; reflection dev-only; TLS/mTLS config; per-call deadlines; typed error codes never raw errors; pooling via `http.Client` transport `[C7]`.
- **Refactoring:** test-first safety net; consumer interfaces break cycles; build/test/`-race`/`goleak`/`benchstat` verification.
- **Sketch package graph:** no import cycles; no `internal/*`→public-SDK or public→`internal/*` edges; `api/` nowhere; ctx never stored in structs; no `init()`, no mutable globals besides sentinels; builds + `go vet` clean pre-fix (verified).

## 5. Conflict decisions (owner, 2026-12-20)

All eight questions were answered "PRD wins / recorded deviation" except C6, which took the skill names. Full text: `docs/DECISIONS.md` §13.

| # | Conflict | Decision |
|---|---|---|
| C1 | `log/slog` + `samber/oops` vs fixed `zap` stack | Keep zap; §18.9 supersession + zap-translated rules |
| C2 | `tool` directives, tagged semver releases, proto `v1/`, ldflags, CHANGELOG vs `go install @latest` + rolling VCS builds | Keep PRD model; §2/§12/§17/§19/§21 records |
| C3 | DI library (fx/do/wire) + functional options vs manual wiring + Options structs | Keep manual + Options structs; §18.2 deviation record |
| C4 | Coverage "gap-finder, not a target" vs §15 80% gate | Keep gate as floor; §15/§18.11 record |
| C5 | testify `mock`/`suite` patterns vs hand-fakes ban | Keep ban; depguard-enforced (§18.13) |
| C6 | Bool predicates + enum zero vs parity names (`Approved()`, `NonRetryable()`, `*Fixed`@0) | **Skill names win**: `IsApproved()`, `IsNonRetryable()`, `IsEnabled`, `IsCompleted`; `PollerBehaviorUnspecified`/`ApplicationErrorUnknown` at 0 |
| C7 | grpc literals, `init()` registration, Viper hot-reload, alias-on-move, schema-authorship ban, always-load-skills, unlimited defaults | PRD wins on all; recorded (§2, §12, §17, §18.2, §18.5, §18.7, §18.9, §22, App.B) |
| C8 | Per-declaration PromQL + NEVER-unbounded labels vs central Appendix I catalog | Central catalog + cardinality budget + named parity exceptions + shipped alert rules (§13, I.1) |

## 6. PRD ↔ sketch inconsistencies (pre-fix) and their resolutions

1. **Client options lists** (sketch vs §9.3 vs §18a.1, no two equal) → sketch expanded to the §9.3 canonical list; §18a.1 marked as load-bearing subset.
2. **`ServerError` shape** (`11:98 {Code,Detail,Cause}` vs sketch unexported `err`) → sketch adopts exported `Cause` + `Unwrap()`.
3. **`NewApplicationError` arity** (hero 2-arg vs definition 3-arg; §18a snippet dropped `nextRetryDelay`) → hero fixed to 3-arg; snippet assigns `nextRetryDelay`.
4. **`Future` shape** (hero non-generic; §18a snippet uncompilable) → generic `Future[T]`/`Future[any]` everywhere; snippet rewritten to the sketch shape.
5. **Package names** (§18a `engine`/`app`/`config` vs §17/sketches `execution`/`bootstrap`/`configuration`) → §18a aligned to §17; sketch `coroutine.Ctx`→`Scope`.
6. **`MaxStreamBytes`** (sketch has it; §18a.7 snippet omitted, §18a.11 used it) → snippet field added; validation requires it positive.
7. **`RunAll` timeout error** (sketch plain vs §18a.4 `%w DeadlineExceeded`) → sketch wraps `context.DeadlineExceeded` and cancels on expiry.
8. **`ServerError` home** (§9.2 workflow list vs §9.7 `client.ServerError`) → sketch follows §9.7 mapping table (unchanged).
9. **`WorkflowExecutionDescription`** (§9.3) vs sketch `Description` → sketch renamed.
10. **Load-options naming** (§9.3 three names vs sketch two) → §9.3 lists the two sketch names.
11. **`ExecutionKey` IDs** (string vs uuid columns) → `uuid.UUID` fields.
12. **Activity context impossibility** (`order` handlers `workflow.Context` vs `activity` APIs `context.Context`) → handlers take `context.Context`.
13. **`session.Create` context** vs sibling `approval.Request` → `workflow.Context`; duplicate free `Complete` deleted.
14. **`Tx` glue gap** (`execution.Tx` vs `WithTx(pgx.Tx)`) → port doc names the persistence adapter translation.
15. **`worker` lifecycle/`Info` honesty** (empty `Stop`, lock-free "lock" claim) → `sync.Once` stop, mutex counters, `Run` selects.
16. **Validation placement** (mixed patterns, `RegisterBridge` unchecked) → uniform nil/validate checks.
17. **Nil-context handling** (reject vs panic across sketches) → uniform reject-with-error rule (documented §18.3; applied in `client`, `worker`, `local`).
18. **`testsuite` asymmetry** → both executors `(ctx, …) (any, error)`.
19. **Options patterns** (`bridge` outlier, §9.7 conformance) → typed options facade + dynamic core.
20. **Query-handler shape** (`order` 0-arg handler vs documented `func(input)(output,error)`) → handler takes the input argument.
21. **`configuration` Viper owner** (sketch doc: bootstrap; §18.9: configuration) → sketch doc fixed; loader ownership in `internal/configuration`.
22. **`Validate` purity** (`os.Getenv` inside validate, sketch + §18a.7) → pure validation; loader substitutes dev DSN.
23. **§18a.9/§18a.10 samples** (unexported call from external test package; `engine.*` after importing `execution`) → same-package internal test + `execution.*` + `slices.Clone` fake return.

Sketch↔sketch inconsistencies (context trio, interceptor shapes, `Info` trio, handle shapes) are PRD-pinned shapes (§9.7) and were left as-is except where they contradicted §9.7 (items 12, 13, 18 above); the context-shape adapter is documented on `coroutine.Scope`.

### 6.3 Post-fix re-audit (Part 3 verification)

- **Document items:** every Violates/Silent row in §3 was fixed in `docs/prd/**`, `docs/design/sketches/**`, `docs/design/golangci.yml` or `docs/DECISIONS.md` §13 (per-row mapping in `go-skills-changelog.md`). Re-audit greps confirm zero remaining instances of: `.Approved()`, bare `NonRetryable()` accessor, `t.Context(t)`, `*Fixed`/`*Normal` at iota 0, `srv.Shutdown(ctx)` (wrong ctx), `package engine` in §18a, ghost `LoadClientOptions`. Sketches: `gofmt -l` clean, `go vet ./...` clean, `go build ./...` clean, `go test ./...` passes (examples with `// Output:` execute), no line >120 chars, and `golangci-lint run -c docs/design/golangci.yml ./...` reports 0 issues under the expanded §18.13 linter set (`config verify` also passes).
- **Filesystem items outside the permitted edit scope** (`docs/` + `scripts/parity/` only): `.github/workflows/{ci,release,nightly}.yml`, root `Makefile`, `.gitignore`, `.golangci.yml` materialization, `.goreleaser.yaml`, `renovate.json`, `go.work`, root `go.sum`, `cmd/chronos/main.go`, and the `AGENTS.md:54` lint-config sentence. The PRD now fully specifies each (pinned `@vN` actions, per-job `permissions:`, `-shuffle=on`, `fail-fast: false`, Trivy + `push: false`, Renovate grouped/no-auto-merge); creating them is the M0 implementation step the PRD already schedules. Sketch promotion debt (module split server-internal vs `sdk/internal/coroutine`, `order`→`examples/order`, `persistence`→`postgres/queries`, `proxy` Connect handler) is likewise specified in §17/§9.7 and recorded here rather than silently carried.
- **Parity cross-check:** `docs/parity/**` and `scripts/parity/**` contain no references to the renamed symbols (`Approved()`, `PollerBehaviorFixed`, `ApplicationErrorNormal`); no parity files needed changes. `worker.Info` inventory rows are reference-platform rows and are unchanged.

## 7. Skill coverage

| Skill | Applied? | Where |
|---|---|---|
| golang-how-to | Yes (routing) | §22 selective loading; orchestrator rules mapped per cluster |
| golang-code-style | Yes | §18.1 style rules; sketch line/param fixes (#1–10) |
| golang-naming | Yes | §18.1 naming rules; renames (#11–18, C6) |
| golang-error-handling | Yes, zap-translated `[C1]` | §18.4/§18.9; proxy/bootstrap fixes (#20–24) |
| golang-safety | Yes | §18.2 safety paragraph (#25–31) |
| golang-structs-interfaces | Yes | §18.2 (#32–37); sketch splits/checks/tags |
| golang-documentation | Yes | §18.1 doc template, §21 README (#38–42) |
| golang-lint | Yes | §18.13 + `golangci.yml` (#43–46) |
| golang-modernize | Yes | §18.7/§18.11 (#47–51) |
| golang-concurrency | Yes | §18.5, §18a.4/§18a.5 (#52–61) |
| golang-context | Yes | §18.3 (#62–65) |
| golang-data-structures | Yes | §18.2/§18.10 (#27–28, #59) |
| golang-database | Yes | §18.7, §18a.6 (#76–81) |
| golang-design-patterns | Yes | §18.2/§18.5/§18.10 (#66–72) |
| golang-dependency-injection | Deviation `[C3]` | §18.2 record (#73–75) |
| golang-testing | Yes | §15/§18.11 (#82–94) |
| golang-stretchr-testify | Yes, restricted `[C5]` | §18.11/§18.13 (#95–98) |
| golang-benchmark | Yes | §16 (#99–103) |
| golang-performance | Yes | §18.10 cycle (#104–105) |
| golang-troubleshooting | Yes | §15 item 15 (#106–108) |
| golang-security | Yes | §18.12 threat model + rules (#109–120) |
| golang-observability | Yes, zap-translated `[C1][C8]` | §13, §18.9, App.I (#121–130) |
| golang-project-layout | Yes | §17.1–17.3 (#131–134) |
| golang-dependency-management | Deviation `[C2]` | §2 (#135–140) |
| golang-continuous-integration | Yes (spec); FS files §6.3 | §17.3/§19 (#141–148) |
| golang-cli | Yes | §12 (#149–157) |
| golang-grpc | Adapted-only `[C7]` | §18.8 (#158–162) |
| golang-spf13-cobra | Yes | §12 (#152–154, #163) |
| golang-spf13-viper | Yes, no-hot-reload `[C7]` | §18.9 (#155, #164–167) |
| golang-popular-libraries | Yes | §2 vetting + Gin record (#136, #168–169) |
| golang-gopls | Yes | §2 tool row, §22 (#170) |
| golang-pkg-go-dev | Yes | §2 tool row, §22 (#171) |
| golang-stay-updated | **N/A** | Pure learning-resource watchlist; no project rules to comply with. No PRD change. |
| golang-refactoring | Yes | §22 (#172–176) |
| golang-google-wire | **N/A** | No DI framework (decision C3); manual wiring in bootstrap. |
| golang-uber-dig | **N/A** | Same as google-wire (C3). |
| golang-uber-fx | **N/A** | Same as google-wire (C3). |
| golang-samber-do | **N/A** | Same as google-wire (C3). |
| golang-samber-hot | **N/A** | No in-memory cache library need specified; caches are bounded-eviction per §18.10 without the library. |
| golang-samber-lo | **N/A** (recorded) | §2: not in fixed stack; `slices`/`maps`/hand loops until a DECISIONS entry adds it (#9). |
| golang-samber-mo | **N/A** | No monadic types; native error/value semantics per §18.4 (skill itself defers to error-handling). |
| golang-samber-oops | N/A under `[C1]` | Superseded by zap + `%w` chains (§18.9). |
| golang-samber-ro | **N/A** | No reactive-streams surface; SSE/pipelines are `iter.Seq2` (§9.7). |
| golang-samber-slog | N/A under `[C1]` | Superseded by zap (§18.9). |
| golang-graphql | **N/A** | No GraphQL surface; ConnectRPC only (§8). |
| golang-swagger | **N/A** | OpenAPI is generated from protobuf via buf (§17.3), not swaggo annotations. |

No skill was skipped silently: every installed skill was read, and each is either applied (with the section where), adapted/deviated by recorded decision, or N/A above with a one-line justification.
