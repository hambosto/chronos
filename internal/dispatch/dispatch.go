// Package dispatch owns task-queue polling (section 17.1): the
// long-poll loop waits outside any transaction (LISTEN wakeup,
// timer sweep, or request context) and each claim attempt is a
// short execution transaction. Claim delivery semantics live in
// internal/execution (section 7.2); wakeups live in
// internal/persistence/pool (section 18.7).
package dispatch

// Service is the dispatcher slice (section 17.1): it owns the
// long-poll wait loop only. State transitions stay in
// internal/execution behind the Claimer port; the LISTEN/NOTIFY
// wakeup stays behind the Wakeup port (section 18.7).
type Service struct {
	claimer Claimer
	stats   StatsPort
	wakeup  Wakeup
}

// New constructs the dispatcher over its claim, stats, and wakeup
// ports. wakeup may be nil (claim-sweep-only polling, section 3).
func New(claimer Claimer, stats StatsPort, wakeup Wakeup) *Service {
	return &Service{
		claimer: claimer,
		stats:   stats,
		wakeup:  wakeup,
	}
}
