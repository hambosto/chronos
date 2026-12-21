package worker

// SessionMode is sealed: only SingleSessionOptions and
// MultiSessionOptions implement it, so both-set is unrepresentable.
type SessionMode interface {
	sessionMode()
}

// SingleSessionOptions binds the worker to one stable session identity.
type SingleSessionOptions struct {
	StableIdentity string
}

func (SingleSessionOptions) sessionMode() {}

// MultiSessionOptions serves many sessions from one worker.
type MultiSessionOptions struct{}

func (MultiSessionOptions) sessionMode() {}
