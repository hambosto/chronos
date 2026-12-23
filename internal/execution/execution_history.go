package execution

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrHistoryGap reports a non-dense append (event_id != next_event_id).
var ErrHistoryGap = errors.New("execution: history event id is not dense")

// ErrExecutionClosed reports an append to a closed execution (I7).
var ErrExecutionClosed = errors.New("execution: execution is closed")

// ErrStateMismatch reports rebuilt state differing from persisted state.
var ErrStateMismatch = errors.New("execution: mutable state mismatch")

// ErrExecutionNotFound reports an unknown execution key.
var ErrExecutionNotFound = errors.New("execution: execution not found")

// DescribeRequest identifies one execution for DescribeWorkflow.
type DescribeRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// HistoryRequest selects one dense history page (I1).
type HistoryRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
	FromEventID int64
	Limit       int32
}

// GetHistory returns dense history events (I1) from fromEventID.
// An empty RunID resolves the current run (SDK history-by-ID).
func (s *Service) GetHistory(ctx context.Context, in HistoryRequest) ([]persistence.Event, error) {
	if ctx == nil {
		return nil, persistence.ErrNilContext
	}
	var out []persistence.Event
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		if in.RunID == (uuid.UUID{}) {
			current, cerr := tx.CurrentRun(ctx, CurrentKey{
				NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID,
			})
			if cerr != nil {
				return fmt.Errorf("execution: current run: %w", cerr)
			}
			in.RunID = current.RunID
		}
		events, err := tx.HistoryEvents(ctx, HistoryQuery(in))
		if err != nil {
			return fmt.Errorf("execution: history: %w", err)
		}
		out = events
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DescribeWorkflow returns the execution summary. An empty
// RunID resolves the current run (SDK describe-by-ID surface).
func (s *Service) DescribeWorkflow(ctx context.Context, in DescribeRequest) (Description, error) {
	if ctx == nil {
		return Description{}, persistence.ErrNilContext
	}
	var out Description
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		if in.RunID == (uuid.UUID{}) {
			current, cerr := tx.CurrentRun(ctx, CurrentKey{
				NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID,
			})
			if cerr != nil {
				if errors.Is(cerr, persistence.ErrNoRows) {
					return ErrExecutionNotFound
				}
				return fmt.Errorf("execution: current run: %w", cerr)
			}
			in.RunID = current.RunID
		}
		row, err := tx.ExecutionSnapshot(ctx, Key(in))
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: describe: %w", err)
		}
		out = Description{
			HistoryLength: row.HistoryLength, NextEventID: row.NextEventID,
			State: row.State, Status: row.Status,
		}
		return nil
	})
	if err != nil {
		return Description{}, err
	}
	return out, nil
}
