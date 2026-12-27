package execution

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"
)

// ApplyUpdateResponses appends validated UpdateResponse outcomes
// after terminal events (section 7.6): accepted appends
// UpdateAccepted and records acceptance; completed appends
// UpdateCompleted with its outcome; a rejection writes no event
// (the error rides the waiter only). Outcomes queue into
// wakeIDs/wakeOutcomes for the caller to fire after commit
// (DECISIONS section 74). Pending updates the batch addressed
// leave mutable state; completed ones record for dedupe.
func (s *Service) ApplyUpdateResponses(row *Execution, mutable *MutableState, validated *ValidatedCommands, batch []Event, nextID, historyLen, historyBytes int64, now time.Time, completedEventID int64, wakeIDs *[]string, wakeOutcomes *[]UpdateOutcome) (outBatch []Event, outNextID, outHistoryLen, outHistoryBytes int64, err error) {
	for _, updateID := range validated.UpdateOrder {
		for _, response := range validated.UpdateResponses[updateID] {
			switch response.Outcome {
			case UpdateStageAccepted:
				data, marshalErr := json.Marshal(struct {
					UpdateID          string `json:"update_id"`
					AcceptedRequestID string `json:"accepted_request_message_id"`
					SequencingEventID int64  `json:"sequencing_event_id"`
				}{
					UpdateID:          updateID,
					AcceptedRequestID: updateID,
					SequencingEventID: completedEventID,
				}, json.Deterministic(true))
				if marshalErr != nil {
					return nil, 0, 0, 0, fmt.Errorf("execution: update accepted data: %w", marshalErr)
				}
				batch = append(batch, Event{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					EventID:     nextID,
					Type:        EventUpdateAccepted,
					Timestamp:   now,
					Data:        data,
				})
				if mutable.AcceptedUpdates == nil {
					mutable.AcceptedUpdates = map[string]int64{}
				}
				mutable.AcceptedUpdates[updateID] = nextID
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage: UpdateStageAccepted,
				})
			case UpdateStageRejected:
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage:        UpdateStageRejected,
					FailureData:  []byte(response.Failure),
					RejectReason: string(response.Failure),
				})
			case StatusCompleted:
				// Outcome carries result-or-failure for replay
				// compat; result/failure ride explicitly so a
				// later PollUpdate (waiter missed) reconstructs
				// the same OutcomeData/FailureData split as the
				// waiter path below.
				outcomeValue := response.Result
				if len(response.Failure) > 0 {
					outcomeValue = response.Failure
				}
				data, marshalErr := json.Marshal(struct {
					UpdateID        string         `json:"update_id"`
					Outcome         jsontext.Value `json:"outcome"`
					Result          jsontext.Value `json:"result,omitempty"`
					Failure         jsontext.Value `json:"failure,omitempty"`
					AcceptedEventID int64          `json:"accepted_event_id"`
				}{
					UpdateID:        updateID,
					AcceptedEventID: completedEventID,
					Outcome:         outcomeValue,
					Result:          jsontext.Value(response.Result),
					Failure:         jsontext.Value(response.Failure),
				}, json.Deterministic(true))
				if marshalErr != nil {
					return nil, 0, 0, 0, fmt.Errorf("execution: update completed data: %w", marshalErr)
				}
				batch = append(batch, Event{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					EventID:     nextID,
					Type:        EventUpdateCompleted,
					Timestamp:   now,
					Data:        data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage:       UpdateStageCompleted,
					OutcomeData: []byte(response.Result),
					FailureData: []byte(response.Failure),
				})
			}
		}
	}
	if len(validated.UpdateResponses) > 0 {
		mutable.PendingUpdates = slices.DeleteFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			_, addressed := validated.UpdateResponses[p.UpdateID]
			return addressed
		})
		for updateID := range mutable.AcceptedUpdates {
			for _, response := range validated.UpdateResponses[updateID] {
				if response.Outcome == StatusCompleted {
					delete(mutable.AcceptedUpdates, updateID)
					if mutable.CompletedUpdates == nil {
						mutable.CompletedUpdates = map[string]bool{}
					}
					mutable.CompletedUpdates[updateID] = true
				}
			}
		}
		for _, updateID := range validated.UpdateOrder {
			for _, response := range validated.UpdateResponses[updateID] {
				if response.Outcome == StatusCompleted {
					if mutable.CompletedUpdates == nil {
						mutable.CompletedUpdates = map[string]bool{}
					}
					mutable.CompletedUpdates[updateID] = true
				}
			}
		}
		// Close after acceptance: wake accepted-but-open
		// updates with AcceptedUpdateCompletedWorkflow in
		// ResolveAfterComplete, once closeStatus is known.
	}
	return batch, nextID, historyLen, historyBytes, nil
}
