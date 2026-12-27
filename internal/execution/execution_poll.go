package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/hambosto/chronos/internal/persistence"
)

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
