package dispatch

// Service is the dispatcher slice (section 17.1): it owns the
// long-poll wait loop only. State transitions stay in
// internal/execution behind the Claimer port; the LISTEN/NOTIFY
// wakeup stays behind the Wakeup port (section 18.7).
type Service struct {
	claimer Claimer
	wakeup  Wakeup
}

// New constructs the dispatcher over its claim and wakeup ports.
// wakeup may be nil (claim-sweep-only polling, section 3).
func New(claimer Claimer, wakeup Wakeup) *Service {
	return &Service{claimer: claimer, wakeup: wakeup}
}
