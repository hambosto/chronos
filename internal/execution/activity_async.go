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
	"github.com/hambosto/chronos/internal/settings"
)

// ActivityCompleteByIDRequest carries one completion addressed
// by workflow/activity ID with an optional run ID (section
// 7.4 async completion, A04).
type ActivityCompleteByIDRequest struct {
	WorkflowID  string
	ActivityID  string
	Result      []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// ActivityFailByIDRequest carries one failure addressed by
// workflow/activity ID with an optional run ID.
type ActivityFailByIDRequest struct {
	WorkflowID  string
	ActivityID  string
	FailureType string
	Failure     []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// CompleteActivityByID completes one open activity addressed
// by workflow/activity ID (optional run ID narrows to one run;
// empty resolves the current run, section 7.4). Any later
// completion is rejected (first terminal outcome wins, §69).
func (s *Service) CompleteActivityByID(ctx context.Context, req *ActivityCompleteByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	limits := settings.Defaults()
	oversize := limits.CheckPayload(int64(len(req.Result))).Level == settings.LevelError
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, &txn, req.NamespaceID, req.WorkflowID, req.ActivityID, req.RunID)
		if err != nil {
			return err
		}
		if oversize {
			failure := ServerFailurePayload("CompleteResultExceedsLimit")
			_, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, actKey, jsontext.Value(failure), ServerErrorFailureType, "")
			return resolveErr
		}
		result := req.Result
		if len(result) == 0 {
			result = []byte("null")
		}
		return s.AppendActivityTerminal(ctx, &txn, &row, &mutable, act, actKey, EventActivityCompleted, jsontext.Value(result), "", "")
	}); err != nil {
		return fmt.Errorf("complete activity by id: %w", err)
	}
	return nil
}

// FailActivityByID fails one open activity addressed by
// workflow/activity ID through the retry policy (A01).
func (s *Service) FailActivityByID(ctx context.Context, req *ActivityFailByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, &txn, req.NamespaceID, req.WorkflowID, req.ActivityID, req.RunID)
		if err != nil {
			return err
		}
		failureType := req.FailureType
		if failureType == "" && len(req.Failure) > 0 {
			var attrs struct {
				Type string `json:"type"`
			}
			if jsonErr := json.Unmarshal(req.Failure, &attrs); jsonErr == nil {
				failureType = attrs.Type
			}
		}
		failureType = cmp.Or(failureType, "ApplicationError")
		failure := req.Failure
		if len(failure) == 0 {
			failure = []byte("null")
		}
		limits := settings.Defaults()
		if limits.CheckPayload(int64(len(failure))).Level == settings.LevelError {
			failure = ServerFailurePayload("FailureExceedsLimit")
			failureType = ServerErrorFailureType
		}
		_, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, actKey, jsontext.Value(failure), failureType, "")
		return resolveErr
	}); err != nil {
		return fmt.Errorf("fail activity by id: %w", err)
	}
	return nil
}

// LockedActivityByID locks the execution for one by-ID
// completion and validates the activity is open and running
// in the resolved run (§7.4; closed workflows reject late
// completions the same way). Unknown activity is
// ErrStaleActivityToken (first-terminal-wins, §69).
func (s *Service) LockedActivityByID(
	ctx context.Context,
	txn *Transaction,
	namespaceID uuid.UUID,
	workflowID string,
	activityID string,
	runID uuid.UUID,
) (Execution, *ActivityState, MutableState, string, error) {
	if runID == (uuid.UUID{}) {
		current, err := txn.Current.CurrentRun(ctx, CurrentKey{
			NamespaceID: namespaceID,
			WorkflowID:  workflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
			}
			return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: current run: %w", err)
		}
		runID = current.RunID
	}
	row, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: namespaceID,
		WorkflowID:  workflowID,
		RunID:       runID,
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
	if !open || act.Status != ActivityStatusRunning {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	return row, act, mutable, activityID, nil
}
