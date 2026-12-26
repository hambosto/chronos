package execution

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrTerminateReasonRequired reports a terminate request with
// an empty reason (section 7.8: terminate reason is REQUIRED;
// DECISIONS §92(2)).
var ErrTerminateReasonRequired = errors.New("execution: terminate reason is required")

// ErrNotInChain reports a first-run-ID target whose running
// execution does not belong to that chain (section 7.8).
var ErrNotInChain = errors.New("execution: execution is not in the named chain")

// CancelRequest carries one client cancel (section 7.8): the
// run ID names the target run, or the chain's first run ID
// (resolved to the chain's current run; run ID ignored when
// the named run is a first run and the current run differs).
// Reason is optional and becomes the cancel cause.
type CancelRequest struct {
	Reason      string
	WorkflowID  string
	RunID       uuid.UUID
	NamespaceID uuid.UUID
}

// ClientTerminateRequest carries one client terminate
// (section 7.8).
type ClientTerminateRequest struct {
	Reason      string
	Details     string
	WorkflowID  string
	RunID       uuid.UUID
	NamespaceID uuid.UUID
}

// ResolveCancelTarget locks the execution a cancel/terminate
// addresses (section 7.8): a direct run ID resolves that run
// (closed runs reject with ErrExecutionClosed through the
// callers); a first-run ID resolves the chain's current run
// and fails ErrNotInChain when the current run is not in
// that chain. An empty run ID resolves the current pointer.
func (s *Service) ResolveCancelTarget(ctx context.Context, txn *Transaction, namespaceID uuid.UUID, workflowID string, runID uuid.UUID) (Execution, error) {
	if runID == (uuid.UUID{}) {
		current, err := txn.Current.LockCurrent(ctx, CurrentKey{
			NamespaceID: namespaceID,
			WorkflowID:  workflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, ErrExecutionNotFound
			}
			return Execution{}, fmt.Errorf("execution: lock current: %w", err)
		}
		row, lockErr := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: namespaceID,
			WorkflowID:  workflowID,
			RunID:       current.RunID,
		})
		if lockErr != nil {
			return Execution{}, fmt.Errorf("execution: lock current target: %w", lockErr)
		}
		return row, nil
	}
	row, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: namespaceID,
		WorkflowID:  workflowID,
		RunID:       runID,
	})
	if err == nil {
		if row.FirstRunID == runID && row.RunID != runID {
			// Unreachable shape (a row keyed by runID whose
			// first run differs is a successor named directly):
			// direct naming wins.
			return row, nil
		}
		return row, nil
	}
	if !errors.Is(err, persistence.ErrNoRows) {
		return Execution{}, fmt.Errorf("execution: lock cancel target: %w", err)
	}
	// First-run-ID naming: the named run is the chain head;
	// resolve the chain's current run and require membership.
	current, cerr := txn.Current.LockCurrent(ctx, CurrentKey{
		NamespaceID: namespaceID,
		WorkflowID:  workflowID,
	})
	if cerr != nil {
		if errors.Is(cerr, persistence.ErrNoRows) {
			return Execution{}, ErrNotInChain
		}
		return Execution{}, fmt.Errorf("execution: lock chain current: %w", cerr)
	}
	currentRow, lerr := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: namespaceID,
		WorkflowID:  workflowID,
		RunID:       current.RunID,
	})
	if lerr != nil {
		if errors.Is(lerr, persistence.ErrNoRows) {
			return Execution{}, ErrNotInChain
		}
		return Execution{}, fmt.Errorf("execution: lock chain run: %w", lerr)
	}
	if currentRow.FirstRunID != runID {
		return Execution{}, ErrNotInChain
	}
	return currentRow, nil
}

// CancelWorkflow appends ExecutionCancelRequested in one
// transaction (section 7.8 cooperative cancellation): at
// most once per run — a repeat cancel on an
// already-cancel-requested execution is a no-op success with
// no second event (DECISIONS §92(12)). The reason becomes
// the cancel cause (metadata only, no new event type).
func (s *Service) CancelWorkflow(ctx context.Context, req *CancelRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.ResolveCancelTarget(ctx, &txn, req.NamespaceID, req.WorkflowID, req.RunID)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return err
		}
		if row.State != StateRunning {
			return ErrExecutionClosed
		}
		now := txn.Clock.Now()
		return s.AppendCancelRequested(ctx, &txn, &row, req.Reason, now)
	}); err != nil {
		return fmt.Errorf("cancel workflow: %w", err)
	}
	return nil
}

// TerminateWorkflow forcefully closes one run in one
// transaction (section 7.8): ExecutionTerminated appends,
// pending tasks and timers delete, the parent is notified,
// and open children close per their stored parent-close
// policies synchronously (Terminate, section 7.7). The
// reason is REQUIRED (empty fails validation); details are
// optional and ride the terminal event.
func (s *Service) TerminateWorkflow(ctx context.Context, req *ClientTerminateRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if req.Reason == "" {
		return ErrTerminateReasonRequired
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.ResolveCancelTarget(ctx, &txn, req.NamespaceID, req.WorkflowID, req.RunID)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return err
		}
		data, merr := json.Marshal(struct {
			Reason  string `json:"reason"`
			Details string `json:"details,omitempty"`
			Status  string `json:"status"`
		}{
			Reason:  req.Reason,
			Details: req.Details,
			Status:  StatusTerminated,
		}, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("execution: terminated data: %w", merr)
		}
		return s.Terminate(ctx, &txn, &TerminateRequest{
			Execution: row,
			Status:    StatusTerminated,
			Reason:    req.Reason,
			EventData: data,
		})
	}); err != nil {
		return fmt.Errorf("terminate workflow: %w", err)
	}
	return nil
}
