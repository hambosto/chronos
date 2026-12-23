package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrHistoryGap reports a non-dense append (event_id != next_event_id).
var ErrHistoryGap = errors.New("execution: history event id is not dense")

// ErrExecutionClosed reports an append to a closed execution (I7).
var ErrExecutionClosed = errors.New("execution: execution is closed")

// ErrStateMismatch reports rebuilt state differing from persisted state.
var ErrStateMismatch = errors.New("execution: mutable state mismatch")

// AppendEvent is one event to append (dense id assigned by caller).
type AppendEvent struct {
	EventID   int64
	Type      string
	Data      []byte
	Version   int64
	Principal []byte
}

// AppendEvents appends dense events with CAS on next_event_id: every
// event_id must equal the persisted next id, in order (I1). Closed
// executions reject appends (I7). One transaction via the port.
func (s *Service) AppendEvents(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, events []AppendEvent) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.store.AppendHistory(ctx, now, namespaceID, workflowID, runID, events)
}

// VerifyMutableState rebuilds mutable state from history and compares
// it to the persisted column (I2): mismatch is ErrStateMismatch.
func (s *Service) VerifyMutableState(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	persisted, err := s.store.MutableState(ctx, now, namespaceID, workflowID, runID)
	if err != nil {
		return err
	}
	rebuilt, err := RebuildMutableState(ctx, s.store, now, namespaceID, workflowID, runID)
	if err != nil {
		return err
	}
	var persistedValue, rebuiltValue any
	if err := json.Unmarshal(persisted, &persistedValue); err != nil {
		return fmt.Errorf("execution: persisted state: %w", err)
	}
	if err := json.Unmarshal(rebuilt, &rebuiltValue); err != nil {
		return fmt.Errorf("execution: rebuilt state: %w", err)
	}
	persistedJSON, err := json.Marshal(persistedValue)
	if err != nil {
		return fmt.Errorf("execution: marshal persisted: %w", err)
	}
	rebuiltJSON, err := json.Marshal(rebuiltValue)
	if err != nil {
		return fmt.Errorf("execution: marshal rebuilt: %w", err)
	}
	if string(persistedJSON) != string(rebuiltJSON) {
		return fmt.Errorf("%w: persisted %s rebuilt %s", ErrStateMismatch, persisted, rebuilt)
	}
	return nil
}

// CloseExecution closes a run (state=closed) so further appends fail (I7).
func (s *Service) CloseExecution(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, status string) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.store.CloseExecution(ctx, now, namespaceID, workflowID, runID, status)
}
