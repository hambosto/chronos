# Design sketches and lint configuration

This directory holds the compiled proof artifacts from the idiomatic-Go audit (`docs/audit/GO_AUDIT.md`):

- `sketches/` — a separate Go module (`chronos/design/sketches`) containing **declarations only, no business logic**: the public SDK API shapes (`client`, `worker`, `workflow`, `activity`, `testsuite`, `interceptor`, `converter`, `approval`, `bridge`, `session`, `virtualtime`, `proxy`, `local`, plus the hero `order` workflow), consumer-defined internal interfaces (`internal/workflowexecution`, `internal/persistence`), the service lifecycle skeleton (`internal/bootstrap`), the deterministic scheduler contract (`internal/schedulingr`) and the config tree (`internal/configurationuration`). There is deliberately no system-clock package (section 18.6): server time is database `now()`, workflow time is event-carried replay time, and IDs are UUIDv7 values carried on inputs. It passes `go build`, `go vet`, standalone `staticcheck`, and the canonical lint config below.
- `golangci.yml` — the canonical lint configuration referenced by PRD sections 17–18, with a justification per enabled linter and per exclusion, and `depguard` rules encoding the section 17.2 dependency graph. Validate with `golangci-lint config verify -c docs/design/golangci.yml`.
- `checks.mk` — Makefile fragment for the root Makefile (created in M0) wiring the audit checks (`make lint-sketches`, `make test-sketches`, `make audit-checks`).

## Rules for the implementation agent

1. **Start from these sketches.** Promote the packages into the real modules (`sdk/…`, `internal/…`) as the milestones reach them; the signatures here are the api-diff baseline.
2. **Change sketches only through `docs/DECISIONS.md`.** Any signature, interface or lifecycle change after promotion needs a new decision entry with rationale and affected PRD section, exactly like other design decisions.
3. The sketches module is **excluded from product builds**: it is not listed in `go.work`, is never imported by product code, and exists only as documentation that compiles. CI builds it standalone with `GOWORK=off` (`make lint-sketches`).
4. If a sketch cannot be made to compile and lint cleanly, that is a design flaw: fix the design and the spec together (see `SUMMARY.md` — the `Info` type/function collision and the hero `Future.Get` arity were both caught this way).
