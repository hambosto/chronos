// Package execution is the engine: the pure workflow state machine core
// (section 4/17.1) plus the start/describe/history application
// operations. Transition logic is pure values in, events/commands out;
// persistence happens only through the bundle's single transaction
// site (section 18a.6). Core slices import no pgx/transport types.
package execution

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrWorkflowAlreadyStarted reports a start conflicting with a running
// execution under the fail conflict policy, or a reuse policy rejecting
// a retained closed execution (section 7.1).
var ErrWorkflowAlreadyStarted = errors.New("execution: workflow already started")

// ErrNamespaceNotFound reports an unknown namespace id.
var ErrNamespaceNotFound = errors.New("execution: namespace not found")

// ErrInvalidPolicy reports an unknown reuse/conflict policy or an
// out-of-range timeout.
var ErrInvalidPolicy = errors.New("execution: invalid id policy")

// ErrRunIDRequired reports a start whose run ID was not minted at the edge.
var ErrRunIDRequired = errors.New("execution: run id is required")

// ErrLimitExceeded reports a limit error verdict; the wrapped cause
// string names the Appendix A limit that fired.
var ErrLimitExceeded = errors.New("execution: limit exceeded")

// AlreadyStartedError carries the structured ids for the
// WorkflowExecutionAlreadyStartedFailure detail (Appendix D.6;
// upstream errordetails fields start_request_id/run_id/
// first_execution_run_id): the conflicting run, its chain head,
// and the caller's start request ID. errors.Is matches
// ErrWorkflowAlreadyStarted.
type AlreadyStartedError struct {
	WorkflowID     string
	StartRequestID string
	RunID          uuid.UUID
	FirstRunID     uuid.UUID
}

// Error returns the sentinel message (detail fields ride the
// typed value, not the string).
func (e *AlreadyStartedError) Error() string { return ErrWorkflowAlreadyStarted.Error() }

// Unwrap exposes the sentinel for errors.Is.
func (e *AlreadyStartedError) Unwrap() error { return ErrWorkflowAlreadyStarted }

// Reuse policies (section 7.1).
const (
	ReuseAllowDuplicate           = "allow_duplicate"
	ReuseAllowDuplicateFailedOnly = "allow_duplicate_failed_only"
	ReuseRejectDuplicate          = "reject_duplicate"
	ReuseTerminateIfRunning       = "terminate_if_running"
)

// Conflict policies (section 7.1).
const (
	ConflictFail              = "fail"
	ConflictUseExisting       = "use_existing"
	ConflictTerminateExisting = "terminate_existing"
)

// StartRequest carries one workflow start. RunID is a UUIDv7 minted at
// the edge and carried in (section 18.6); the service never mints IDs.
type StartRequest struct {
	Annotations       map[string]string
	Headers           map[string]string
	IndexedAttributes map[string]string
	//exhaustruct:optional
	RetryPolicy             *RetryPolicyState
	WorkflowType            string
	ReusePolicy             string
	Identity                string
	RequestID               string
	WorkflowID              string
	ConflictPolicy          string
	TaskQueue               string
	Namespace               string
	Input                   []byte
	RunTimeoutSeconds       int64
	TaskTimeoutSeconds      int64
	ExecutionTimeoutSeconds int64
	NamespaceID             uuid.UUID
	RunID                   uuid.UUID
}

// Service is the execution (engine) slice: state transitions live here
// (section 18a.6); persistence is reached only through its narrow
// one-method port, inside the one transaction each operation opens.
type Service struct {
	persistence Persistence
	waiters     Waiters
}

// New constructs the execution service over its persistence port.
func New(persist Persistence) *Service {
	return &Service{persistence: persist}
}

// StartOutcome reports one start's result (section 7.1):
// Started distinguishes a fresh insert (true) from a
// dedupe/use-existing return of the existing run (false);
// FirstRunID is the chain head (upstream
// StartWorkflowExecutionResponse fields).
type StartOutcome struct {
	RunID      uuid.UUID
	FirstRunID uuid.UUID
	Started    bool
}

// StartWorkflow runs the one-transaction start (section 7.1) by
// delegating to StartInTransaction inside its own transaction.
func (s *Service) StartWorkflow(ctx context.Context, req *StartRequest) (StartOutcome, error) {
	if ctx == nil {
		return StartOutcome{}, persistence.ErrNilContext
	}
	if req.RunID == (uuid.UUID{}) {
		return StartOutcome{}, ErrRunIDRequired
	}
	var result StartOutcome
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		outcome, startErr := s.StartInTransaction(ctx, &txn, req)
		if startErr != nil {
			return startErr
		}
		result = outcome
		return nil
	})
	if err != nil {
		return StartOutcome{}, fmt.Errorf("start workflow: %w", err)
	}
	return result, nil
}
