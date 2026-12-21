package execution

// State is mutable execution state rebuilt from history.
type State struct {
	Version     int64
	NextEventID int64
}

// Event is one history event value.
type Event struct {
	ID   int64
	Type string
}

// Command is one workflow-task command value.
type Command struct {
	Kind string
}
