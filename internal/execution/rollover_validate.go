package execution

import (
	"context"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/settings"
)

// ValidateRollover checks one normalized Rollover command
// (section 7.9, Appendix D.1/D.2): initiator values, payload
// and identifier limits, timeout sanity, retry policy shape,
// and indexed-attribute registration (validated by the
// caller against the namespace definitions).
func (s *Service) ValidateRollover(attrs *RolloverAttributes) error {
	switch attrs.Initiator {
	case RolloverInitiatorWorkflow, RolloverInitiatorRetry, "cron":
	default:
		return fmt.Errorf("execution: %w: BadRolloverAttributes: unknown initiator %q", ErrInvalidCommand, attrs.Initiator)
	}
	if attrs.BackoffStartIntervalNs < 0 || attrs.ExecutionTimeoutNs < 0 ||
		attrs.RunTimeoutNs < 0 || attrs.TaskTimeoutNs < 0 {
		return fmt.Errorf("execution: %w: BadRolloverAttributes: negative duration", ErrInvalidCommand)
	}
	if attrs.TaskTimeoutNs > MaxWorkflowTaskTimeoutS*NanosecondsPerSecond {
		return fmt.Errorf("execution: %w: BadRolloverAttributes: task timeout exceeds 120 seconds", ErrInvalidCommand)
	}
	if attrs.RetryPolicy != nil {
		policy := attrs.RetryPolicy
		if policy.InitialIntervalNs < 0 || policy.BackoffCoefficient < 0 ||
			policy.MaximumIntervalNs < 0 || policy.MaximumAttempts < 0 {
			return fmt.Errorf("execution: %w: BadRolloverAttributes: invalid retry policy", ErrInvalidCommand)
		}
		if policy.MaximumIntervalNs < policy.InitialIntervalNs {
			return fmt.Errorf("execution: %w: BadRolloverAttributes: maximum interval below initial interval", ErrInvalidCommand)
		}
	}
	limits := settings.Defaults()
	for _, id := range []string{
		attrs.WorkflowType,
		attrs.TaskQueue,
	} {
		if verdict := limits.CheckIdentifier(len(id)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %w: BadRolloverAttributes: %s", ErrInvalidCommand, verdict.Cause)
		}
	}
	if verdict := limits.CheckPayload(int64(len(attrs.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %w: PayloadsTooLarge", ErrInvalidCommand)
	}
	return nil
}

// ValidateRolloverIndexed checks rollover indexed attributes
// against the namespace's registered definitions (section
// 7.9/D.1: every indexed attribute must be registered).
func (s *Service) ValidateRolloverIndexed(ctx context.Context, txn *Transaction, namespaceID uuid.UUID, attrs *RolloverAttributes) error {
	if len(attrs.IndexedAttributes) == 0 {
		return nil
	}
	upserts := make(map[string]any, len(attrs.IndexedAttributes))
	for key, value := range attrs.IndexedAttributes {
		upserts[key] = value
	}
	return s.ValidateIndexedUpsert(ctx, txn.Catalog, namespaceID, upserts)
}
