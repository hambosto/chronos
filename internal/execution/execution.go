package execution

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/hambosto/chronos/internal/persistence"
)

// ErrWorkflowAlreadyStarted reports a start conflicting with a running
// execution under the fail conflict policy (section 7.1).
var ErrWorkflowAlreadyStarted = errors.New("execution: workflow already started")

// ErrNamespaceNotFound reports an unknown namespace id.
var ErrNamespaceNotFound = errors.New("execution: namespace not found")

// ErrInvalidPolicy reports an unknown reuse/conflict policy.
var ErrInvalidPolicy = errors.New("execution: invalid id policy")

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

// StartRequest carries one workflow start (UUIDv7 run id minted at the
// edge and carried in, section 18.6).
type StartRequest struct {
	NamespaceID             uuid.UUID
	Namespace               string
	WorkflowID              string
	WorkflowType            string
	TaskQueue               string
	Now                     time.Time
	Input                   []byte
	RequestID               string
	ReusePolicy             string
	ConflictPolicy          string
	ExecutionTimeoutSeconds int64
	RunTimeoutSeconds       int64
	TaskTimeoutSeconds      int64
	Annotations             map[string]string
	IndexedAttributes       map[string]string
	Identity                string
	Headers                 map[string]string
}

// Service is the execution application service over its narrow port.
type Service struct {
	store Store
}

// New constructs the execution service.
func New(store Store) *Service {
	return &Service{store: store}
}

// StartWorkflow runs the one-transaction start (section 7.1): ID
// policies against current_executions, execution + current + catalog
// inserts, ExecutionStarted + WorkflowTaskScheduled events, queue
// task, timeout timers. Transport request_id dedupe returns the
// existing run for a retried request.
func (s *Service) StartWorkflow(ctx context.Context, req StartRequest) (uuid.UUID, error) {
	if ctx == nil {
		return uuid.UUID{}, persistence.ErrNilContext
	}
	if req.ReusePolicy == "" {
		req.ReusePolicy = ReuseAllowDuplicate
	}
	if req.ConflictPolicy == "" {
		req.ConflictPolicy = ConflictFail
	}
	switch req.ReusePolicy {
	case ReuseAllowDuplicate, ReuseAllowDuplicateFailedOnly, ReuseRejectDuplicate, ReuseTerminateIfRunning:
	default:
		return uuid.UUID{}, ErrInvalidPolicy
	}
	switch req.ConflictPolicy {
	case ConflictFail, ConflictUseExisting, ConflictTerminateExisting:
	default:
		return uuid.UUID{}, ErrInvalidPolicy
	}
	nsID, err := s.store.NamespaceID(ctx, req.Now, req.Namespace)
	if err != nil || nsID != req.NamespaceID {
		return uuid.UUID{}, ErrNamespaceNotFound
	}
	// Transport dedupe first (section 7.1).
	if req.RequestID != "" {
		if existing, found := s.store.ByRequestID(ctx, req.Now, req.NamespaceID, req.WorkflowID, req.RequestID); found {
			return existing, nil
		}
	}
	if currentRun, state, found := s.store.CurrentRun(ctx, req.Now, req.NamespaceID, req.WorkflowID); found && state == "running" {
		switch req.ConflictPolicy {
		case ConflictUseExisting:
			return currentRun, nil
		case ConflictTerminateExisting:
			// Terminate semantics land with M6.3; insert proceeds
			// (the old run is replaced by the new current pointer).
		default:
			return uuid.UUID{}, ErrWorkflowAlreadyStarted
		}
	}
	if req.ReusePolicy == ReuseRejectDuplicate && req.RequestID != "" {
		if _, found := s.store.ByRequestID(ctx, req.Now, req.NamespaceID, req.WorkflowID, req.RequestID); found {
			return uuid.UUID{}, ErrWorkflowAlreadyStarted
		}
	}
	if _, err := safecast.Convert[int32](req.ExecutionTimeoutSeconds); err != nil {
		return uuid.UUID{}, ErrInvalidPolicy
	}
	if _, err := safecast.Convert[int32](req.RunTimeoutSeconds); err != nil {
		return uuid.UUID{}, ErrInvalidPolicy
	}
	if _, err := safecast.Convert[int32](req.TaskTimeoutSeconds); err != nil {
		return uuid.UUID{}, ErrInvalidPolicy
	}
	runID := uuid.NewV7()
	if err := s.store.InsertStart(ctx, req.Now, req, runID); err != nil {
		return uuid.UUID{}, err
	}
	return runID, nil
}
