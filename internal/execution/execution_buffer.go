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
func (s *Service) BufferWorkflowTaskEvent(ctx context.Context, req *BufferRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		if _, err := s.LockedWorkflowTask(&row); err != nil {
			return ErrNoWorkflowTask
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		// Validate the payload is JSON (buffering must not store
		// corrupt data that completion would later flush).
		var compacted jsontext.Value
		if err := json.Unmarshal(req.Data, &compacted); err != nil {
			return fmt.Errorf("execution: buffer data: %w", err)
		}
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: req.EventType,
			Data: compacted,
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
		return txn.Rows.UpdateExecution(ctx, &Write{
			Row:               &row,
			ExpectedDBVersion: previousVersion,
		})
	}); err != nil {
		return fmt.Errorf("buffer workflow task event: %w", err)
	}
	return nil
}
