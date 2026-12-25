// Package execution is the engine: the pure workflow state machine core
// (section 4/17.1) plus the start/describe/history application
// operations. Transition logic is pure values in, events/commands out;
// persistence happens only through the bundle's single transaction
// site (section 18a.6). Core slices import no pgx/transport types.
package execution

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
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
	Annotations             map[string]string
	Headers                 map[string]string
	IndexedAttributes       map[string]string
	ReusePolicy             string
	WorkflowType            string
	Namespace               string
	Identity                string
	RequestID               string
	WorkflowID              string
	ConflictPolicy          string
	TaskQueue               string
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
	persistence      Persistence
	queryWaiters     map[string]chan QueryOutcome
	updateWaiters    map[string]chan UpdateOutcome
	bufferedOutcomes map[string][]UpdateOutcome
	mu               sync.Mutex
}

// New constructs the execution service over its persistence port.
func New(persist Persistence) *Service {
	return &Service{
		persistence:   persist,
		queryWaiters:  map[string]chan QueryOutcome{},
		updateWaiters: map[string]chan UpdateOutcome{},
	}
}

// NormalizeStart validates one start request and applies its
// defaults (section 7.1/Appendix B): ID policies, timeout bounds
// (task timeout 0 means 10s, over 120s rejected; run timeout
// defaults to the execution timeout), payload and identifier
// limits. Idempotent: StartInTx re-normalizes its input.
func (s *Service) NormalizeStart(req *StartRequest) (StartRequest, error) {
	if req.RunID == (uuid.UUID{}) {
		return StartRequest{}, ErrRunIDRequired
	}
	req.ReusePolicy = cmp.Or(req.ReusePolicy, ReuseAllowDuplicate)
	req.ConflictPolicy = cmp.Or(req.ConflictPolicy, ConflictFail)
	switch req.ReusePolicy {
	case ReuseAllowDuplicate, ReuseAllowDuplicateFailedOnly, ReuseRejectDuplicate, ReuseTerminateIfRunning:
	default:
		return StartRequest{}, ErrInvalidPolicy
	}
	switch req.ConflictPolicy {
	case ConflictFail, ConflictUseExisting, ConflictTerminateExisting:
	default:
		return StartRequest{}, ErrInvalidPolicy
	}
	limits := settings.Defaults()
	if verdict := limits.CheckPayload(int64(len(req.Input))); verdict.Level == settings.LevelError {
		return StartRequest{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	for _, identifier := range []string{
		req.WorkflowID,
		req.WorkflowType,
		req.TaskQueue,
		req.Identity,
		req.RequestID,
	} {
		if verdict := limits.CheckIdentifier(len(identifier)); verdict.Level == settings.LevelError {
			return StartRequest{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	execTimeout, err := safecast.Convert[int32](req.ExecutionTimeoutSeconds)
	if err != nil {
		return StartRequest{}, fmt.Errorf("execution: execution timeout: %w", ErrInvalidPolicy)
	}
	runTimeout, err := safecast.Convert[int32](req.RunTimeoutSeconds)
	if err != nil {
		return StartRequest{}, fmt.Errorf("execution: run timeout: %w", ErrInvalidPolicy)
	}
	taskTimeout, err := safecast.Convert[int32](req.TaskTimeoutSeconds)
	if err != nil {
		return StartRequest{}, fmt.Errorf("execution: task timeout: %w", ErrInvalidPolicy)
	}
	if execTimeout < 0 || runTimeout < 0 || taskTimeout < 0 {
		return StartRequest{}, fmt.Errorf("execution: negative timeout: %w", ErrInvalidPolicy)
	}
	taskTimeout = cmp.Or(taskTimeout, DefaultWorkflowTaskTimeoutS)
	if taskTimeout > MaxWorkflowTaskTimeoutS {
		return StartRequest{}, fmt.Errorf("execution: task timeout exceeds 120 seconds: %w", ErrInvalidPolicy)
	}
	// Run timeout defaults to the execution timeout
	// (Appendix B; DECISIONS section 70(4)).
	if runTimeout == 0 && execTimeout > 0 {
		runTimeout = execTimeout
	}
	req.TaskTimeoutSeconds = int64(taskTimeout)
	req.RunTimeoutSeconds = int64(runTimeout)
	return *req, nil
}

// StartWorkflow runs the one-transaction start (section 7.1) by
// delegating to StartInTx inside its own transaction.
func (s *Service) StartWorkflow(ctx context.Context, req *StartRequest) (uuid.UUID, error) {
	if ctx == nil {
		return uuid.UUID{}, persistence.ErrNilContext
	}
	if req.RunID == (uuid.UUID{}) {
		return uuid.UUID{}, ErrRunIDRequired
	}
	var result uuid.UUID
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		started, startErr := s.StartInTx(ctx, &tx, req)
		if startErr != nil {
			return startErr
		}
		result = started
		return nil
	})
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("start workflow: %w", err)
	}
	return result, nil
}

// StartInTx runs the one-transaction start body (section 7.1)
// inside the caller's transaction: it resolves the namespace,
// dedupes the transport request_id, locks current_executions
// then the current execution, applies the reuse/conflict
// policies, terminates a replaced run when the policy requires
// it, and inserts the new execution, current pointer,
// ExecutionStarted + WorkflowTaskScheduled events, queue task,
// timeout timers and catalog row, finishing with the
// in-transaction pg_notify wakeup delivered at commit. Shared
// by StartWorkflow and SignalOrStartWorkflow (DECISIONS
// section 73(3): one transaction start-if-absent + signal).
func (s *Service) StartInTx(ctx context.Context, txn *Transaction, req *StartRequest) (uuid.UUID, error) {
	var result uuid.UUID
	normalized, err := s.NormalizeStart(req)
	if err != nil {
		return uuid.UUID{}, err
	}
	req = &normalized
	execTimeout, convErr := safecast.Convert[int32](req.ExecutionTimeoutSeconds)
	if convErr != nil {
		return uuid.UUID{}, fmt.Errorf("execution: execution timeout: %w", ErrInvalidPolicy)
	}
	runTimeout, convErr := safecast.Convert[int32](req.RunTimeoutSeconds)
	if convErr != nil {
		return uuid.UUID{}, fmt.Errorf("execution: run timeout: %w", ErrInvalidPolicy)
	}
	taskTimeout, convErr := safecast.Convert[int32](req.TaskTimeoutSeconds)
	if convErr != nil {
		return uuid.UUID{}, fmt.Errorf("execution: task timeout: %w", ErrInvalidPolicy)
	}
	err = func() error {
		nsID, err := txn.Current.NamespaceID(ctx, req.Namespace)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrNamespaceNotFound
			}
			return fmt.Errorf("execution: namespace id: %w", err)
		}
		if nsID != req.NamespaceID {
			return ErrNamespaceNotFound
		}
		// Transport dedupe first (section 7.1): a retried start returns
		// the existing run regardless of ID policies.
		if req.RequestID != "" {
			existing, err := txn.Rows.ExecutionByRequestID(ctx, RequestIDKey{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RequestID:   req.RequestID,
			})
			if err == nil {
				result = existing.RunID
				return nil
			}
			if !errors.Is(err, persistence.ErrNoRows) {
				return fmt.Errorf("execution: request_id dedupe: %w", err)
			}
		}
		// Claim-then-lock serializes concurrent starts per workflow
		// ID even when no current row exists yet: the claim insert
		// waits on a concurrent winner's transaction, then the lock
		// reads the authoritative pointer.
		if err := txn.Current.ClaimCurrent(ctx, &Current{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
			State:       StateRunning,
			Status:      StatusRunning,
		}); err != nil {
			return fmt.Errorf("execution: claim current: %w", err)
		}
		current, err := txn.Current.LockCurrent(ctx, CurrentKey{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
		})
		if err != nil {
			return fmt.Errorf("execution: lock current: %w", err)
		}
		// A current pointer whose execution row does not exist yet is
		// our own claim above (the winner inserts the execution row in
		// this same transaction). Any other current run is a real
		// predecessor governed by the ID policies.
		if _, serr := txn.Rows.ExecutionSnapshot(ctx, Key{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       current.RunID,
		}); serr == nil {
			currentExec, err := txn.Rows.LockExecution(ctx, Key{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       current.RunID,
			})
			if err != nil {
				return fmt.Errorf("execution: lock current execution: %w", err)
			}
			if currentExec.State == StateRunning {
				// Dedupe recheck under the current lock: a concurrent
				// start that committed while we waited is the same
				// transport retry, not a conflict.
				if req.RequestID != "" {
					existing, derr := txn.Rows.ExecutionByRequestID(ctx, RequestIDKey{
						NamespaceID: req.NamespaceID,
						WorkflowID:  req.WorkflowID,
						RequestID:   req.RequestID,
					})
					if derr == nil {
						result = existing.RunID
						return nil
					}
					if !errors.Is(derr, persistence.ErrNoRows) {
						return fmt.Errorf("execution: request_id dedupe: %w", derr)
					}
				}
				terminate := req.ReusePolicy == ReuseTerminateIfRunning ||
					req.ConflictPolicy == ConflictTerminateExisting
				switch {
				case terminate:
					if err := s.Terminate(ctx, txn, &TerminateRequest{
						Execution: currentExec,
						Status:    StatusTerminated,
						Reason:    "replaced by start",
					}); err != nil {
						return err
					}
				case req.ConflictPolicy == ConflictUseExisting:
					result = currentExec.RunID
					return nil
				default:
					return ErrWorkflowAlreadyStarted
				}
			}
		}
		// Reuse policy against retained closed executions (section
		// 7.1: reuse checks only retained closed executions).
		closed, err := txn.Rows.LockClosedExecutions(ctx, WorkflowKey{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
		})
		if err != nil {
			return fmt.Errorf("execution: lock closed executions: %w", err)
		}
		switch req.ReusePolicy {
		case ReuseRejectDuplicate:
			if len(closed) > 0 {
				return ErrWorkflowAlreadyStarted
			}
		case ReuseAllowDuplicateFailedOnly:
			if len(closed) > 0 {
				latest := closed[0].Status
				failed := latest == "failed" || latest == "canceled" ||
					latest == "timed_out" || latest == "terminated"
				if !failed {
					return ErrWorkflowAlreadyStarted
				}
			}
		}
		// Insert the new run: execution row, current pointer, events
		// 1–2, queue task, timeout timers, catalog row (section 7.1).
		annotationsJSON, err := json.Marshal(req.Annotations, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: annotations: %w", err)
		}
		indexedJSON, err := json.Marshal(req.IndexedAttributes, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: indexed attributes: %w", err)
		}
		startedData, err := json.Marshal(struct {
			Headers           map[string]string `json:"headers"`
			Annotations       map[string]string `json:"annotations"`
			IndexedAttributes map[string]string `json:"indexed_attributes"`
			WorkflowType      string            `json:"workflow_type"`
			TaskQueue         string            `json:"task_queue"`
			Identity          string            `json:"identity"`
			RequestID         string            `json:"request_id"`
			Input             jsontext.Value    `json:"input"`
		}{
			WorkflowType:      req.WorkflowType,
			TaskQueue:         req.TaskQueue,
			Input:             jsontext.Value(req.Input),
			Identity:          req.Identity,
			RequestID:         req.RequestID,
			Headers:           req.Headers,
			Annotations:       req.Annotations,
			IndexedAttributes: req.IndexedAttributes,
		}, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: started data: %w", err)
		}
		startAnnotations := maps.Clone(req.Annotations)
		seedMutable := MutableState{
			RequestID:   req.RequestID,
			Input:       jsontext.Value(req.Input),
			Identity:    req.Identity,
			Headers:     req.Headers,
			Annotations: startAnnotations,
			Events: []MutableEventRef{
				{
					ID:   StartedEventID,
					Type: EventExecutionStarted,
				},
				{
					ID:   ScheduledEventID,
					Type: EventWorkflowTaskScheduled,
				},
			},
		}
		mutableJSON, err := seedMutable.Encode()
		if err != nil {
			return err
		}
		historyBytes := int64(len(startedData)) + int64(len("{}"))
		var execTimeoutPtr, runTimeoutPtr *int32
		if execTimeout > 0 {
			execTimeoutPtr = &execTimeout
		}
		if runTimeout > 0 {
			runTimeoutPtr = &runTimeout
		}
		now := txn.Clock.Now()
		if err := txn.Rows.InsertExecution(ctx, &Execution{
			NamespaceID:       req.NamespaceID,
			WorkflowID:        req.WorkflowID,
			RunID:             req.RunID,
			Kind:              KindWorkflow,
			WorkflowType:      req.WorkflowType,
			TaskQueue:         req.TaskQueue,
			State:             StateRunning,
			Status:            StatusRunning,
			Paused:            false,
			NextEventID:       NextEventID,
			DBVersion:         InitialDBVersion,
			ExecutionTimeoutS: execTimeoutPtr,
			RunTimeoutS:       runTimeoutPtr,
			TaskTimeoutS:      taskTimeout,
			Attempt:           1,
			FirstRunID:        req.RunID,
			Annotations:       annotationsJSON,
			IndexedAttributes: indexedJSON,
			PriorityKey:       DefaultTaskPriority,
			MutableState:      mutableJSON,
			HistoryLength:     ScheduledHistoryLength,
			HistoryBytes:      historyBytes,
			Version:           0,
			StartTime:         now,
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		if err := txn.Current.UpsertCurrent(ctx, &Current{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
			State:       StateRunning,
			Status:      StatusRunning,
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		if err := txn.History.AppendEvents(ctx, []persistence.Event{
			{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				EventID:     StartedEventID,
				Type:        EventExecutionStarted,
				Timestamp:   now,
				Data:        startedData,
			},
			{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				EventID:     ScheduledEventID,
				Type:        EventWorkflowTaskScheduled,
				Timestamp:   now,
				Data:        []byte("{}"),
			},
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
			NamespaceID:      req.NamespaceID,
			Queue:            req.TaskQueue,
			Kind:             KindWorkflow,
			WorkflowID:       req.WorkflowID,
			RunID:            req.RunID,
			ScheduledEventID: ScheduledEventID,
			Attempt:          1,
			Priority:         DefaultTaskPriority,
			FairnessWeight:   1,
			Vtime:            0,
			VisibleAt:        now,
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
			NamespaceID: req.NamespaceID,
			Queue:       req.TaskQueue,
			Kind:        KindWorkflow,
			Event:       QueueEventAdd,
			At:          now,
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		if execTimeout > 0 {
			if err := txn.Timers.InsertTimer(ctx, &Timer{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				Kind:        TimerExecutionTimeout,
				FireAt:      now.Add(time.Duration(execTimeout) * time.Second),
				Version:     0,
			}); err != nil {
				return fmt.Errorf("start in tx: %w", err)
			}
		}
		if runTimeout > 0 {
			if err := txn.Timers.InsertTimer(ctx, &Timer{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				Kind:        TimerRunTimeout,
				FireAt:      now.Add(time.Duration(runTimeout) * time.Second),
				Version:     0,
			}); err != nil {
				return fmt.Errorf("start in tx: %w", err)
			}
		}
		historyLength := int64(ScheduledHistoryLength)
		historySize := historyBytes
		transitions := int64(1)
		if err := txn.Catalog.InsertCatalog(ctx, &Catalog{
			NamespaceID:          req.NamespaceID,
			WorkflowID:           req.WorkflowID,
			RunID:                req.RunID,
			Kind:                 KindWorkflow,
			WorkflowType:         req.WorkflowType,
			Status:               StatusRunning,
			TaskQueue:            req.TaskQueue,
			Paused:               false,
			StartTime:            now,
			Annotations:          annotationsJSON,
			IndexedAttributes:    indexedJSON,
			HistoryLength:        &historyLength,
			HistorySizeBytes:     &historySize,
			StateTransitionCount: &transitions,
		}); err != nil {
			return fmt.Errorf("start in tx: %w", err)
		}
		result = req.RunID
		return txn.History.NotifyTasks(ctx, req.TaskQueue)
	}()
	if err != nil {
		return uuid.UUID{}, err
	}
	return result, nil
}
