## 18. Go Engineering Standards

- **Packages:** short, lowercase, singular names with no underscores and no stutter (`engine.Engine` is fine, `engine.EngineService` is not). One responsibility per package. Package comment in `doc.go`.
- **Interfaces:** define them where they are consumed, keep them small, accept interfaces and return concrete types. No interface for a type with a single implementation unless a test or boundary needs it.
- **Construction:** `New(deps, opts...)` constructors with required dependencies as parameters and functional options for the rest. No package-level mutable state, no `init()` with side effects, no global loggers or clients. Wire dependencies by hand in `internal/app`, with no DI framework.
- **Context:** first parameter, never stored in structs, propagated to every blocking call. Use timeouts at boundaries and `context.WithoutCancel` for cleanup work.
- **Errors:** wrap with `%w` and context, use sentinel and typed errors for API behavior (`errors.Is`, `errors.As`), never log and return the same error, no panics outside `main` and tests except recovered workflow code.
- **Concurrency:** every goroutine is owned by an `errgroup` or an explicit lifecycle with a stop path. Channels are closed by senders. `-race` and `goleak` in CI.
- **Database:** all SQL goes through `sqlc` or isolated transaction functions in `store/postgres`. A single `RunInTx(ctx, fn)` helper retries serialization failures and deadlocks. Parameterized queries only.
- **Time:** inject `clock.Clock` so timers, leases and retries are testable without sleeping. No `time.Sleep` in tests.
- **Tests:** table-driven, `t.Parallel()` where safe, `t.Helper()` in helpers, golden files in `testdata/`, `integration` and `chaos` build tags for slow suites, black-box `_test` packages by default.
- **Style and linting:** `gofumpt` and `goimports`; `golangci-lint` with `errcheck`, `govet`, `staticcheck`, `revive`, `gosec`, `errorlint`, `contextcheck`, `noctx`, `bodyclose`, `sqlclosecheck`, `rowserrcheck`, `exhaustive`, `gocritic`, `depguard`, `unparam`, `paralleltest`, `misspell`. Keep files under about 500 lines.
- **Public API (SDK):** semantic versioning, `v0` until v1.0.0, `// Deprecated:` notices, and an API-diff check in CI (`gorelease` or `apidiff`). Every exported identifier has a doc comment, and the main flows have runnable `Example` tests.
- **Generated code:** committed under `gen/` with the standard generated-code header. CI runs `make generate` and fails on any diff.
- **Dependencies and toolchain:** never edit `go.mod` or `go.sum` manually. Add, upgrade or remove modules only with `go get` commands (`go get module@version`, `go get -u ./...`), pin tools with `go get -tool package@version`, manage workspace files with `go work use|sync|edit`, then run `go mod tidy` and `go mod verify` and commit the generated changes. Do not rely on global unversioned tool installs; invoke tools through `go tool`. Record new dependencies and major upgrades in `docs/DECISIONS.md`.
- **Builds:** `CGO_ENABLED=0`, `-trimpath`, version info from `runtime/debug.ReadBuildInfo`, reproducible release builds. `govulncheck` and `go mod tidy` checks in CI, with Dependabot or Renovate enabled.
- **Naming policy:** enforced by `scripts/check-naming.sh` (section 15).

---

