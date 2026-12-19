# Sources read for the idiomatic-Go audit

Read 2026-12-19. Short names in `GO_AUDIT.md` refer to this table. Where guides disagree, the order used was: Go standard library practice, then Google's guide, then Uber's (see DECISIONS §12).

| Short name | Source | URL / location | Used for |
| --- | --- | --- | --- |
| EffectiveGo | Effective Go | https://go.dev/doc/effective_go | package names, interfaces, embedding |
| CodeReview | Go Code Review Comments | https://go.dev/wiki/CodeReviewComments (fetched this pass) | initialisms, receiver names, goroutine lifetimes, "don't panic", doc comments, package names (no `util`/`common`/`types`) |
| ModuleLayout | Organizing a Go module / Module layout | https://go.dev/doc/modules/layout (fetched this pass) | `cmd/` thin, `internal/` for servers, single-module vs split decisions |
| GoProverbs | The Go Proverbs | https://go.dev/wiki/GoProverbs | accept interfaces, return concrete types, clear > clever |
| MemoryModel | The Go Memory Model | https://go.dev/ref/mem | channel hand-off happens-before (scheduler design) |
| ContextPkg | `context` package docs; "Go Concurrency Patterns: Context" | https://pkg.go.dev/context ; https://go.dev/blog/context | ctx first, never stored, `WithoutCancel`, causes |
| Errors13 | "Working with Errors in Go 1.13" | https://go.dev/blog/go1.13-errors | `%w`, `Is`/`As`, sentinel vs typed |
| Pipelines | "Go Concurrency Patterns: Pipelines and cancellation" | https://go.dev/blog/pipelines | owner-closes-channel, bounded pipelines |
| HTTPServer | `net/http.Server` docs (local Go 1.27.5 `go doc net/http.Server`) | https://pkg.go.dev/net/http#Server | ReadHeaderTimeout/WriteTimeout/IdleTimeout semantics; long-poll handlers own deadlines |
| Go122to127 | Go release notes 1.22–1.27, verified locally (`go doc testing/synctest`, `go doc iter.Seq`, `go doc errors.Join`, `go doc testing.B.Loop` on go1.27.5) | https://go.dev/doc/go1.22 … https://go.dev/doc/go1.27 | loopvar semantics, `iter.Seq`, `synctest` bubbles (no net/DB/`t.Parallel` inside), `B.Loop`, tool directive |
| PgxPool | pgx `pgxpool` documentation | https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool | pool sizing, acquire timeouts, one connection per tx |
| PgAdvisory | PostgreSQL docs, advisory lock functions (§9.29.10 in current docs; fetched §9.29 this pass) | https://www.postgresql.org/docs/current/functions-admin.html | session vs transaction advisory locks |
| PgListen | PostgreSQL docs, `LISTEN`/`NOTIFY` | https://www.postgresql.org/docs/current/sql-listen.html ; https://www.postgresql.org/docs/current/sql-notify.html | NOTIFY delivered at commit, payload limit ~8000 bytes, no delivery guarantee — polling fallback required |
| PgIsolation | PostgreSQL docs, transaction isolation | https://www.postgresql.org/docs/current/transaction-iso.html | Read Committed default; 40001 only above it; 40P01 deadlock |
| PgLocks | PostgreSQL docs, explicit locking / `SKIP LOCKED` | https://www.postgresql.org/docs/current/explicit-locking.html | `FOR UPDATE SKIP LOCKED` claim pattern |
| GoogleStyle | Google Go Style Guide | https://google.github.io/styleguide/go/ | naming, receivers (tie-breaker after stdlib) |
| UberStyle | Uber Go Style Guide | https://github.com/uber-go/guide/blob/master/style.md | error wrapping, functional options cautions (tie-breaker) |
| Cheney | Dave Cheney, "Practical Go" / API design writing | https://dave.cheney.net/practical-go/presentations/qcon-eu.html (fetch failed this pass; cited from prior reading, not relied on for any blocker) | constructor shape, "accept interfaces return structs" |
| BufStyle | Buf style guide and breaking-change rules | https://buf.build/docs/bsr/breaking-changes/ (fetch failed this pass) ; enforced via pinned `buf` v1.76.0 in `go.mod` tool directives per PRD §2 | proto lint/breaking in CI |
| APIP | Google API Improvement Proposals (errors, resource-oriented design) | https://google.aip.dev/ | guidance only for RPC naming/error details |
| SemverModules | Go modules reference (module versioning, `tool` directive) | https://go.dev/ref/mod | per-module tags, `apidiff` gate |

Fetch failures recorded honestly: the Cheney and Buf pages did not load on 2026-12-19; no finding depends solely on them (Buf rules are already pinned in PRD §2/§8 and executed by the pinned binary). Everything else was fetched or verified against the installed Go 1.27.5 toolchain this pass. No reference-platform source or `docs/parity/**` content was read; standard-library and pgx/PostgreSQL documentation were used for patterns only.
