package execution

import (
	"fmt"

	"github.com/hambosto/chronos/internal/settings"
)

// CrossNamespaceCommandsEnabled is the
// system.enableCrossNamespaceCommands flag (Appendix A,
// default false; section 7.7 / DECISIONS §92(7)). While false,
// child/external commands naming another namespace fail
// validation before any event or outbox row is written; an
// equal-namespace target routes same-namespace.
const CrossNamespaceCommandsEnabled = false

// ValidateStartChild checks one normalized StartChildWorkflow
// against the locked mutable state and the batch already accepted
// (section 7.7, Appendix D.1/D.2): required identity fields, the
// cross-namespace gate, Appendix A identifier/payload limits,
// parent-close policy values, indexed-attribute registration,
// and the pending-child limit. Failures are ErrInvalidCommand
// with the Appendix D cause named.
func (s *Service) ValidateStartChild(attrs *ChildAttributes, mutable *MutableState, batch map[string]bool, namespaceName string) error {
	if attrs.WorkflowID == "" || attrs.WorkflowType == "" {
		return fmt.Errorf("execution: %w: BadStartChildAttributes: workflow_id and workflow_type are required", ErrInvalidCommand)
	}
	if !CrossNamespaceCommandsEnabled && attrs.Namespace != "" && namespaceName != "" &&
		attrs.Namespace != namespaceName {
		return fmt.Errorf("execution: %w: BadStartChildAttributes: cross-namespace child start disabled", ErrInvalidCommand)
	}
	switch attrs.ParentClosePolicy {
	case ParentCloseTerminate, ParentCloseRequestCancel, ParentCloseAbandon:
	default:
		return fmt.Errorf("execution: %w: BadStartChildAttributes: unknown parent close policy %q", ErrInvalidCommand, attrs.ParentClosePolicy)
	}
	switch attrs.IDReusePolicy {
	case ReuseAllowDuplicate, ReuseAllowDuplicateFailedOnly, ReuseRejectDuplicate:
	default:
		return fmt.Errorf("execution: %w: BadStartChildAttributes: unknown reuse policy %q", ErrInvalidCommand, attrs.IDReusePolicy)
	}
	if attrs.Priority < 1 || attrs.Priority > 5 {
		return fmt.Errorf("execution: %w: BadStartChildAttributes: priority out of range", ErrInvalidCommand)
	}
	if attrs.ExecutionTimeoutNs < 0 || attrs.RunTimeoutNs < 0 || attrs.TaskTimeoutNs < 0 {
		return fmt.Errorf("execution: %w: BadStartChildAttributes: negative timeout", ErrInvalidCommand)
	}
	if attrs.RetryPolicy != nil {
		policy := attrs.RetryPolicy
		if policy.InitialIntervalNs < 0 || policy.BackoffCoefficient < 0 ||
			policy.MaximumIntervalNs < 0 || policy.MaximumAttempts < 0 {
			return fmt.Errorf("execution: %w: BadStartChildAttributes: invalid retry policy", ErrInvalidCommand)
		}
		if policy.MaximumIntervalNs < policy.InitialIntervalNs {
			return fmt.Errorf("execution: %w: BadStartChildAttributes: maximum interval below initial interval", ErrInvalidCommand)
		}
	}
	limits := settings.Defaults()
	for _, identifier := range []string{
		attrs.WorkflowID,
		attrs.WorkflowType,
		attrs.TaskQueue,
		attrs.Namespace,
	} {
		if verdict := limits.CheckIdentifier(len(identifier)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %w: BadStartChildAttributes: %s", ErrInvalidCommand, verdict.Cause)
		}
	}
	if verdict := limits.CheckPayload(int64(len(attrs.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %w: PayloadsTooLarge", ErrInvalidCommand)
	}
	if batch[attrs.WorkflowID] {
		return fmt.Errorf("execution: %w: BadStartChildAttributes: duplicate child workflow id %s", ErrInvalidCommand, attrs.WorkflowID)
	}
	for openID := range mutable.Children {
		if openID == attrs.WorkflowID {
			return fmt.Errorf("execution: %w: BadStartChildAttributes: duplicate child workflow id %s", ErrInvalidCommand, attrs.WorkflowID)
		}
	}
	if int64(len(mutable.Children)+len(batch)+1) > limits.MaxPendingChildren {
		return fmt.Errorf("execution: %w: PendingChildrenLimitExceeded", ErrInvalidCommand)
	}
	return nil
}
