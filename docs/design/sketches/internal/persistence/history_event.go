package persistence

// Event is one history event value.
type Event struct {
	ID   int64
	Type string
	Data []byte
}
