package history

import (
	"context"

	"chronos/design/sketches/internal/persistence"
)

// AppendEvents appends history events inside the caller's
// transaction. The generated append statement is product code
// (sqlc); the sketch keeps the port shape only.
//
// AppendEvents lives here (section 18.1); reads land in
// history_read.go with the implementing task.
func (r Repository) AppendEvents(ctx context.Context, events []persistence.Event) error {
	return nil
}
