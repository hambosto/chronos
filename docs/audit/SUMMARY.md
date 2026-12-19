# Idiomatic-Go audit — summary

Branch `audit/idiomatic-go`, 2026-12-19. Findings: `GO_AUDIT.md` (G-001–G-026). Guidance: `SOURCES.md`. Baseline: `BASELINE.md`. Graph: `dependency-graph.md`. Decisions: `docs/DECISIONS.md` §12. Proof: `docs/design/sketches/` + `docs/design/golangci.yml`.

## Counts

| Severity | Count | IDs |
| --- | --- | --- |
| blocker | 5 | G-001–G-005 |
| major | 18 | G-006–G-023 |
| minor | 1 | G-024 |
| nit | 2 | G-025, G-026 |

By area: A (layout) G-010, G-019 · B (naming/API surface) G-004, G-011–G-013, G-015, G-016 · C (layering) G-010 · D (concurrency) G-001–G-003, G-005, G-009, G-017 · E (errors) G-004, G-014 · F (database) G-001, G-002, G-006–G-008, G-024 · G (HTTP/RPC) G-013, G-014, G-018 · H (observability) G-023 (pprof) · I (performance) G-024 · J (testing) G-017, G-021 · K (build/security) G-019, G-020, G-022, G-023 · L (docs) G-020, G-025, G-026. All 26 rows are marked resolved in `GO_AUDIT.md`; every fix is a pattern/naming/structure change — no numeric default, limit, timeout, ordering guarantee, event/error semantic, parity row ID/meaning, or milestone order changed.

## Blockers and how they were resolved

- **G-001 advisory lock / LISTEN ownership** — correctness now comes from `SKIP LOCKED` claims; session advisory locks (where a singleton is truly needed) require one dedicated non-pooled connection with fail-closed reacquire; LISTEN gets a dedicated connection + poll fallback (`03`, `20`). pgxpool-returned connections can no longer silently lose or leak a lock.
- **G-002 timer claim ambiguity** — claim-and-apply per row in one transaction, with a new `timer_tasks.version` rejecting superseded rows; same rule for outbox rows (`06`, `05`).
- **G-003 unowned goroutines** — bounded, service-owned dispatchers for early heartbeats; capped, cancellable poller groups; owned live-stream flusher with `Close(ctx)`; permit-before-spawn and index-ordered collection everywhere (`07`–`09`, `20`).
- **G-004 contradictory panics** — all validation returns errors; only the documented `MustX` family panics (`11` §9.7, `20`).
- **G-005 scheduler hand-off** — single dispatcher goroutine, per-coroutine resume channels, wrapper-recovered panics, abort-and-join teardown, `-race`/`goleak` proof (`20a` §18a.5, `internal/scheduler` sketch). `iter.Seq` and state-machine alternatives evaluated and rejected in DECISIONS §12.

## Baseline integrity (Phase 6)

Same counting method as `BASELINE.md`, re-run at the end: parity rows **140 = 140**; TASKS tasks **37 IDs / 187 checkboxes = unchanged**; API method mappings **138 = 138** (Appendix G untouched); Appendix A rows **753 = 753**, Appendix I rows **751 = 751**. Documented additions only: PRD chapters 36 → 37 (new `20a`), `docs/DECISIONS.md` §12 (one heading), and the audit/design artifacts. `internal/wire` → `internal/compat` is a pure rename in the package list (same count).

## Verification executed

- `scripts/sync-prd.sh` — `PRD.md` regenerated from 37 chapters, no drift on re-run.
- `scripts/check-naming.sh` — passes (after fixing the script's dead `PRD.md` exemption, G-020; it caught one overly-broad word in this audit's own schema text, reworded).
- Sketches: `go build ./...`, `go vet ./...`, `go test ./...` (Example functions compile; goleak `TestMain` in the workflow package), standalone `staticcheck` (via `go run honnef.co/go/tools/cmd/staticcheck@latest`), and `golangci-lint run -c docs/design/golangci.yml` — **0 issues**; `golangci-lint config verify` passes. The sketches caught two real design flaws early: the `workflow.Info` type/function name collision (types renamed `ExecutionInfo`/`AttemptInfo`) and the hero example's `Future.Get` arity.
- Consistency greps over the spec (`goroutine`, `channel`, `mutex`, `global`, `singleton`, `panic`, `interface`, `pool`, `advisory`, `LISTEN`, `timer`, `context`, `sleep`): remaining `panic` hits are only recovered workflow panics, the `MustX` exception, gateway panic recovery, and metric names; remaining `LISTEN`/`advisory` hits are the new G-001 rules; `time.Now` hits are the determinism-linter and hero-example prohibitions. Each hit was reviewed; no surviving text contradicts section 18.
- Five chapters read end to end post-fix (`00`, `13`, `14`, `24`, `25`): coherent; one survivor fixed (`00` still said `internal/wire/`).
- Not run: `scripts/parity/verify.py` — it delegates into `docs/parity/**`, which this pass must not read or modify; baseline counts from the PRD text were used instead and are unchanged.

## Decisions recorded (DECISIONS §12)

Guide precedence (stdlib > Google > Uber); advisory/LISTEN ownership; timer/outbox atomicity; goroutine ownership; panic policy; scheduler mechanism with `iter.Seq`/state-machine rejection; options-struct rule with sealed session mode; generics confined to typed facades with `iter.Seq2` iteration; no-wire-leakage rule with `sdk/proxy` and `RawResponse []byte`; Go renames (`Info`, `ID()`, `SDK*`, `InterruptChannel()`); single clock standard with restricted `synctest`; `apidiff` chosen; `internal/compat` single name; no-FK schema decision.

## Open items (intentionally not applied)

1. **Fail-open authorizer default** (Appendix I): recommended fix recorded as a proposal in DECISIONS §12; changing the default is a behavior change and needs a product decision. Spec text unchanged.
2. **`internal/backgrounds` plural name**: cosmetic; deferred to M0 scaffolding (documented in `dependency-graph.md`).
3. **Pinned staticcheck tool**: the standalone run used `@latest` for proof only; M0 should pin it (or rely on the golangci `staticcheck` linter, which is already enabled) via the `tool` directive per section 2.
4. **Two source fetches failed** this pass (Cheney site, Buf docs) — recorded in `SOURCES.md`; no finding depends solely on them.
