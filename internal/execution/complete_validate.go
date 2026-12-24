package execution

import (
	"context"
	"fmt"
	"uuid"
)

// ValidatedCommands is the pre-validated command batch of one
// workflow-task completion (section 7.2 step 4): every command
// decoded and checked before any event appends, so a bad command
// aborts the whole transaction with no partial history. The
// per-command attribute maps are keyed by command position; the
// apply phase (ApplyCommands) consumes them in command order.
type ValidatedCommands struct {
	Terminal          string
	Schedules         map[int]ActivityAttributes
	Cancels           map[int]CancelAttributes
	Timers            map[int]TimerAttributes
	TimerCancels      map[int]TimerCancelAttributes
	Markers           map[int]MarkerAttributes
	AnnotationMods    map[int]map[string]string
	IndexedUpserts    map[int]map[string]any
	UpdateResponses   map[string][]CommandResponse
	UpdateOrder       []string
	BatchActivities   map[string]bool
	BatchTimers       map[string]bool
	BatchTimerCancels map[string]bool
}

// ValidateCommands decodes and validates one completion batch
// (Appendix D.2 causes): terminal kind, activity schedule/cancel,
// timer start/cancel, update responses, markers, annotations and
// indexed attributes. Called by CompleteWorkflowTask inside the
// caller's transaction before any event appends; the indexed
// upsert validation reads the namespace's registered definitions
// through the same transaction.
func (s *Service) ValidateCommands(ctx context.Context, tx Tx, namespaceID uuid.UUID, commands []Command, mutable MutableState) (ValidatedCommands, error) {
	validated := ValidatedCommands{
		Schedules:         map[int]ActivityAttributes{},
		Cancels:           map[int]CancelAttributes{},
		Timers:            map[int]TimerAttributes{},
		TimerCancels:      map[int]TimerCancelAttributes{},
		Markers:           map[int]MarkerAttributes{},
		AnnotationMods:    map[int]map[string]string{},
		IndexedUpserts:    map[int]map[string]any{},
		UpdateResponses:   map[string][]CommandResponse{},
		BatchActivities:   map[string]bool{},
		BatchTimers:       map[string]bool{},
		BatchTimerCancels: map[string]bool{},
	}
	for index, command := range commands {
		switch command.Kind {
		case "CompleteWorkflow":
			validated.Terminal = StatusCompleted
		case "FailWorkflow":
			validated.Terminal = StatusFailed
		case "CancelWorkflow":
			validated.Terminal = StatusCanceled
		case "ScheduleActivity":
			attrs, err := command.ScheduleAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			attrs.Normalize()
			if err := s.ValidateScheduleActivity(attrs, mutable, validated.BatchActivities); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchActivities[attrs.ActivityID] = true
			validated.Schedules[index] = attrs
		case "RequestCancelActivity":
			attrs, err := command.CancelAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateCancelActivity(attrs, mutable, validated.BatchActivities); err != nil {
				return ValidatedCommands{}, err
			}
			validated.Cancels[index] = attrs
		case "StartTimer":
			attrs, err := command.TimerAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateStartTimer(attrs, mutable, validated.BatchTimers); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchTimers[attrs.TimerID] = true
			validated.Timers[index] = attrs
		case "CancelTimer":
			attrs, err := command.TimerCancelAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateCancelTimer(attrs, mutable, validated.BatchTimers, validated.BatchTimerCancels); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchTimerCancels[attrs.TimerID] = true
			validated.TimerCancels[index] = attrs
		case "UpdateResponse":
			if command.UpdateID == "" {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: missing update id", ErrInvalidCommand)
			}
			switch command.Outcome {
			case "accepted", "rejected", "completed":
			default:
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: unknown outcome %q", ErrInvalidCommand, command.Outcome)
			}
			known := false
			if _, ok := mutable.AcceptedUpdates[command.UpdateID]; ok {
				known = true
			}
			for _, pending := range mutable.PendingUpdates {
				if pending.UpdateID == command.UpdateID {
					known = true
				}
			}
			if !known {
				replayed := false
				for _, ref := range mutable.Events {
					if ref.Type == EventUpdateAccepted || ref.Type == EventUpdateCompleted {
						replayed = true
					}
				}
				if !replayed {
					return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: unknown update %s", ErrInvalidCommand, command.UpdateID)
				}
			}
			if _, seen := validated.UpdateResponses[command.UpdateID]; !seen {
				validated.UpdateOrder = append(validated.UpdateOrder, command.UpdateID)
			}
			validated.UpdateResponses[command.UpdateID] = append(validated.UpdateResponses[command.UpdateID], CommandResponse{
				Outcome: command.Outcome, Result: command.Result, Failure: command.Failure,
			})
		case "RecordMarker":
			attrs, err := command.MarkerAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			validated.Markers[index] = attrs
		case "ModifyAnnotations":
			mods, err := command.AnnotationAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			validated.AnnotationMods[index] = mods
		case "UpsertIndexedAttributes":
			upserts, err := command.IndexedAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateIndexedUpsert(ctx, tx, namespaceID, upserts); err != nil {
				return ValidatedCommands{}, err
			}
			validated.IndexedUpserts[index] = upserts
		default:
			return ValidatedCommands{}, fmt.Errorf("execution: %w: %s", ErrInvalidCommand, command.Kind)
		}
	}
	return validated, nil
}
