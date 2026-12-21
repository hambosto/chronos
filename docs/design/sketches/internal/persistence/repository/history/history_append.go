package history

import (
	"chronos/design/sketches/internal/persistence"
	"context"
)

// AppendEvents appends history events inside the caller's
// transaction. The generated append statement is product code
// (sqlc); the sketch keeps the port shape only.
//
// history_append.go owns only appends (section 18.1); reads land in
// history_read.go with the implementing task.
func (r Repository) AppendEvents(ctx context.Context, events []persistence.Event) error {
	return nil
}
