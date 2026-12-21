package worker

// PollerBehavior selects how pollers are sized.
type PollerBehavior int

const (
	// PollerBehaviorUnspecified is the zero value: it means "no
	// explicit behavior chosen", which triggers automatic enrollment
	// where the namespace requires it (section 7.34). Constructors
	// apply the documented default; Fixed is never the zero value.
	PollerBehaviorUnspecified PollerBehavior = iota
	// PollerBehaviorFixed uses the Max*Pollers options.
	PollerBehaviorFixed
	// PollerBehaviorAutoscaling lets the server suggest poller counts.
	PollerBehaviorAutoscaling
)
