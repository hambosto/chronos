package execution

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// NormalizeStart validates one start request and applies its
// defaults (section 7.1/Appendix B): ID policies, timeout bounds
// (task timeout 0 means 10s, over 120s rejected; run timeout
// defaults to the execution timeout), payload and identifier
// limits. Idempotent: StartInTransaction re-normalizes its input.
func (s *Service) NormalizeStart(req *StartRequest) (StartRequest, error) {
	if req.RunID == (uuid.UUID{}) {
		return StartRequest{}, ErrRunIDRequired
	}
	if req.WorkflowID == "" || req.WorkflowType == "" || req.TaskQueue == "" {
		return StartRequest{}, fmt.Errorf("execution: workflow_id, workflow_type and task_queue are required: %w", ErrInvalidPolicy)
	}
	req.ReusePolicy = cmp.Or(req.ReusePolicy, ReuseAllowDuplicate)
	req.ConflictPolicy = cmp.Or(req.ConflictPolicy, ConflictFail)
	// Workflow retry policy materialization (Appendix B):
	// present policy takes documented defaults (1s initial,
	// coeff 2.0, max 100x initial); absent stays absent
	// (no retry unless set).
	if err := ValidateRetryPolicyState(MaterializeRetryPolicy(req.RetryPolicy)); err != nil {
		return StartRequest{}, fmt.Errorf("execution: %w: %w", ErrInvalidPolicy, err)
	}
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
	// Incompatible policy combinations (upstream
	// ValidateWorkflowIDReusePolicy,
	// chasm/lib/workflow/validator.go:111-124): an explicit
	// conflict policy (non-default after cmp.Or above, i.e.
	// anything but the fail default when the caller named it —
	// Chronos strings carry no "explicit" bit, so any
	// non-default conflict with terminate_if_running reuse is
	// rejected; reject_duplicate + terminate_existing likewise).
	if req.ReusePolicy == ReuseTerminateIfRunning &&
		req.ConflictPolicy != ConflictFail {
		return StartRequest{}, fmt.Errorf("execution: incompatible id reuse/conflict policies: %w", ErrInvalidPolicy)
	}
	if req.ReusePolicy == ReuseRejectDuplicate &&
		req.ConflictPolicy == ConflictTerminateExisting {
		return StartRequest{}, fmt.Errorf("execution: incompatible id reuse/conflict policies: %w", ErrInvalidPolicy)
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

// StartInTransaction runs the one-transaction start body (section 7.1)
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
func (s *Service) StartInTransaction(ctx context.Context, txn *Transaction, req *StartRequest) (StartOutcome, error) {
	var result StartOutcome
	normalized, err := s.NormalizeStart(req)
	if err != nil {
		return StartOutcome{}, err
	}
	req = &normalized
	execTimeout, convErr := safecast.Convert[int32](req.ExecutionTimeoutSeconds)
	if convErr != nil {
		return StartOutcome{}, fmt.Errorf("execution: execution timeout: %w", ErrInvalidPolicy)
	}
	runTimeout, convErr := safecast.Convert[int32](req.RunTimeoutSeconds)
	if convErr != nil {
		return StartOutcome{}, fmt.Errorf("execution: run timeout: %w", ErrInvalidPolicy)
	}
	taskTimeout, convErr := safecast.Convert[int32](req.TaskTimeoutSeconds)
	if convErr != nil {
		return StartOutcome{}, fmt.Errorf("execution: task timeout: %w", ErrInvalidPolicy)
	}
	err = func() error {
		namespaceID, err := txn.Current.NamespaceID(ctx, req.Namespace)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrNamespaceNotFound
			}
			return fmt.Errorf("execution: namespace id: %w", err)
		}
		if namespaceID != req.NamespaceID {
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
				result = StartOutcome{RunID: existing.RunID, FirstRunID: existing.FirstRunID}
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
						result = StartOutcome{RunID: existing.RunID, FirstRunID: existing.FirstRunID}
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
					result = StartOutcome{RunID: currentExec.RunID, FirstRunID: currentExec.FirstRunID}
					return nil
				default:
					return &AlreadyStartedError{
						WorkflowID:     req.WorkflowID,
						RunID:          currentExec.RunID,
						FirstRunID:     currentExec.FirstRunID,
						StartRequestID: req.RequestID,
					}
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
				return &AlreadyStartedError{
					WorkflowID:     req.WorkflowID,
					RunID:          closed[0].RunID,
					FirstRunID:     closed[0].FirstRunID,
					StartRequestID: req.RequestID,
				}
			}
		case ReuseAllowDuplicateFailedOnly:
			if len(closed) > 0 {
				latest := closed[0].Status
				failed := latest == "failed" || latest == "canceled" ||
					latest == "timed_out" || latest == "terminated"
				if !failed {
					return &AlreadyStartedError{
						WorkflowID:     req.WorkflowID,
						RunID:          closed[0].RunID,
						FirstRunID:     closed[0].FirstRunID,
						StartRequestID: req.RequestID,
					}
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
		// First-run chain expiration (upstream
		// WorkflowExecutionExpirationTime, mutable_state_impl.go:
		// 9457): absolute deadline; successors inherit it
		// verbatim (mutable_state_impl.go:2962-2965).
		var expiration *time.Time
		if execTimeout > 0 {
			deadline := now.Add(time.Duration(execTimeout) * time.Second)
			expiration = &deadline
		}
		var retryPolicyJSON []byte
		if req.RetryPolicy != nil {
			retryPolicyJSON, err = json.Marshal(req.RetryPolicy, json.Deterministic(true))
			if err != nil {
				return fmt.Errorf("start in tx: %w", err)
			}
		}
		if err := txn.Rows.InsertExecution(ctx, &Execution{
			NamespaceID:         req.NamespaceID,
			WorkflowID:          req.WorkflowID,
			RunID:               req.RunID,
			Kind:                KindWorkflow,
			WorkflowType:        req.WorkflowType,
			TaskQueue:           req.TaskQueue,
			State:               StateRunning,
			Status:              StatusRunning,
			Paused:              false,
			NextEventID:         NextEventID,
			DBVersion:           InitialDBVersion,
			ExecutionTimeoutS:   execTimeoutPtr,
			RunTimeoutS:         runTimeoutPtr,
			TaskTimeoutS:        taskTimeout,
			RetryPolicy:         retryPolicyJSON,
			Attempt:             1,
			FirstRunID:          req.RunID,
			Annotations:         annotationsJSON,
			IndexedAttributes:   indexedJSON,
			PriorityKey:         DefaultTaskPriority,
			MutableState:        mutableJSON,
			HistoryLength:       ScheduledHistoryLength,
			HistoryBytes:        historyBytes,
			Version:             0,
			StartTime:           now,
			ExecutionExpiration: expiration,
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
		if err := txn.History.AppendEvents(ctx, []Event{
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
				FireAt:      *expiration,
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
		result = StartOutcome{RunID: req.RunID, FirstRunID: req.RunID, Started: true}
		return txn.History.NotifyTasks(ctx, req.TaskQueue)
	}()
	if err != nil {
		return StartOutcome{}, err
	}
	return result, nil
}
