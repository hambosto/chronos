package execution

import (
	"context"
	"encoding/json/v2"
	"fmt"
)

// ApplyExecutionTimeout closes the chain on a fired
// execution/run timeout row (Appendix B; DECISIONS section
// 70(4)): ExecutionTimedOut with timeout_type recorded,
// catalog/current closed as timed_out, pending tasks and
// timers deleted — all in the processor's transaction. The
// caller holds the execution lock, the row is still running,
// and the timer row is already consumed. New-run creation on
// retry is M6.5 scope; new_run_id stays null until then.
func (s *Service) ApplyExecutionTimeout(ctx context.Context, txn *Transaction, row *Execution, kind string) error {
	timeoutType := TimeoutTypeExecution
	if kind == TimerRunTimeout {
		timeoutType = TimeoutTypeRun
	}
	data, err := json.Marshal(map[string]any{
		"timeout_type": timeoutType,
		RetryStateKey:  RetryStateTimeout,
		NewRunIDKey:    nil,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: execution timed out data: %w", err)
	}
	return s.Terminate(ctx, txn, &TerminateRequest{
		Execution: *row,
		Status:    StatusTimedOut,
		EventType: EventExecutionTimedOut,
		EventData: data,
	})
}
