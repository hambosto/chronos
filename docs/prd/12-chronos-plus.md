## 10. Chronos+ Feature Specs

### 10.1 Jobs fast path (X01)

For high-volume fire-and-forget work that does not need durable orchestration. Jobs have no event history, just a row and an attempts log, so they target an order-of-magnitude higher throughput than workflows (measured gate: section 16 absolute targets and M10).

- Table `jobs` with: ID, namespace, queue, kind, payload, state (`scheduled`, `available`, `running`, `completed`, `retryable`, `dead`, `cancelled`), priority, attempt and max attempts, `run_at`, timeout, `unique_key`, `idempotency_key`, tags, lease expiry, last error.
- Claim with `FOR UPDATE SKIP LOCKED` ordered by priority, then `run_at`. Lease with heartbeats, a reaper requeues expired leases, retries use exponential backoff with full jitter, and exhausted jobs go to the dead state (dead-letter queue) and can be retried from the UI.
- Unique-key dedupe against live jobs, idempotency keys dedupe within retention, bulk enqueue up to 1000 in one transaction.
- SDK: `jobs.Register(worker, "email.send", handler)`, `client.Jobs().Enqueue(ctx, ...)`. Jobs can start a workflow, and a workflow can enqueue jobs from an activity.
- Shown in the same UI under Queues, with the same concurrency group and rate limit controls (X02).

### 10.2 Concurrency groups (X02)

A group is a key expression (for example `customer_id` from an indexed attribute or job tag) with `max_running`, `rate_per_sec` and `burst`. Workflow starts and jobs that exceed the cap wait in a fair queue (round-robin across keys, using the fairness scheduler of section 7.14). Configure per namespace and per task queue through the API, CLI and UI. Add a fairness test: one noisy tenant with 10,000 tasks and 10 quiet tenants with 10 tasks each; the quiet tenants' p99 wait must stay below a documented bound. Bound (Chronos X02 target, section 16): quiet-tenant start p99 under 50ms at the section 14 load profile (4 vCPU, no-race timing job, section 15).

### 10.3 Declarative workflows (X03)

A YAML or JSON document registers a workflow type. A built-in interpreter worker (`chronos worker --declarative`) executes it using the same engine and history. Schema (`apiVersion: chronos` — unversioned under rolling release; schema evolution is additive-only, section 19):

```yaml
name: onboard-customer
input: { email: string }
steps:
  - id: create
    http: { method: POST, url: https://api.example.com/users, body: "{{ input }}", retry: { max_attempts: 5, backoff: 2 } }
  - id: wait_verify
    wait_signal: { name: email_verified, timeout: 48h }
  - id: branch
    if: "{{ steps.wait_verify.timed_out }}"
    then: [ { id: remind, http: { method: POST, url: https://api.example.com/remind } } ]
  - id: fanout
    parallel:
      - { id: crm, http: { method: POST, url: https://crm.example.com/leads } }
      - { id: welcome, sleep: 1h }
output: "{{ steps.create.response }}"
```

Step kinds: `http`, `activity` (call a registered activity by name), `connector` (X13), `sleep`, `wait_signal`, `approval`, `if`, `parallel`, `foreach`, `child`, `set`. The expression language is a small safe subset evaluated with `expr-lang/expr` v1.18.2, compiled once at definition upload/load (`expr.Compile` with `Env`, `AsBool`/`AsAny`, `MaxNodes(1000)`, `DisableAllBuiltins` plus an explicit pure-function allowlist — never `expr.Eval`, no `now/date/rand`, no `$env`); a field that is exactly `{{ <expr> }}` compiles the inner expression (error offsets adjusted by the prefix length; partial-string interpolation is out of scope until specified). There is no VM timeout option: bounds are `MaxNodes`, the VM memory budget, and the pure allowlist; evaluation runs inside the interpreter workflow from recorded inputs only (replay-deterministic). Validate definitions on upload with precise `file.Error` positions. The UI has a definitions page with a read-only graph.

### 10.4 Approvals (X04)

`approval.Request(ctx, opts)` creates an approval row keyed by workflow ID, run ID and request ID (idempotent per key), waits on a signal or timeout, and returns the decision with the decider's identity, comment and time. `approval.Options{Title, Details, Timeout, Approvers, RequiredApprovals}` has a default timeout of 24 hours and an optional list of allowed approver principals/roles; approvals may require one or more decisions. `DecideApproval` is idempotent per approval for the same decision and returns a conflict error for a conflicting decision or after the approval closed; the decision is recorded as a signal in workflow history. API: `ListApprovals` (filter by namespace, status, workflow ID and type), `GetApproval`, `DecideApproval` (approve or reject with comment). UI: an inbox with filters, one-click decisions, expiry countdown and a full audit trail. Test: timeout, duplicate decision, concurrent conflicting decisions, and history replay after a decision.

### 10.5 Triggers (X05)

Inbound webhooks start or signal a workflow with a payload mapping, verified with HMAC-SHA256 in `X-Chronos-Signature` computed over the raw body with a per-trigger secret; compared in constant time (`hmac.Equal`, section 18.12); the verification rejects a timestamp older than 5 minutes to prevent replay (`X-Chronos-Timestamp`). The trigger maps JSON fields to workflow input, workflow ID (with a template and optional dedupe key so a retried webhook does not start twice), namespace and task queue, and records a delivery row with status. Outbound webhooks fire on workflow events (started, completed, failed, timed out, terminated) with retries (exponential backoff, at most 10 attempts, then dead-lettered and shown in the UI) and a delivery log with response status and latency. Secrets are stored encrypted or referenced, never returned in list responses or written to history. Verification reads the raw body bytes first (bounded and HMAC-checked over those bytes), then binds JSON from the same bytes — never HMAC over re-marshaled JSON.

### 10.6 Visual debugging (X06)

The history page has: a compact event timeline grouped by activity, timer and child; a waterfall showing duration and gaps; a parent and children tree; a replay stepper (previous and next event, showing pending activities, timers and buffered signals at each point, computed from the history in the browser); and a side-by-side diff of two executions of the same type that highlights the first diverging event. The stepper must handle histories up to 10,000 events in the browser without blocking the main thread for more than 100ms.

### 10.7 Developer experience extras (X08, X11, X12, X13, X14, X15)

- **Time-skipping dev server (X08):** `chronos dev --skip-time` advances the server clock only for timers, workflow task timers, retries and schedule next-fire calculations by a configurable step (default 1 hour per `--skip-time-step`), never for real wall-clock timestamps recorded in new events; each skip is logged and exposed on `/health`. It is disabled unless the flag is present and never runs in production mode.
- **Scaffolding (X11):** `chronos new <name> --lang go|ts` generates a service with one workflow, one activity, a test using the test environment, a Dockerfile and a README. Generated Go code builds with `go test ./...` and the scaffold prints the next command to run.
- **Deadlines (X12):** a workflow calls `workflow.Deadline(ctx, workflow.DeadlineOptions{At, Escalation})` or declares a deadline in its start options. Escalation kinds: signal a handler, call a webhook, raise priority to a configured key, or fail the workflow with a timeout error. The engine stores the deadline as a timer independent of workflow code so it fires even if the workflow is blocked or no worker is polling; one escalation per deadline; idempotent on replay. Test: deadline fires with a stopped worker.
- **Connectors (X13):** `sdk/connectors` provides activities for HTTP (default start-to-close 30s, retries 3 with exponential backoff), Postgres SQL (30s, 3 retries), S3-compatible storage (5m, 3 retries), SMTP email (30s, 5 retries) and Slack webhook (10s, 3 retries), each overridable per call. Secrets come from references (`secret://name`) resolved on the worker, never stored in history; missing secrets fail the activity with a non-retryable configuration error. S3 uses AWS SDK v2 (`service/s3`); Postgres uses pgx; HTTP uses the SDK's shared SSRF-validating client; Slack is a plain JSON webhook POST through that client (no Slack library); SMTP uses stdlib `net/smtp` over a context-deadline connection (upgrade path recorded in DECISIONS).
- **Config as code (X15):** `chronos apply -f dir/` reads YAML for namespaces, task queues, releases, indexed attribute definitions, schedules, concurrency groups, triggers, quotas, alert rules and declarative definitions, computes a diff, and applies it idempotently (`--dry-run` prints the diff). Resources are keyed by namespace and name, unknown kinds or fields fail validation before any change, and each apply records a revision in the definitions table. `chronos apply --prune` deletes managed resources absent from the files with confirmation.
- **Quotas and metering (X14):** per-namespace limits on concurrent executions, actions per second (starts, signals, updates and schedule actions count as actions), and stored bytes, enforced by the gateway and background jobs; exceeding a quota rejects the request with `ResourceExhausted` cause `QuotaExceeded` or pauses schedule actions. Usage counters (actions, storage bytes, concurrent executions, per workflow type) are updated transactionally and exposed through `GetQuota`/`SetQuota`, metric names, a CLI, and a dashboard page with the current period and limits. Test: quota exhaustion blocks starts and recovers after the window resets.

### 10.8 Alert rules (X10)

An alert rule is a namespace-scoped record with a unique name and: a filter expression over workflow attributes (using the catalog filter language), a rule kind `duration_exceeded` with a threshold duration or `failure_rate` with a count and window (for example at least 5 failures in 10 minutes), a destination webhook (URL, HMAC secret reference, optional Slack-compatible payload), a cooldown (default 15 minutes) and enabled flag. The background evaluator runs every 30 seconds, evaluates enabled rules, and fires an alert event when the condition matches; it records at most one open alert per rule and workflow (or per rule for a rate condition) and suppresses repeats during the cooldown. Delivery uses the outbox with exponential backoff, at most 10 attempts, then marks the delivery failed and shows it in the UI. `ListAlertRules`, `GetAlertRule`, `SetAlertRule`, `DeleteAlertRule`, `ListAlertEvents` expose management and history; metric `chronos_alert_rules_fired_total{rule,kind}` counts fires. UI: an alert rules page with a test-fire action and an open alert list. Test: a long-running workflow triggers once, a failing burst triggers a rate alert once per cooldown, and delivery retries to the dead state.

---

**Cross-cutting Chronos+ requirements.** Every Chronos+ feature is namespace-scoped, authorized through the same role and authorizer model as parity APIs, rate-limited through the same gateway limits, and exposed through the corresponding service, CLI and UI pages named above. Mutating extras that touch workflow state or catalog-visible records write the state change, catalog update and outbox event in one transaction (X07). All externally callable mutating APIs accept an idempotency key or request ID where retry can repeat work, and all list APIs use opaque keyset pagination with a 1,000-row maximum page. Extras must not bypass event history, payload codecs, indexed-attribute limits, principal attribution, retention or replication rules: for example an approval decision is a signal in workflow history, a trigger start uses the normal start policies, and a deadline escalation uses normal signal/priority APIs. Each extra has at least one conformance scenario named after its X-row and concrete metrics where listed in Appendix I.1. No additional X rows are added in this pass: the sixteen existing rows are specified at a level that can be implemented and tested without ambiguity.

