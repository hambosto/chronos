package execution

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// Rollover initiators (Appendix C ExecutionRolledOver):
// workflow-issued rollovers are `workflow`; `retry` is
// reserved for the Rollover command path (server retry never
// emits ExecutionRolledOver — DECISIONS §93(1)).
const (
	RolloverInitiatorWorkflow = "workflow"
	RolloverInitiatorRetry    = "retry"
)

// HistoryErrorRetryState is the retry_state recorded when the
// history-error checkpoint closes a run (§92(3)).
const HistoryErrorRetryState = "history_error"

// AbortedByRolloverDetails is the aborted-state details value
// for pending work closed by a rollover (§93(6)).
const AbortedByRolloverDetails = "aborted_by_rollover"

// RolloverAttributes is the Rollover command payload
// (Appendix D.1) in JSON wire form.
type RolloverAttributes struct {
	Headers                map[string]string `json:"header,omitempty"`
	RetryPolicy            *RetryPolicyState `json:"retry_policy"`
	Annotations            map[string]string `json:"annotations,omitempty"`
	IndexedAttributes      map[string]string `json:"indexed_attributes,omitempty"`
	WorkflowType           string            `json:"workflow_type"`
	TaskQueue              string            `json:"task_queue"`
	Initiator              string            `json:"initiator"`
	Input                  jsontext.Value    `json:"input"`
	Failure                jsontext.Value    `json:"failure"`
	LastCompletionResult   jsontext.Value    `json:"last_completion_result"`
	BackoffStartIntervalNs int64             `json:"backoff_start_interval_ns"`
	ExecutionTimeoutNs     int64             `json:"execution_timeout_ns"`
	RunTimeoutNs           int64             `json:"run_timeout_ns"`
	TaskTimeoutNs          int64             `json:"task_timeout_ns"`
	InheritBuild           bool              `json:"inherit_build"`
}

// RolloverAttributes decodes one Rollover command's
// attributes from its Result payload (method on Command so
// the decode rule lives with the command type, section 18.2).
func (c *Command) RolloverAttributes() (RolloverAttributes, error) {
	var attrs RolloverAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty Rollover attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// Normalize applies the rollover defaults in place: workflow
// type/task queue inherit from the closing run, initiator
// defaults to workflow, task timeout 10s. A present retry
// policy takes the documented defaults (Appendix B).
func (a *RolloverAttributes) Normalize() {
	if a.Initiator == "" {
		a.Initiator = RolloverInitiatorWorkflow
	}
	if a.TaskTimeoutNs == 0 {
		a.TaskTimeoutNs = DefaultWorkflowTaskTimeoutS * NanosecondsPerSecond
	}
	a.RetryPolicy = MaterializeRetryPolicy(a.RetryPolicy)
}

// TimeoutSeconds derives execution/run/task seconds from the
// nanosecond wire fields (Appendix B).
func (a *RolloverAttributes) TimeoutSeconds() (execSeconds, runSeconds, taskSeconds int64) {
	execSeconds = a.ExecutionTimeoutNs / NanosecondsPerSecond
	runSeconds = a.RunTimeoutNs / NanosecondsPerSecond
	if runSeconds == 0 && execSeconds > 0 {
		runSeconds = execSeconds
	}
	taskSeconds = a.TaskTimeoutNs / NanosecondsPerSecond
	if taskSeconds == 0 {
		taskSeconds = DefaultWorkflowTaskTimeoutS
	}
	return execSeconds, runSeconds, taskSeconds
}
