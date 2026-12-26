package execution

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
)

// NotifyParentOnComplete queues this run's parent
// notification after a workflow-task completion closed it
// (section 7.7): the terminal outcome (result/failure bytes
// from the closing command) rides the outbox row so the
// parent's ChildWorkflow* event carries it. At most one
// terminal command closes a run; its payload wins.
func (s *Service) NotifyParentOnComplete(ctx context.Context, txn *Transaction, row *Execution, closeStatus string, commands []Command) error {
	parent := ParseParentRef(row.Parent)
	if parent == nil {
		return nil
	}
	eventType := ChildTerminalEvent(closeStatus)
	if eventType == "" {
		return nil
	}
	var result, failure jsontext.Value
	for _, command := range commands {
		switch command.Kind {
		case CommandCompleteWorkflow:
			result = command.Result
		case CommandFailWorkflow:
			failure = command.Failure
		case CommandCancelWorkflow:
			failure = []byte(`{"type":"CanceledError","message":"workflow canceled"}`)
		}
	}
	if err := s.QueueParentNotification(ctx, txn, row, parent, eventType, result, failure); err != nil {
		return fmt.Errorf("execution: notify parent on complete: %w", err)
	}
	return nil
}
