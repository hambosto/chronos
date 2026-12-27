package execution

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ErrInvalidUpdate reports a malformed update request (empty
// name or update ID; section 7.6).
var ErrInvalidUpdate = errors.New("execution: invalid update request")

// ErrUpdateAdmittedWait reports a wait_stage=admitted request:
// upstream rejects ADMITTED wait with PermissionDenied
// (service/frontend/errors.go:114; UpdateWorkflowHandler
// stage gate) — carrying the stage in the message is the
// gateway's cue to map PermissionDenied, not InvalidArgument.
var ErrUpdateAdmittedWait = errors.New("execution: update wait_stage admitted is not supported")

// UpdateLimitExceededReason is the wire reject reason for the
// recorded/in-flight update caps (§7.9).
const UpdateLimitExceededReason = "execution: update limit exceeded"

// ErrRecordedUpdateLimit reports the 2,000 recorded-update cap
// (Appendix A; §7.9 wire code FailedPrecondition).
var ErrRecordedUpdateLimit = errors.New("execution: recorded update limit exceeded")

// ErrSignalLimit reports the 10,000-signals cap (Appendix A;
// §7.9 wire code InvalidArgument).
var ErrSignalLimit = errors.New("execution: signal limit exceeded")

// ErrBusyWorkflowUpdate reports an update arriving before
// acceptance while the workflow continues as new (§7.6,
// retryable) — reachable once rollover lands (M6.4).
var ErrBusyWorkflowUpdate = errors.New("execution: busy workflow")

// ErrUpdateNotFound reports an update that the workflow
// closed before accepting, or an unknown update ID
// (section 7.6).
var ErrUpdateNotFound = errors.New("execution: update not found")

// Update stage spellings (section 7.6).
const (
	UpdateStageAdmitted  = "admitted"
	UpdateStageAccepted  = "accepted"
	UpdateStageCompleted = "completed"
	UpdateStageRejected  = "rejected"
)

// AcceptedUpdateCompletedWorkflow is the outcome failure type
// for an update accepted before the workflow closed
// (section 7.6, Appendix D).
const AcceptedUpdateCompletedWorkflow = "AcceptedUpdateCompletedWorkflow"

// PendingUpdate is one durable update request awaiting its
// handler in mutable state (section 7.6): attached to the
// next claimed task; removed when accepted/rejected.
type PendingUpdate struct {
	Headers  map[string]string `json:"headers"`
	UpdateID string            `json:"update_id"`
	Name     string            `json:"name"`
	Identity string            `json:"identity"`
	Input    []byte            `json:"input"`
}

// UpdateOutcome is the one-shot result delivered to a
// waiting UpdateWorkflow caller (in-memory waiter, §7.6).
type UpdateOutcome struct {
	Stage        string
	RejectReason string
	OutcomeData  []byte
	FailureData  []byte
}

// UpdateRequest carries one client update (section 7.6).
// UpdateID defaults to RequestID server-side when empty;
// dedupe is by update ID within the run (not across
// rollover).
type UpdateRequest struct {
	//exhaustruct:optional
	Headers    map[string]string
	WorkflowID string
	//exhaustruct:optional
	Name string
	//exhaustruct:optional
	Identity  string
	RequestID string
	UpdateID  string
	//exhaustruct:optional
	WaitStage string
	//exhaustruct:optional
	Input       []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// UpdateResponse is the engine view of one update call.
type UpdateResponse struct {
	UpdateID     string
	Stage        string
	RejectReason string
	OutcomeData  []byte
	FailureData  []byte
}

// UpdateDelivery is one pending update attached to a claimed
// task (section 7.6).
type UpdateDelivery struct {
	UpdateID string
	Name     string
	Input    []byte
}

// UpdateWorkflow registers or attaches to one update
// (section 7.6): dedupe by update ID within the run returns
// the existing outcome; otherwise the update pends in
// mutable state attached to the next claimed task and the
// caller waits for the configured stage. Closed workflows
// attach only when completed; close-before-accept is
// not-found, close-after-accept is
// AcceptedUpdateCompletedWorkflow.
func (s *Service) UpdateWorkflow(ctx context.Context, req *UpdateRequest) (UpdateResponse, error) {
	limits := settings.Defaults()
	if ctx == nil {
		return UpdateResponse{}, persistence.ErrNilContext
	}
	req.UpdateID = cmp.Or(req.UpdateID, req.RequestID)
	if req.Name == "" || req.UpdateID == "" {
		return UpdateResponse{}, ErrInvalidUpdate
	}
	req.WaitStage = cmp.Or(req.WaitStage, UpdateStageCompleted)
	switch req.WaitStage {
	case UpdateStageAccepted, UpdateStageCompleted:
	case UpdateStageAdmitted:
		return UpdateResponse{}, ErrUpdateAdmittedWait
	default:
		return UpdateResponse{}, ErrInvalidUpdate
	}
	for _, text := range []string{
		req.Name,
		req.UpdateID,
		req.WorkflowID,
		req.RequestID,
	} {
		if verdict := limits.CheckIdentifier(len(text)); verdict.Level == settings.LevelError {
			return UpdateResponse{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	if verdict := limits.CheckPayload(int64(len(req.Input))); verdict.Level == settings.LevelError {
		return UpdateResponse{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	waiter, err := s.RegisterUpdateWaiter(req.UpdateID)
	if err != nil {
		return UpdateResponse{}, err
	}
	defer s.UnregisterUpdateWaiter(req.UpdateID)
	alreadyAccepted := &UpdateResponse{}
	err = s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.SignalTarget(ctx, &txn, &SignalRequest{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
		})
		if err != nil {
			return err
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			return p.UpdateID == req.UpdateID
		}) {
			if req.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{
					UpdateID: req.UpdateID,
					Stage:    UpdateStageAdmitted,
				}
			}
			return nil
		}
		if mutable.CompletedUpdates[req.UpdateID] {
			*alreadyAccepted = UpdateResponse{
				UpdateID: req.UpdateID,
				Stage:    UpdateStageCompleted,
			}
			return nil
		}
		if _, ok := mutable.AcceptedUpdates[req.UpdateID]; ok {
			if row.State != StateRunning {
				*alreadyAccepted = UpdateResponse{
					UpdateID:    req.UpdateID,
					Stage:       UpdateStageCompleted,
					FailureData: []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`),
				}
				return nil
			}
			if req.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{
					UpdateID: req.UpdateID,
					Stage:    UpdateStageAccepted,
				}
			}
			return nil
		}
		// Recorded-update cap (§7.9): beyond 2,000 recorded
		// updates the NEW update is rejected
		// (FailedPrecondition at the wire); the execution
		// continues. Count = completed + accepted + pending.
		recordedUpdates := int64(len(mutable.CompletedUpdates) + len(mutable.AcceptedUpdates) + len(mutable.PendingUpdates))
		if recordedUpdates >= limits.MaxTotalUpdates {
			if req.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{
					UpdateID:     req.UpdateID,
					Stage:        UpdateStageRejected,
					RejectReason: UpdateLimitExceededReason,
				}
			}
			return fmt.Errorf("execution: recorded update limit exceeded: %w", ErrRecordedUpdateLimit)
		}
		// In-flight payload-size cap (upstream
		// history.maxInFlightUpdatePayloads, registry.go:
		// 451-472): admitted-but-uncompleted update inputs
		// (pending Input bytes; accepted updates' inputs are
		// not retained in mutable state, so the pending fold is
		// the enforceable majority) plus the new input must not
		// reach the cap; zero disables.
		if limits.MaxInFlightUpdatePayloads > 0 {
			inFlightBytes := int64(len(req.Input))
			for _, pending := range mutable.PendingUpdates {
				inFlightBytes += int64(len(pending.Input))
			}
			if inFlightBytes >= limits.MaxInFlightUpdatePayloads {
				if req.WaitStage == UpdateStageAccepted {
					*alreadyAccepted = UpdateResponse{
						UpdateID:     req.UpdateID,
						Stage:        UpdateStageRejected,
						RejectReason: UpdateLimitExceededReason,
					}
				}
				return fmt.Errorf("execution: in-flight update payload limit exceeded: %w", ErrRecordedUpdateLimit)
			}
		}
		// In-flight cap (Appendix A: 10 pending+accepted): the
		// NEW update is rejected the same way. Prospective
		// count (upstream registry.go:434-449 rejects when
		// inFlight >= max): the 11th admission is refused, so
		// check inFlight+1 against the strict-greater checker.
		inFlight := int64(len(mutable.PendingUpdates) + len(mutable.AcceptedUpdates) + 1)
		if verdict := limits.CheckInFlightUpdates(inFlight); verdict.Level == settings.LevelError {
			if req.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{
					UpdateID:     req.UpdateID,
					Stage:        UpdateStageRejected,
					RejectReason: UpdateLimitExceededReason,
				}
			}
			return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrRecordedUpdateLimit)
		}
		if row.State != StateRunning {
			if row.Status == StatusCompleted {
				*alreadyAccepted = UpdateResponse{
					UpdateID:     req.UpdateID,
					Stage:        UpdateStageRejected,
					RejectReason: fmt.Sprintf("execution: %s", ErrUpdateNotFound),
				}
				return fmt.Errorf("execution: workflow closed before update acceptance: %w", ErrUpdateNotFound)
			}
			return fmt.Errorf("execution: workflow closed before update acceptance: %w", ErrUpdateNotFound)
		}
		now := txn.Clock.Now()
		mutable.PendingUpdates = append(mutable.PendingUpdates, PendingUpdate{
			UpdateID: req.UpdateID,
			Name:     req.Name,
			Input:    req.Input,
			Identity: req.Identity,
			Headers:  req.Headers,
		})
		pendingScheduled := mutable.PendingScheduledID()
		started := mutable.WorkflowTask != nil
		scheduledEvent := false
		if pendingScheduled == 0 && !started {
			scheduledEvent = true
			mutable.AppendEventRef(row.NextEventID, EventWorkflowTaskScheduled)
			if err := txn.History.AppendEvents(ctx, []Event{{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     row.NextEventID,
				Type:        EventWorkflowTaskScheduled,
				Timestamp:   now,
				Data:        []byte(`{}`),
			}}); err != nil {
				return fmt.Errorf("update workflow: %w", err)
			}
			if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
				NamespaceID:      row.NamespaceID,
				Queue:            row.TaskQueue,
				Kind:             KindWorkflow,
				WorkflowID:       row.WorkflowID,
				RunID:            row.RunID,
				ScheduledEventID: row.NextEventID,
				Attempt:          1,
				Priority:         DefaultTaskPriority,
				FairnessWeight:   1,
				Vtime:            0,
				VisibleAt:        now,
			}); err != nil {
				return fmt.Errorf("update workflow: %w", err)
			}
			row.NextEventID++
			row.HistoryLength++
			row.HistoryBytes += 2
		}
		if err := s.PersistQueryBuffer(ctx, &txn, &row, &mutable); err != nil {
			return err
		}
		if scheduledEvent {
			if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
				NamespaceID: row.NamespaceID,
				RunID:       row.RunID,
			}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
				return err
			}
			return txn.History.NotifyTasks(ctx, row.TaskQueue)
		}
		return nil
	})
	if err != nil {
		return UpdateResponse{}, fmt.Errorf("update workflow: %w", err)
	}
	if alreadyAccepted.Stage != "" {
		return *alreadyAccepted, nil
	}
	for {
		// Drain buffered outcomes before parking: a wake that
		// raced registration landed in the buffer (and deleted
		// its waiter), so parking without this check deadlocks.
		if buffered := s.TakeBufferedOutcomes(req.UpdateID); len(buffered) > 0 {
			last := buffered[len(buffered)-1]
			if last.Stage != UpdateStageAccepted || req.WaitStage == UpdateStageAccepted {
				return UpdateResponse{
					UpdateID:     req.UpdateID,
					Stage:        last.Stage,
					OutcomeData:  last.OutcomeData,
					FailureData:  last.FailureData,
					RejectReason: last.RejectReason,
				}, nil
			}
			// Accepted only, waiting for completed: re-register
			// (the wake above consumed the old registration).
			s.UnregisterUpdateWaiter(req.UpdateID)
			fresh, regErr := s.RegisterUpdateWaiter(req.UpdateID)
			if regErr != nil {
				return UpdateResponse{
					UpdateID: req.UpdateID,
					Stage:    last.Stage,
				}, nil
			}
			waiter = fresh
			continue
		}
		select {
		case outcome := <-waiter:
			resp := UpdateResponse{
				UpdateID:     req.UpdateID,
				Stage:        outcome.Stage,
				OutcomeData:  outcome.OutcomeData,
				FailureData:  outcome.FailureData,
				RejectReason: outcome.RejectReason,
			}
			if outcome.Stage == UpdateStageAccepted && req.WaitStage == UpdateStageCompleted {
				// Accepted observed; keep waiting for the
				// terminal outcome (buffered outcomes are
				// drained at the top of the loop).
				s.UnregisterUpdateWaiter(req.UpdateID)
				fresh, regErr := s.RegisterUpdateWaiter(req.UpdateID)
				if regErr != nil {
					return resp, nil
				}
				waiter = fresh
				continue
			}
			return resp, nil
		case <-ctx.Done():
			return UpdateResponse{}, fmt.Errorf("update workflow: %w", ctx.Err())
		}
	}
}

// PollUpdateLongPoll blocks until the update is accepted or
// completed, bounded by the caller's context (§7.6/§8: update
// polls are server-capped at 60s by the gateway deadline).
func (s *Service) PollUpdateLongPoll(ctx context.Context, req *UpdateRequest) (UpdateResponse, error) {
	if ctx == nil {
		return UpdateResponse{}, persistence.ErrNilContext
	}
	if req.UpdateID == "" {
		return UpdateResponse{}, ErrInvalidUpdate
	}
	waiter, err := s.RegisterUpdateWaiter(req.UpdateID)
	if err != nil {
		// Duplicate registration: fall back to an immediate read.
		return s.PollUpdate(ctx, req)
	}
	defer s.UnregisterUpdateWaiter(req.UpdateID)
	// Fast path: already completed/not-found returns now;
	// accepted keeps waiting for the terminal outcome. A
	// not-found read is terminal — parking would block until
	// the caller deadline (no wake will ever arrive).
	resp, err := s.PollUpdate(ctx, req)
	if err != nil {
		return UpdateResponse{}, err
	}
	if resp.Stage == UpdateStageCompleted {
		return resp, nil
	}
	if buffered := s.TakeBufferedOutcomes(req.UpdateID); len(buffered) > 0 {
		last := buffered[len(buffered)-1]
		return UpdateResponse{
			UpdateID:     req.UpdateID,
			Stage:        last.Stage,
			OutcomeData:  last.OutcomeData,
			FailureData:  last.FailureData,
			RejectReason: last.RejectReason,
		}, nil
	}
	select {
	case outcome := <-waiter:
		return UpdateResponse{
			UpdateID:     req.UpdateID,
			Stage:        outcome.Stage,
			OutcomeData:  outcome.OutcomeData,
			FailureData:  outcome.FailureData,
			RejectReason: outcome.RejectReason,
		}, nil
	case <-ctx.Done():
		// Soft timeout (upstream pollupdate/api.go:68-79):
		// return the last known stage as a non-error response
		// instead of surfacing the context error. The gateway
		// bounds the poll at 60s; expiry yields the current
		// stage (admitted/accepted) with no outcome payload.
		return resp, nil
	}
}

// PollUpdate reads one update's stage without registering a
// waiter (section 7.6): admitted while pending, accepted
// after acceptance; a completed poll after the waiter missed
// re-reads the outcome from the UpdateCompleted event attrs
// (complete_update.go stores result-or-failure under
// "outcome") so fresh polls carry the same payload as the
// waiter path (upstream registry.go:497-523).
func (s *Service) PollUpdate(ctx context.Context, req *UpdateRequest) (UpdateResponse, error) {
	if ctx == nil {
		return UpdateResponse{}, persistence.ErrNilContext
	}
	if req.UpdateID == "" {
		return UpdateResponse{}, ErrInvalidUpdate
	}
	resp := UpdateResponse{UpdateID: req.UpdateID}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.SignalTarget(ctx, &txn, &SignalRequest{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
		})
		if err != nil {
			return err
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		resp.Stage = UpdateStageAdmitted
		if slices.ContainsFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			return p.UpdateID == req.UpdateID
		}) {
			return nil
		}
		if _, ok := mutable.AcceptedUpdates[req.UpdateID]; ok {
			resp.Stage = UpdateStageAccepted
			if row.State != StateRunning {
				resp.Stage = UpdateStageCompleted
				resp.FailureData = []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`)
			}
			return nil
		}
		history, err := s.LoadHistory(ctx, txn.History, Key{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
		})
		if err != nil {
			return err
		}
		for idx := range history {
			if history[idx].Type != EventUpdateCompleted {
				continue
			}
			var attrs struct {
				UpdateID string         `json:"update_id"`
				Outcome  jsontext.Value `json:"outcome"`
				Result   jsontext.Value `json:"result"`
				Failure  jsontext.Value `json:"failure"`
			}
			if jsonErr := json.Unmarshal(history[idx].Data, &attrs); jsonErr == nil && attrs.UpdateID == req.UpdateID {
				resp.Stage = UpdateStageCompleted
				// Explicit result/failure (current writer);
				// legacy outcome-only events fall back the
				// waiter way: a failure-shaped payload
				// ({type,message}) rides FailureData, anything
				// else rides OutcomeData.
				if len(attrs.Result) > 0 || len(attrs.Failure) > 0 {
					resp.OutcomeData = []byte(attrs.Result)
					resp.FailureData = []byte(attrs.Failure)
				} else {
					var shape struct {
						Type    string `json:"type"`
						Message string `json:"message"`
					}
					if len(attrs.Outcome) > 0 && json.Unmarshal(attrs.Outcome, &shape) == nil &&
						shape.Type != "" && shape.Message != "" {
						resp.FailureData = []byte(attrs.Outcome)
					} else {
						resp.OutcomeData = []byte(attrs.Outcome)
					}
				}
			}
		}
		if resp.Stage == UpdateStageAdmitted {
			return ErrUpdateNotFound
		}
		return nil
	})
	if err != nil {
		return UpdateResponse{}, fmt.Errorf("poll update: %w", err)
	}
	return resp, nil
}
