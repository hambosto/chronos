package execution

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/hambosto/chronos/internal/settings"
)

// ValidatedCommands is the pre-validated command batch of one
// workflow-task completion (section 7.2 step 4): every command
// decoded and checked before any event appends, so a bad command
// aborts the whole transaction with no partial history. The
// per-command attribute maps are keyed by command position; the
// apply phase (ApplyCommands) consumes them in command order.
type ValidatedCommands struct {
	ExternalCancels   map[int]ExternalCancelAttributes
	Schedules         map[int]ActivityAttributes
	Cancels           map[int]CancelAttributes
	Timers            map[int]TimerAttributes
	TimerCancels      map[int]TimerCancelAttributes
	Markers           map[int]MarkerAttributes
	IndexedUpserts    map[int]map[string]any
	ChildStarts       map[int]ChildAttributes
	ExternalSignals   map[int]ExternalSignalAttributes
	Rollovers         map[int]RolloverAttributes
	ChildCancels      map[int]ChildCancelAttributes
	BatchActivities   map[string]bool
	UpdateResponses   map[string][]CommandResponse
	AnnotationMods    map[int]map[string]string
	BatchTimers       map[string]bool
	BatchTimerCancels map[string]bool
	BatchChildren     map[string]bool
	Terminal          string
	UpdateOrder       []string
	BatchExtSignals   int64
	BatchExtCancels   int64
}

// ValidateCommands decodes and validates one completion batch
// (Appendix D.2 causes): terminal kind, activity schedule/cancel,
// timer start/cancel, update responses, markers, annotations and
// indexed attributes. Called by CompleteWorkflowTask inside the
// caller's transaction before any event appends; the indexed
// upsert validation reads the namespace's registered definitions
// through the same transaction.
func (s *Service) ValidateCommands(ctx context.Context, txn *Transaction, namespaceID uuid.UUID, commands []Command, mutable *MutableState) (ValidatedCommands, error) {
	validated := ValidatedCommands{
		Schedules:         map[int]ActivityAttributes{},
		Cancels:           map[int]CancelAttributes{},
		Timers:            map[int]TimerAttributes{},
		TimerCancels:      map[int]TimerCancelAttributes{},
		Markers:           map[int]MarkerAttributes{},
		AnnotationMods:    map[int]map[string]string{},
		IndexedUpserts:    map[int]map[string]any{},
		ChildStarts:       map[int]ChildAttributes{},
		ChildCancels:      map[int]ChildCancelAttributes{},
		ExternalSignals:   map[int]ExternalSignalAttributes{},
		ExternalCancels:   map[int]ExternalCancelAttributes{},
		Rollovers:         map[int]RolloverAttributes{},
		UpdateResponses:   map[string][]CommandResponse{},
		BatchActivities:   map[string]bool{},
		BatchTimers:       map[string]bool{},
		BatchTimerCancels: map[string]bool{},
		BatchChildren:     map[string]bool{},
	}
	for index, command := range commands {
		switch command.Kind {
		case CommandCompleteWorkflow:
			limits := settings.Defaults()
			if verdict := limits.CheckPayload(int64(len(command.Result))); verdict.Level == settings.LevelError {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: PayloadsTooLarge: BadCompleteWorkflowAttributes", ErrInvalidCommand)
			}
			validated.Terminal = StatusCompleted
		case CommandFailWorkflow:
			limits := settings.Defaults()
			if verdict := limits.CheckPayload(int64(len(command.Failure))); verdict.Level == settings.LevelError {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: PayloadsTooLarge: BadFailWorkflowAttributes", ErrInvalidCommand)
			}
			validated.Terminal = StatusFailed
		case CommandCancelWorkflow:
			limits := settings.Defaults()
			if verdict := limits.CheckPayload(int64(len(command.Result))); verdict.Level == settings.LevelError {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: PayloadsTooLarge: BadCancelWorkflowAttributes", ErrInvalidCommand)
			}
			validated.Terminal = StatusCanceled
		case CommandScheduleActivity:
			attrs, err := command.ScheduleAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			attrs.Normalize()
			if err := s.ValidateScheduleActivity(&attrs, mutable, validated.BatchActivities); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchActivities[attrs.ActivityID] = true
			validated.Schedules[index] = attrs
		case CommandRequestCancelActivity:
			attrs, err := command.CancelAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateCancelActivity(attrs, mutable, validated.BatchActivities); err != nil {
				return ValidatedCommands{}, err
			}
			validated.Cancels[index] = attrs
		case CommandStartTimer:
			attrs, err := command.TimerAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateStartTimer(attrs, mutable, validated.BatchTimers); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchTimers[attrs.TimerID] = true
			validated.Timers[index] = attrs
		case CommandCancelTimer:
			attrs, err := command.TimerCancelAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateCancelTimer(attrs, mutable, validated.BatchTimers, validated.BatchTimerCancels); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchTimerCancels[attrs.TimerID] = true
			validated.TimerCancels[index] = attrs
		case CommandUpdateResponse:
			if command.UpdateID == "" {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: missing update id", ErrInvalidCommand)
			}
			switch command.Outcome {
			case UpdateStageAccepted, UpdateStageRejected, StatusCompleted:
			default:
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: unknown outcome %q", ErrInvalidCommand, command.Outcome)
			}
			_, accepted := mutable.AcceptedUpdates[command.UpdateID]
			known := accepted || slices.ContainsFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
				return p.UpdateID == command.UpdateID
			})
			if !known {
				replayed := slices.ContainsFunc(mutable.Events, func(r MutableEventRef) bool {
					return r.Type == EventUpdateAccepted || r.Type == EventUpdateCompleted
				})
				if !replayed {
					return ValidatedCommands{}, fmt.Errorf("execution: %w: BadUpdateMessage: unknown update %s", ErrInvalidCommand, command.UpdateID)
				}
			}
			if _, seen := validated.UpdateResponses[command.UpdateID]; !seen {
				validated.UpdateOrder = append(validated.UpdateOrder, command.UpdateID)
			}
			validated.UpdateResponses[command.UpdateID] = append(validated.UpdateResponses[command.UpdateID], CommandResponse{
				Outcome: command.Outcome,
				Result:  command.Result,
				Failure: command.Failure,
			})
		case CommandStartChildWorkflow:
			attrs, err := command.ChildAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			attrs.Normalize()
			namespaceName, nsErr := txn.Current.NamespaceIDByName(ctx, attrs.Namespace)
			if nsErr != nil && attrs.Namespace != "" {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadStartChildAttributes: unknown namespace %q", ErrInvalidCommand, attrs.Namespace)
			}
			if attrs.Namespace != "" && namespaceName != namespaceID && !CrossNamespaceCommandsEnabled {
				return ValidatedCommands{}, fmt.Errorf("execution: %w: BadStartChildAttributes: cross-namespace child start disabled", ErrInvalidCommand)
			}
			if err := s.ValidateStartChild(&attrs, mutable, validated.BatchChildren, ""); err != nil {
				return ValidatedCommands{}, err
			}
			// Indexed attributes on the child must be registered
			// (section 7.7/D.1: every indexed attribute appears in
			// ChildStartInitiated; unregistered fails the task).
			if len(attrs.IndexedAttributes) > 0 {
				upserts := make(map[string]any, len(attrs.IndexedAttributes))
				for key, value := range attrs.IndexedAttributes {
					upserts[key] = value
				}
				if err := s.ValidateIndexedUpsert(ctx, txn.Catalog, namespaceID, upserts); err != nil {
					return ValidatedCommands{}, err
				}
			}
			validated.BatchChildren[attrs.WorkflowID] = true
			validated.ChildStarts[index] = attrs
		case CommandRequestCancelChild:
			attrs, err := command.ChildCancelAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			validated.ChildCancels[index] = attrs
		case CommandSignalExternal:
			attrs, err := command.SignalExternalAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.CheckCrossNamespace(ctx, txn, attrs.Namespace, namespaceID, "BadSignalExternalAttributes"); err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateSignalExternal(&attrs, mutable, validated.BatchExtSignals); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchExtSignals++
			validated.ExternalSignals[index] = attrs
		case CommandRequestCancelExternal:
			attrs, err := command.CancelExternalAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.CheckCrossNamespace(ctx, txn, attrs.Namespace, namespaceID, "BadRequestCancelExternalAttributes"); err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateCancelExternal(&attrs, mutable, validated.BatchExtCancels); err != nil {
				return ValidatedCommands{}, err
			}
			validated.BatchExtCancels++
			validated.ExternalCancels[index] = attrs
		case CommandRollover:
			attrs, err := command.RolloverAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			attrs.Normalize()
			if err := s.ValidateRollover(&attrs); err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateRolloverIndexed(ctx, txn, namespaceID, &attrs); err != nil {
				return ValidatedCommands{}, err
			}
			validated.Rollovers[index] = attrs
			// A rollover closes the run like a terminal command
			// for signal-while-closing purposes (section 7.2.6):
			// buffered signals during a rolling-over task fail
			// it UnhandledCommand instead of applying.
			validated.Terminal = StatusRolledOver
		case CommandRecordMarker:
			attrs, err := command.MarkerAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			validated.Markers[index] = attrs
		case CommandModifyAnnotations:
			mods, err := command.AnnotationAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			validated.AnnotationMods[index] = mods
		case CommandUpsertIndexedAttributes:
			upserts, err := command.IndexedAttributes()
			if err != nil {
				return ValidatedCommands{}, err
			}
			if err := s.ValidateIndexedUpsert(ctx, txn.Catalog, namespaceID, upserts); err != nil {
				return ValidatedCommands{}, err
			}
			validated.IndexedUpserts[index] = upserts
		default:
			return ValidatedCommands{}, fmt.Errorf("execution: %w: %s", ErrInvalidCommand, command.Kind)
		}
	}
	return validated, nil
}
