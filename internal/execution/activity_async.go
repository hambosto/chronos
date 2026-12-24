package execution

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ActivityCompleteByIDRequest carries one completion addressed
// by workflow/activity ID with an optional run ID (section
// 7.4 async completion, A04).
type ActivityCompleteByIDRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	ActivityID  string
	RunID       uuid.UUID
	Result      []byte
}

// ActivityFailByIDRequest carries one failure addressed by
// workflow/activity ID with an optional run ID.
type ActivityFailByIDRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	ActivityID  string
	RunID       uuid.UUID
	Failure     []byte
	FailureType string
}

// CompleteActivityByID completes one open activity addressed
// by workflow/activity ID (optional run ID narrows to one run;
// empty resolves the current run, section 7.4). Any later
// completion is rejected (first terminal outcome wins, §69).
func (s *Service) CompleteActivityByID(ctx context.Context, in ActivityCompleteByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, tx, in.NamespaceID, in.WorkflowID, in.ActivityID, in.RunID)
		if err != nil {
			return err
		}
		result := in.Result
		if len(result) == 0 {
			result = []byte("null")
		}
		return s.AppendActivityTerminal(ctx, tx, row, mutable, act, actKey, EventActivityCompleted, jsontext.Value(result), "", "")
	})
}

// FailActivityByID fails one open activity addressed by
// workflow/activity ID through the retry policy (A01).
func (s *Service) FailActivityByID(ctx context.Context, in ActivityFailByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, tx, in.NamespaceID, in.WorkflowID, in.ActivityID, in.RunID)
		if err != nil {
			return err
		}
		failureType := in.FailureType
		if failureType == "" && len(in.Failure) > 0 {
			var attrs struct {
				Type string `json:"type"`
			}
			if jsonErr := json.Unmarshal(in.Failure, &attrs); jsonErr == nil {
				failureType = attrs.Type
			}
		}
		failureType = cmp.Or(failureType, "ApplicationError")
		failure := in.Failure
		if len(failure) == 0 {
			failure = []byte("null")
		}
		_, resolveErr := s.ResolveActivityFailure(ctx, tx, row, mutable, act, actKey, jsontext.Value(failure), failureType, "")
		return resolveErr
	})
}

// LockedActivityByID locks the execution for one by-ID
// completion and validates the activity is open and running
// in the resolved run (§7.4; closed workflows reject late
// completions the same way). Unknown activity is
// ErrStaleActivityToken (first-terminal-wins, §69).
func (s *Service) LockedActivityByID(
	ctx context.Context,
	tx Tx,
	namespaceID uuid.UUID,
	workflowID string,
	activityID string,
	runID uuid.UUID,
) (Execution, *ActivityState, MutableState, string, error) {
	if runID == (uuid.UUID{}) {
		current, err := tx.CurrentRun(ctx, CurrentKey{
			NamespaceID: namespaceID, WorkflowID: workflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
			}
			return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: current run: %w", err)
		}
		runID = current.RunID
	}
	row, err := tx.LockExecution(ctx, Key{
		NamespaceID: namespaceID, WorkflowID: workflowID, RunID: runID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
		}
		return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: lock execution: %w", err)
	}
	if row.State == StateClosed {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return Execution{}, nil, MutableState{}, "", err
	}
	act, open := mutable.Activities[activityID]
	if !open {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	return row, act, mutable, activityID, nil
}
