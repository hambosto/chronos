// Package dispatch owns task-queue polling (section 17.1): the
// long-poll loop waits outside any transaction (LISTEN wakeup,
// timer sweep, or request context) and each claim attempt is a
// short execution transaction. Claim delivery semantics live in
// internal/execution (section 7.2); wakeups live in
// internal/persistence/pool (section 18.7).
package dispatch
