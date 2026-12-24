package execution

import (
	"cmp"
	"context"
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
	Headers     map[string]string
	WorkflowID  string
	Name        string
	Identity    string
	RequestID   string
	UpdateID    string
	WaitStage   string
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

// UpdateDelivery is one pending update attached to a
// claimed task (section 7.6).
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
func (s *Service) UpdateWorkflow(ctx context.Context, in UpdateRequest) (UpdateResponse, error) {
	if ctx == nil {
		return UpdateResponse{}, persistence.ErrNilContext
	}
	in.UpdateID = cmp.Or(in.UpdateID, in.RequestID)
	if in.Name == "" || in.UpdateID == "" {
		return UpdateResponse{}, ErrInvalidUpdate
	}
	in.WaitStage = cmp.Or(in.WaitStage, UpdateStageCompleted)
	switch in.WaitStage {
	case UpdateStageAccepted, UpdateStageCompleted:
	default:
		return UpdateResponse{}, ErrInvalidUpdate
	}
	for _, text := range []string{in.Name, in.UpdateID, in.WorkflowID, in.RequestID} {
		if verdict := settings.Defaults().CheckIdentifier(len(text)); verdict.Level == settings.LevelError {
			return UpdateResponse{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	if verdict := settings.Defaults().CheckPayload(int64(len(in.Input))); verdict.Level == settings.LevelError {
		return UpdateResponse{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	waiter, err := s.RegisterUpdateWaiter(in.UpdateID)
	if err != nil {
		return UpdateResponse{}, err
	}
	defer s.UnregisterUpdateWaiter(in.UpdateID)
	alreadyAccepted := &UpdateResponse{}
	err = s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, signalErr := s.SignalTarget(ctx, tx, SignalRequest{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		})
		if signalErr != nil {
			return signalErr
		}
		mutable, decodeErr := DecodeMutableState(row.MutableState)
		if decodeErr != nil {
			return decodeErr
		}
		if slices.ContainsFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			return p.UpdateID == in.UpdateID
		}) {
			if in.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{UpdateID: in.UpdateID, Stage: UpdateStageAdmitted}
			}
			return nil
		}
		if mutable.CompletedUpdates[in.UpdateID] {
			*alreadyAccepted = UpdateResponse{UpdateID: in.UpdateID, Stage: UpdateStageCompleted}
			return nil
		}
		if _, ok := mutable.AcceptedUpdates[in.UpdateID]; ok {
			if row.State != StateRunning {
				*alreadyAccepted = UpdateResponse{
					UpdateID: in.UpdateID, Stage: UpdateStageCompleted,
					FailureData: []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`),
				}
				return nil
			}
			if in.WaitStage == UpdateStageAccepted {
				*alreadyAccepted = UpdateResponse{UpdateID: in.UpdateID, Stage: UpdateStageAccepted}
			}
			return nil
		}
		if row.State != StateRunning {
			if row.Status == StatusCompleted {
				*alreadyAccepted = UpdateResponse{
					UpdateID: in.UpdateID, Stage: UpdateStageRejected,
					RejectReason: fmt.Sprintf("execution: %s", ErrUpdateNotFound),
				}
				return fmt.Errorf("execution: workflow closed before update acceptance: %w", ErrUpdateNotFound)
			}
			return fmt.Errorf("execution: workflow closed before update acceptance: %w", ErrUpdateNotFound)
		}
		now := tx.Now()
		mutable.PendingUpdates = append(mutable.PendingUpdates, PendingUpdate{
			UpdateID: in.UpdateID, Name: in.Name, Input: in.Input,
			Identity: in.Identity, Headers: in.Headers,
		})
		pendingScheduled := mutable.PendingScheduledID()
		started := mutable.WorkflowTask != nil
		scheduledEvent := false
		if pendingScheduled == 0 && !started {
			scheduledEvent = true
			mutable.AppendEventRef(row.NextEventID, EventWorkflowTaskScheduled)
			if appendErr := tx.AppendEvents(ctx, []persistence.Event{{
				NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
				EventID: row.NextEventID, Type: EventWorkflowTaskScheduled,
				Timestamp: now, Data: []byte(`{}`),
			}}); appendErr != nil {
				return appendErr
			}
			if insertErr := tx.InsertQueueTask(ctx, QueueTask{
				NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				WorkflowID: row.WorkflowID, RunID: row.RunID,
				ScheduledEventID: row.NextEventID, Attempt: 1,
				Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
			}); insertErr != nil {
				return insertErr
			}
			row.NextEventID++
			row.HistoryLength++
			row.HistoryBytes += 2
		}
		if persistErr := s.PersistQueryBuffer(ctx, tx, row, mutable); persistErr != nil {
			return persistErr
		}
		if scheduledEvent {
			if syncErr := s.SyncCatalog(ctx, tx, CatalogKey{
				NamespaceID: row.NamespaceID, RunID: row.RunID,
			}, row.HistoryLength, row.HistoryBytes, "", nil); syncErr != nil {
				return syncErr
			}
			return tx.NotifyTasks(ctx, row.TaskQueue)
		}
		return nil
	})
	if err != nil {
		return UpdateResponse{}, err
	}
	if alreadyAccepted.Stage != "" {
		return *alreadyAccepted, nil
	}
	for {
		select {
		case outcome := <-waiter:
			resp := UpdateResponse{
				UpdateID: in.UpdateID, Stage: outcome.Stage,
				OutcomeData: outcome.OutcomeData, FailureData: outcome.FailureData,
				RejectReason: outcome.RejectReason,
			}
			if outcome.Stage == UpdateStageAccepted && in.WaitStage == UpdateStageCompleted {
				// Accepted observed; keep waiting for the
				// terminal outcome (buffered outcomes cover
				// wakes racing this re-registration).
				if buffered := s.TakeBufferedOutcomes(in.UpdateID); len(buffered) > 0 {
					last := buffered[len(buffered)-1]
					resp.Stage = last.Stage
					resp.OutcomeData = last.OutcomeData
					resp.FailureData = last.FailureData
					resp.RejectReason = last.RejectReason
					if last.Stage != UpdateStageAccepted {
						return resp, nil
					}
				}
				fresh, regErr := s.RegisterUpdateWaiter(in.UpdateID)
				if regErr != nil {
					return resp, nil
				}
				waiter = fresh
				defer s.UnregisterUpdateWaiter(in.UpdateID)
				continue
			}
			return resp, nil
		case <-ctx.Done():
			return UpdateResponse{}, ctx.Err()
		}
	}
}

// PollUpdate reads one update's stage without registering a
// waiter (section 7.6): admitted while pending, accepted
// after acceptance, completed outcomes ride waiter delivery
// only — a poll after completion reports completed with no
// payload (the UpdateWorkflow caller holds the outcome).
func (s *Service) PollUpdate(ctx context.Context, in UpdateRequest) (UpdateResponse, error) {
	if ctx == nil {
		return UpdateResponse{}, persistence.ErrNilContext
	}
	if in.UpdateID == "" {
		return UpdateResponse{}, ErrInvalidUpdate
	}
	resp := UpdateResponse{UpdateID: in.UpdateID}
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, signalErr := s.SignalTarget(ctx, tx, SignalRequest{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		})
		if signalErr != nil {
			return signalErr
		}
		mutable, decodeErr := DecodeMutableState(row.MutableState)
		if decodeErr != nil {
			return decodeErr
		}
		resp.Stage = UpdateStageAdmitted
		if slices.ContainsFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			return p.UpdateID == in.UpdateID
		}) {
			return nil
		}
		if _, ok := mutable.AcceptedUpdates[in.UpdateID]; ok {
			resp.Stage = UpdateStageAccepted
			if row.State != StateRunning {
				resp.Stage = UpdateStageCompleted
				resp.FailureData = []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`)
			}
			return nil
		}
		history, err := s.LoadHistory(ctx, tx, Key{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		})
		if err != nil {
			return err
		}
		for _, event := range history {
			if event.Type != EventUpdateCompleted {
				continue
			}
			var attrs struct {
				UpdateID string `json:"update_id"`
			}
			if jsonErr := json.Unmarshal(event.Data, &attrs); jsonErr == nil && attrs.UpdateID == in.UpdateID {
				resp.Stage = UpdateStageCompleted
			}
		}
		if resp.Stage == UpdateStageAdmitted {
			return ErrUpdateNotFound
		}
		return nil
	})
	if err != nil {
		return UpdateResponse{}, err
	}
	return resp, nil
}

// RegisterUpdateWaiter installs the one-shot waiter for an
// update ID (duplicate registration is invalid).
func (s *Service) RegisterUpdateWaiter(updateID string) (chan UpdateOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.updateWaiters == nil {
		s.updateWaiters = map[string]chan UpdateOutcome{}
	}
	if _, exists := s.updateWaiters[updateID]; exists {
		return nil, ErrInvalidUpdate
	}
	waiter := make(chan UpdateOutcome, 1)
	s.updateWaiters[updateID] = waiter
	return waiter, nil
}

// UnregisterUpdateWaiter drops an update waiter.
func (s *Service) UnregisterUpdateWaiter(updateID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.updateWaiters, updateID)
}

// WakeUpdate delivers one outcome to the registered waiter,
// or buffers it when the caller is between stages (accepted
// re-wait): a confirmed stage is never lost.
func (s *Service) WakeUpdate(updateID string, outcome UpdateOutcome) {
	s.mu.Lock()
	if s.bufferedOutcomes == nil {
		s.bufferedOutcomes = map[string][]UpdateOutcome{}
	}
	s.bufferedOutcomes[updateID] = append(s.bufferedOutcomes[updateID], outcome)
	waiter, exists := s.updateWaiters[updateID]
	delete(s.updateWaiters, updateID)
	s.mu.Unlock()
	if !exists {
		return
	}
	select {
	case waiter <- outcome:
	default:
	}
}

// TakeBufferedOutcomes drains buffered outcomes for one
// update ID (stage re-wait consumption).
func (s *Service) TakeBufferedOutcomes(updateID string) []UpdateOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	outcomes := s.bufferedOutcomes[updateID]
	delete(s.bufferedOutcomes, updateID)
	return outcomes
}
