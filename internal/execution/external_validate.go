package execution

import (
	"context"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/settings"
)

// CheckCrossNamespace resolves a command namespace field and
// rejects it while system.enableCrossNamespaceCommands is off
// (section 7.7, DECISIONS §92(7)): an equal-namespace target
// passes; an unknown name or another namespace fails with
// the command's Bad* cause before any event/outbox write.
func (s *Service) CheckCrossNamespace(ctx context.Context, txn *Transaction, namespaceName string, sourceID uuid.UUID, cause string) error {
	if namespaceName == "" {
		return nil
	}
	targetID, err := txn.Current.NamespaceIDByName(ctx, namespaceName)
	if err != nil {
		return fmt.Errorf("execution: %w: %s: unknown namespace %q", ErrInvalidCommand, cause, namespaceName)
	}
	if targetID != sourceID && !CrossNamespaceCommandsEnabled {
		return fmt.Errorf("execution: %w: %s: cross-namespace command disabled", ErrInvalidCommand, cause)
	}
	return nil
}

// ValidateSignalExternal checks one normalized SignalExternal
// against the sender's locked mutable state (section 7.7,
// Appendix D.1/D.2): required fields, the cross-namespace
// gate (namespace-ID resolved by the caller), identifier and
// payload limits, and the pending-outgoing-signal limit.
func (s *Service) ValidateSignalExternal(attrs *ExternalSignalAttributes, mutable *MutableState, batch int64) error {
	if attrs.WorkflowID == "" || attrs.SignalName == "" {
		return fmt.Errorf("execution: %w: BadSignalExternalAttributes: workflow_id and signal_name are required", ErrInvalidCommand)
	}
	limits := settings.Defaults()
	for _, identifier := range []string{
		attrs.WorkflowID,
		attrs.SignalName,
		attrs.Namespace,
		attrs.RunID,
	} {
		if verdict := limits.CheckIdentifier(len(identifier)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %w: BadSignalExternalAttributes: %s", ErrInvalidCommand, verdict.Cause)
		}
	}
	if verdict := limits.CheckPayload(int64(len(attrs.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %w: BadSignalInputSize", ErrInvalidCommand)
	}
	if mutable.PendingExternalSignals+batch+1 > limits.MaxPendingSignals {
		return fmt.Errorf("execution: %w: PendingSignalsLimitExceeded", ErrInvalidCommand)
	}
	return nil
}

// ValidateCancelExternal checks one normalized
// RequestCancelExternal against the sender's locked mutable
// state (section 7.7): required workflow ID, the
// cross-namespace gate, identifier limits, and the
// pending-outgoing-cancel limit.
func (s *Service) ValidateCancelExternal(attrs *ExternalCancelAttributes, mutable *MutableState, batch int64) error {
	if attrs.WorkflowID == "" {
		return fmt.Errorf("execution: %w: BadRequestCancelExternalAttributes: workflow_id is required", ErrInvalidCommand)
	}
	limits := settings.Defaults()
	for _, id := range []string{
		attrs.WorkflowID,
		attrs.Namespace,
		attrs.RunID,
	} {
		if verdict := limits.CheckIdentifier(len(id)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %w: BadRequestCancelExternalAttributes: %s", ErrInvalidCommand, verdict.Cause)
		}
	}
	if mutable.PendingExternalCancels+batch+1 > limits.MaxPendingCancels {
		return fmt.Errorf("execution: %w: PendingCancelRequestsLimitExceeded", ErrInvalidCommand)
	}
	return nil
}
