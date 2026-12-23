package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// BufferRequest carries one event arriving during an outstanding
// workflow task (the M2.2 mechanism; signal producers land M5).
type BufferRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
	EventType   string
	Data        []byte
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
		if _, err := s.LockedWorkflowTask(row); err != nil {
			return ErrNoWorkflowTask
		}
		var mutable map[string]any
		if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
			return fmt.Errorf("execution: decode mutable state: %w", err)
		}
		var dataValue any
		if err := json.Unmarshal(in.Data, &dataValue); err != nil {
			return fmt.Errorf("execution: buffer data: %w", err)
		}
		buffered, bufferedOK := mutable["buffered_events"].([]any)
		if !bufferedOK {
			buffered = []any{}
		}
		mutable["buffered_events"] = append(buffered, map[string]any{
			"type": in.EventType, "data": dataValue,
		})
		// The in-flight record's db_version must track the CAS
		// version or the outstanding token goes stale on the
		// first buffered event (completion checks both). Bump
		// it in the same map before the single marshal below.
		previousVersion := row.DbVersion
		row.DbVersion++
		if taskRaw, taskOK := mutable["workflow_task"].(map[string]any); taskOK {
			taskRaw["db_version"] = float64(row.DbVersion)
		}
		encoded, err := json.Marshal(mutable)
		if err != nil {
			return fmt.Errorf("execution: marshal mutable state: %w", err)
		}
		row.MutableState = encoded
		return tx.UpdateExecution(ctx, Write{
			Row: row, ExpectedDbVersion: previousVersion,
		})
	})
}
