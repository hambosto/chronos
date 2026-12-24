package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// BufferRequest carries one event arriving during an outstanding
// workflow task (the M2.2 mechanism; signal producers land M5).
type BufferRequest struct {
	WorkflowID  string
	EventType   string
	Data        []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// BufferWorkflowTaskEvent holds one event arriving during an
// outstanding workflow task in mutable_state.buffered_events
// (section 7.2.5; DECISIONS section 65). Completion flushes the
// buffer in arrival order after WorkflowTaskCompleted. With no
// outstanding task there is nothing to buffer into.
func (s *Service) BufferWorkflowTaskEvent(ctx context.Context, in BufferRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		if _, lockTaskErr := s.LockedWorkflowTask(row); lockTaskErr != nil {
			return ErrNoWorkflowTask
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		// Validate the payload is JSON (buffering must not store
		// corrupt data that completion would later flush).
		var compacted jsontext.Value
		if unmarshalErr := json.Unmarshal(in.Data, &compacted); unmarshalErr != nil {
			return fmt.Errorf("execution: buffer data: %w", unmarshalErr)
		}
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: in.EventType, Data: compacted,
		})
		// The in-flight record's db_version must track the CAS
		// version or the outstanding token goes stale on the
		// first buffered event (completion checks both).
		previousVersion := row.DBVersion
		row.DBVersion++
		if mutable.WorkflowTask != nil {
			mutable.WorkflowTask.DBVersion = row.DBVersion
		}
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		return tx.UpdateExecution(ctx, Write{
			Row: row, ExpectedDBVersion: previousVersion,
		})
	})
}
