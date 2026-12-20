# Go Skills Fix Changelog — 2026-12-20

Every change made while fixing the audit in `go-skills-audit.md` (§3 row numbers), grouped by file. Conflict deviations (C1–C8) are summarized once in `docs/DECISIONS.md` §13 and recorded inline in the PRD chapters cited.

## `docs/prd/20-go-engineering-standards.md` (§18)

- §18.1 (#1–11, #15–18, #38, #42): added Style bullet (120-char breaking, ≤4 params/one-per-line, `:=`/`var`, non-nil slices/maps, named composite fields, early-return/`else` elimination, default-then-override switch with error-returning `default:`, named-boolean extraction, value-vs-pointer args + 128B rule, `strconv`/`%q`/`strings.Builder`, file order, no dot imports, blank-import scope, unexport-aggressively, deviation-comment rule) and Doc-comments bullet (`doc.go` + `# Heading`, algorithm why-comments, Parameters/Returns/Panics/concurrency template, `TODO(#issue)`). Naming bullet extended: MixedCaps + exceptions, role-not-value constants, `Is/Has/Can` booleans, Unknown-at-0 enums, fully-lowercase prefixed error strings, named-returns-docs-only, `f`-suffix, scope-proportional/no-type-in-name/one-concept-one-name, file naming.
- §18.2 (#9, #14, #19, #25–37, #73, #156, #165): interface naming/size (1–3 methods, method+`-er`, canonical signatures, `workflow.Context` exception), compile-time `var _` checks, struct-tag/`mapstructure`/`omitzero` rule, embedding + `noCopy`, full Safety paragraph (typed-nil, nil-map lazy init, `OnceValue`, append aliasing/clones, defer-in-loop, numeric bounds/float-epsilon/div-zero, map-order/`DeleteFunc`/`Equal`, comma-ok/`TypeAssert[T]`), deviation records for manual DI + Options structs (C3) and `init()` ban (C7).
- §18.3 (#62–65): `TODO()`/`Background()` rules, uniform nil-ctx reject-with-error, unexported typed ctx keys (string keys banned), `WithoutCancel` bounded-cleanup incl. publisher flush (C7 subset classified).
- §18.4 (#20–21, #24): `errors.AsType[T]` preference, SDK-unwrap exception to `%v`-at-boundary, Example panic scope, stable low-cardinality log templates (in §18.9).
- §18.5 (#53, #56–58, #72): `sync.Once` idempotent close, `wg.Add`-before-`go`, value channel payloads, finalizer ban, `signal.NotifyContext` ownership.
- §18.6 (#49): `sync.OnceValue`/`OnceFunc` sentence.
- §18.7 (#55, #76–80, #48, #50): `pgx.ErrNoRows`→domain-error mapping, rollback under `WithoutCancel`, hidden-SQL prohibition, server retry-loop shape (archival/LISTEN: service ctx + backoff/jitter + `ctx.Done()`), removed impossible `40001` clause (all txs `ReadCommitted`; `40P01`/`55P03` kept), iterator/`cmp.Or`/`clear` preference.
- §18.8 (#158–162): HTTP/2 keepalive pinned-with-timeouts sentence; Connect-adapted grpc mapping recorded (C7).
- §18.9 (#22, #119, #155, #164): `slog`/`oops` supersession (C1) with zap-translated correlation fields; `ConfigFileNotFoundError` handling; `mapstructure` tag requirement.
- §18.10 (#70, #104–105): measured-optimization cycle (diagnose incl. off-CPU → ONE change → `benchstat` → `perf()` commit), why-comments with numbers, pooling/caching/`unsafe` evidence guardrails, preallocation default, regex compile-once.
- §18.11 (#17, #47, #82–98): `t.Context()` typo fixed; lowercase subtest phrases, `input`/`expected…` fields, `mustXxx`+`t.Helper()`; subtest-scoped testify instances + `ErrorIs`; test-file naming/order; httptest-vs-real-server; `-timeout`; `ArtifactDir()`; `stdversion` fix-not-suppress; `// Output:` requirement; coverage-gate deviation record (C4).
- §18.12 (#71, #109–120): STRIDE threat model over 7 trust boundaries; `os.Root` path rule + traversal tests; security-headers middleware; cookie attributes; `hmac.Equal`/`subtle.ConstantTimeCompare`; AEAD-only codecs + no-password-storage + fail-closed; separate-argv exec rule; exact-allowlist redirects; `html/template`/no-raw-HTML-sink rule.
- §18.13 (#43–46, #94, #97, #120): table rows added (`nilerr`, `forcetypeassert`, `errname`, `godot`, `thelper`, `usetesting`, `testifylint`, `nolintlint`, `copyloopvar`, `durationcheck`, `reassign`, `modernize`); `errcheck.check-type-assertions: true`; suppression rules paragraph; intentional-enablement sentence; run/issues settings; `lint-fix`/`fmt` targets; YAML excerpt enable-list mirrored.
- §18.14 (#110, #104): checklist items 9 (data-flow-first security review) and 10 (profile/benchmark evidence).

## `docs/prd/20a-go-reference-patterns.md`

- `ShutdownConnect`: `srv.Shutdown(shutdownCtx)` was passing the cancelled ctx (compile error + wrong semantics) (#66).
- `Future[T]` snippet rewritten to the compilable sketch shape (erased value + typed `Get`); `ExecuteActivityAs` delegates by assertion (#4 in audit §6).
- Package names aligned to §17: `package engine`→`execution` (§18a.3/§18a.7/§18a.10), `package app`→`bootstrap` (§18a.4), `package config`→`configuration` (§18a.7); `ExecutionKey` string IDs → `uuid.UUID` (#187).
- §18a.2 snippet: `ApplicationErrorUnknown` at iota 0, `isNonRetryable` field + `IsNonRetryable()`, `nextRetryDelay` assignment restored (#13, #183).
- §18a.5: `WaitGroup.Add`-before-spawn + dispatcher-owned slice confinement (#57, #61).
- §18a.6: `DBTX` confined-to-generated-package sentence; rollback snippet uses `context.WithoutCancel(ctx)` (#75, #78).
- §18a.7 snippet: `MaxStreamBytes` field added; `Validate` rewritten pure (no `os.Getenv`), lowercase strings, `poolInvalid` extraction, `PingTimeout`/lifetime/stream-bytes checks (#4, #15, #77, #204); loader ownership corrected to `internal/configuration`.
- §18a.9 snippet: same-package internal test (unexported `backoff`), `input`/`expected` fields, lowercase case names (#17).
- §18a.10 snippet: `engine.*`→`execution.*`, fake returns `slices.Clone(f.tasks)` (#28).
- §18a.11 snippet: `NewConnectServer` parameters one-per-line (#5).
- §18a.1: subset note pointing at §9.3 canonical field list (#193).

## `docs/prd/11-go-sdk.md` (§9)

- Hero (§9.1): `decision.IsApproved()`, `NewApplicationError(…, ApplicationErrorOptions{})` 3-arg fix, `[]workflow.Future[any]` (#12, §6.3-item3/4).
- §9.3: ghost `LoadClientOptions` removed (two real names remain); `session.Create` documented as taking `workflow.Context`; virtual-time poll result field `IsCompleted` (#12, #181, #195, #210).
- §9.7: `ApplicationError` fields `isNonRetryable` + `IsNonRetryable()` accessor + `ApplicationErrorUnknown` category (#13).

## `docs/prd/01-tech-stack-and-glossary.md` (§2)

- Tooling row: `gopls`, `godig`, `dlv` added (installed via `go install …@latest` like every tool) (#107, #170–171).
- Dependency rules: ask-before-`go get` confirmation gate; pkg.go.dev (`godig`) pre-check (importers/license/CVEs); patch-first upgrades; explicit no-vendor decision; `go mod edit -go=` sanctioned as the one retarget command (#135–139, #168).
- Tool-directive supersession sentence (modernize/dependency-management skill guidance overridden) (#51, C2).
- Renovate chosen as the one bot, grouped minor/patch, no auto-merge (#145); `samber/lo` absence recorded (#9); Gin stdlib-first deviation recorded (#169).

## `docs/prd/19-repository-structure.md` (§17)

- `init()` exception cites the §18.2 generated-code exemption (#156).
- CI specifics paragraph: pinned `@vN` actions, per-job least-privilege `permissions:`, Go matrix `["1.27","stable"]`, `fail-fast: false`, `-shuffle=on`, `-tags=integration` invocation, Docker `push: false` on PRs + Trivy/SBOM/provenance, CodeQL omission recorded, coverage-service omission recorded, AI-review deferred (#141–148).

## `docs/prd/21-delivery-and-devex.md` (§19)

- Integration invocation `-tags=integration ./...` and `-shuffle=on -race -count=1` + `fail-fast: false` stated with the Go matrix (#82, #142).

## `docs/prd/15-observability.md` (§13)

- Log-level semantics; mandatory `trace_id`/`span_id` + request-log fields (`method`, `path`, `status`, `duration`); Histogram-only latency with percentiles and exemplars; span error recording + outbound spans; shipped Prometheus alert rules in `deploy/`; continuous-profiling-off and RUM-excluded decisions; observability definition-of-done (#121–130, C8).

## `docs/prd/17-testing-strategy.md` (§15)

- Item 2 additions: independent-runnability rule, suite build tags + exact invocation, `t.Parallel` exceptions enumerated in §15, subtest-scoped testify instances (#82–85).
- Item 11: coverage-gate deviation sentence (floor, not quality claim) (C4, #93).
- New item 15, debugging methodology: read-error-first, failing-test-first reproduction, minimise/bisect, one-hypothesis, root-cause-only, data-flow tracing, incremental tool escalation (`dlv`/GODEBUG), flaky-test quarantine protocol, local debug prints allowed in tests only (#106–108).

## `docs/prd/18-benchmarks.md` (§16)

- `<source>_bench_test.go` naming/order, `b.Run` sub-benchmarks, `-benchtime`/`-cpu`/`ReportMetric`, profiling-from-benchmark commands (`alloc_objects` vs `inuse_space`, `-trace`), serial worktree measurement, same-toolchain caveat, `perf(scope):` commit rule, nightly benchstat gate (fail on significant micro-regression; scenarios report-only) (#99–103).

## `docs/prd/14-cli.md` (§12)

- Exit-code table (0/1/2/64–78/126/127/128+N); `signal.NotifyContext` ownership; stdout=data/stderr=diagnostics + `OutOrStdout`/`ErrOrStderr` test rule; `PersistentPreRunE` config-hook ownership + child-calls-parent rule; `Args` validators (no ad-hoc `len(args)`); `MarkFlagRequired`/mutual-exclusion/completion-func mechanisms; missing-config-file behavior; `ReadBuildInfo` version rule; fresh-tree `SetArgs`/`SetOut`/`SetErr` CLI test harness (#149–157).

## `docs/prd/03-architecture.md` (§4.2)

- `signal.NotifyContext` named as bootstrap-owned; LISTEN/archival loop shape pointer to §18.7 (#55, #150).

## `docs/prd/05-data-model.md` (§6)

- Normative-schema note (human-authored; implementers must not improvise; benchmark evidence for hot-table tuning) + hidden-SQL prohibition (#80–81, C7).

## `docs/prd/06-execution-semantics-01-14.md` (§7.14)

- Direct-handoff timer named `time.NewTimer` + `Stop` on every exit path (never `time.After` in the loop) (#59).

## `docs/prd/08-execution-semantics-24-31.md` (§7.24, §7.29)

- §7.24 driver signature aligned to the §9.7 request-struct shapes (`Store(ctx, req)`), selector split named (#198).
- §7.29: fast-forward completion/cleared semantics moved to `PollWorkflowFastForward`'s result (`IsCompleted`/`FailedReason`/`FastForwardInfo`) + `FastForwardInterruptedError`; `VirtualTimeConfig.IsEnabled` field name (#210).

## `docs/prd/12-chronos-plus.md` (§10)

- Webhook HMAC comparison named constant-time (`hmac.Equal`) (#113).

## `docs/prd/23-readme-requirements.md` (§21)

- Badges expanded (Go version, pkg.go.dev); License section; changelog N/A exception (rolling VCS builds, git history is the record); root `llms.txt` requirement; deliberate no-Contributors-wall note (#41, C2).

## `docs/prd/24-agent-working-rules.md` (§22)

- `gopls` references-before-edit / diagnostics-after-edit workflow; `godig` for package lookup; selective skill loading by routing table (C7); refactoring rules (no mixed structural+behavioral commits, gopls rename, post-rename tag/reflection grep, aliases only for published SDK moves) (#170–178).

## `docs/prd/27-appendix-b-timeouts-retries-policies.md`

- `maximum_attempts` default 0 explicitly recorded as a parity exception to limit-everything (#54, C7).

## `docs/prd/34-appendix-i-metrics-ui-security.md` (App.I)

- I.1: cardinality budget paragraph (bounded labels; `namespace`/`task_queue`/`endpoint`/`rule_id` as named parity exceptions with caps dropping to `other`); `timer` families implemented as Histograms (#124, C8).
- I.3: cookie attributes (`Secure`/`HttpOnly`/`SameSite=Lax`/rotation) and OIDC exact-allowlist redirect sentence (#116–117).

## `docs/DECISIONS.md`

- New §13 recording all eight conflict decisions (C1–C8) with rationale and affected sections.

## `docs/design/golangci.yml`

- Linters added mirroring §18.13 (`nilerr`, `forcetypeassert`, `errname`, `godot`, `thelper`, `usetesting`, `testifylint`, `nolintlint`, `copyloopvar`, `durationcheck`, `reassign`, `modernize`); `errcheck.check-type-assertions: true`; `nolintlint` require-explanation/require-specific settings; depguard denies for `testify/mock/**` and `testify/suite/**` (#43–44, #94, #97).

## `docs/design/sketches/**` (code shapes; all verified `gofmt`/`go vet`/`go build`/`go test` clean)

- `activity`: sentinel strings prefixed (`"activity: …"`); `HeartbeatDetails` returns non-nil `[]any{}` (#2, #15).
- `approval`: `Approved()`→`IsApproved()` (#12).
- `order`: activity handlers take `context.Context` (heartbeat APIs reachable); `IsApproved()`; query handler takes its input argument; long line broken (#180, §6.20).
- `bridge`: typed `NewOperation(OperationOptions[TIn,TOut])` facade over stored-handler dynamic core + `Must` variants; value receivers for field-only errors; compile-time `error` checks (#184, #189).
- `client`: sentinel prefixes + fully-lowercase validation strings; heartbeat range 1s–60s-or-negative-disable enforced; `ServerError.Cause` exported + `Unwrap`; canonical §9.3 `Options` fields added (converters/interceptors/metrics/headers/extensions/external-storage), `Identity` removed; nil-ctx rejected in `LoadDefaultClientOptions`; `Args` cloned in `ExecuteWorkflow`; `Description`→`WorkflowExecutionDescription`; `var _ error` check (#15, #183, #192–195).
- `converter`: `Payload` JSON tags; per-method interface docs; `StorageDriver` split into driver + `StorageDriverSelector`, `ExternalStorage` aligned (§9.3 fields, no `MaxPayloadSize`); value receivers; `NewPayloadValidationError` returns `*PayloadValidationError`; `var _ error` checks (#32–35, #198–199).
- `interceptor`: shapes documented as PRD-pinned (unchanged signatures).
- `internal/bootstrap`: `RunAll` validates grace, retains + calls cancel on expiry, adds `ctx.Done()` case, wraps `context.DeadlineExceeded` (#53, #203).
- `internal/configuration`: pure `Validate` (no `os.Getenv`), `poolInvalid` extraction, stream-bytes/lifetime/ping checks, lowercase strings, `mapstructure` tags on the whole tree; package doc moved to `doc.go` with Viper-owner correction (#4, #15, #35, #77, #204, #211).
- `internal/coroutine`: `Ctx`→`Scope` (adapter documented); `Spawn` dispatcher-confinement contract (#14, #61, #202).
- `internal/execution`: `ExecutionKey` IDs are stdlib `uuid.UUID`; consumer comment corrected to the execution slice; `Tx`→pgx adapter translation documented on the port (#185–187).
- `internal/persistence`: `var _ DBTX = (*pgxpool.Pool)(nil)` check; `New` nil-db panic documented; `DBTX` confinement noted (#34, #75).
- `local`: `Option func(*options) error` with first-error propagation; `interruptSet` fixes `InterruptOn(nil)` semantics (#67, #197).
- `proxy`: bounded body (`http.MaxBytesReader`, `DefaultMaxBytes`), generic client errors with zap server-side logging, `Logger` option, write errors logged not swallowed (#23, #68, #196).
- `session`: `Create` takes `workflow.Context`; duplicate free `Complete` deleted; sentinel prefixed; lowercase validation (#181, #205).
- `testsuite`: both executors `(ctx, …) (any, error)`; `RegisterDynamicActivity` nil check (#191-analog, #200).
- `virtual`: `IsEnabled`/`IsCompleted` fields; `FastForwardInfo` type + poll-result field; `SetScheduleVirtualTime`, `WorkflowVirtualTimeInfo`, `ScheduleVirtualTimeInfo` added; long signatures broken; value-receiver error + check (#12, #201, #210).
- `workflow`: `ApplicationErrorUnknown` at iota 0 (constructors map to Normal); `IsNonRetryable()` + `isNonRetryable` field; `CanceledError.Is(ErrCanceled)`; `ErrCanceled` moved above types with prefixed string; `RetryPolicy` gains `MaximumInterval`/`NonRetryableErrorTypes`; `var _ error` checks; long constructor line split (#7, #13, #69, #182).
- `worker`: `PollerBehaviorUnspecified` at iota 0 (auto-enroll detectable); `Stop` closes via `sync.Once`, `Run` selects ctx/stop, `InterruptChannel` backed by `signal.Notify`; mutex-guarded `Info` counters; `RegisterBridge` nil check; §9.3 `Options` fields added with zero semantics (cache/affinity/limits/interceptors/converter/eager/provider); bridge-poller + negative-size validation; `var _ SessionMode` checks; long line broken (#52, #13, #190–192).
- Examples (`client`/`worker`/`workflow`): `// Output:` added with deterministic prints; `goleak.VerifyTestMain` in all three packages (#40, #21).
- All 19 non-test packages: package comments moved to `doc.go` (#42, #208).

## Explicitly not changed

- `docs/parity/**`, `scripts/parity/**`: verified by grep — no renamed symbols occur there; reference-inventory rows (e.g. `worker.Info`) are unchanged. No Go code exists in either tree.
- `.github/workflows/`, root `Makefile`/`.golangci.yml`/`go.work`/`cmd/`, root `AGENTS.md`: outside the permitted edit scope for this task; the PRD now fully specifies them (audit §6.3).
- Sketch promotion items (module split, `examples/order`, `postgres/queries` rename, `proxy` Connect handler): specified in §17/§9.7, recorded as promotion debt in the audit (§6.3) rather than performed on a throwaway sketch module.
