package execution

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"
)

// Child state kinds in mutable state (section 7.7): one open
// child per initiating event; terminal children leave the map
// (the terminal ChildWorkflow* event is the durable record).
const (
	ChildStatusInitiated       = "initiated"
	ChildStatusStarted         = "started"
	ChildStatusCancelRequested = "cancel_requested"
)

// Parent close policies (section 7.7, Appendix B; DECISIONS §92/§93).
const (
	ParentCloseTerminate     = "terminate"
	ParentCloseRequestCancel = "request_cancel"
	ParentCloseAbandon       = "abandon"
)

// Outbox kinds (section 7.7; one delivery loop, one retry policy).
const (
	OutboxKindChildStart         = "child_start"
	OutboxKindParentNotification = "parent_notification"
)

// ChildState is one open child workflow in mutable state
// (section 7.7): the initiating event identity, the child
// execution once started, and the stored parent-close policy
// applied when the parent closes (own policy per level, §93).
type ChildState struct {
	WorkflowID        string `json:"workflow_id"`
	WorkflowType      string `json:"workflow_type"`
	TaskQueue         string `json:"task_queue"`
	Status            string `json:"status"`
	ParentClosePolicy string `json:"parent_close_policy"`
	RunID             string `json:"run_id,omitempty"`
	InitiatedEventID  int64  `json:"initiated_event_id"`
	StartedEventID    int64  `json:"started_event_id,omitzero"`
	CancelRequested   bool   `json:"cancel_requested,omitzero"`
}

// ChildAttributes is the StartChildWorkflow command payload
// (Appendix D.1) in JSON wire form: the completion Result data.
type ChildAttributes struct {
	Headers             map[string]string `json:"header,omitempty"`
	RetryPolicy         *RetryPolicyState `json:"retry_policy"`
	Annotations         map[string]string `json:"annotations,omitempty"`
	IndexedAttributes   map[string]string `json:"indexed_attributes,omitempty"`
	ParentClosePolicy   string            `json:"parent_close_policy"`
	IDReusePolicy       string            `json:"id_reuse_policy"`
	WorkflowType        string            `json:"workflow_type"`
	TaskQueue           string            `json:"task_queue"`
	Namespace           string            `json:"namespace"`
	CronSchedule        string            `json:"cron_schedule"`
	WorkflowID          string            `json:"workflow_id"`
	Input               jsontext.Value    `json:"input"`
	Control             jsontext.Value    `json:"control"`
	ExecutionTimeoutNs  int64             `json:"execution_timeout_ns"`
	RunTimeoutNs        int64             `json:"run_timeout_ns"`
	TaskTimeoutNs       int64             `json:"task_timeout_ns"`
	Priority            int16             `json:"priority"`
	WaitForCancellation bool              `json:"wait_for_cancellation"`
	InheritBuild        bool              `json:"inherit_build"`
}

// ChildAttributes decodes one StartChildWorkflow command's
// attributes from its Result payload (method on Command so the
// decode rule lives with the command type, section 18.2).
func (c *Command) ChildAttributes() (ChildAttributes, error) {
	var attrs ChildAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty StartChildWorkflow attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// ChildCancelAttributes is the RequestCancelChildWorkflow
// command payload in JSON wire form (section 7.7 cancellation
// boolean: wait records the wait-for-cancellation option).
type ChildCancelAttributes struct {
	WorkflowID string `json:"workflow_id"`
	RunID      string `json:"run_id"`
}

// ChildCancelAttributes decodes one RequestCancelChildWorkflow
// command's attributes from its Result payload.
func (c *Command) ChildCancelAttributes() (ChildCancelAttributes, error) {
	var attrs ChildCancelAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty RequestCancelChildWorkflow attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	if attrs.WorkflowID == "" {
		return attrs, fmt.Errorf("execution: %w: BadRequestCancelChildAttributes: workflow_id is required", ErrInvalidCommand)
	}
	return attrs, nil
}

// MaterializeRetryPolicy applies the documented Appendix B
// defaults to a present policy (1s initial, coeff 2.0, max
// 100x initial); zero fields mean unset at the wire boundary.
func MaterializeRetryPolicy(policy *RetryPolicyState) *RetryPolicyState {
	if policy == nil {
		return nil
	}
	policy.InitialIntervalNs = cmp.Or(policy.InitialIntervalNs, int64(time.Second))
	policy.BackoffCoefficient = cmp.Or(policy.BackoffCoefficient, DefaultBackoffCoefficient)
	policy.MaximumIntervalNs = cmp.Or(policy.MaximumIntervalNs, MaxIntervalMultiple*policy.InitialIntervalNs)
	return policy
}

// Normalize applies the section 7.7 defaults in place:
// parent-close terminate, reuse allow_duplicate, priority 3,
// task timeout 10s (zero means unset at the wire boundary).
func (a *ChildAttributes) Normalize() {
	a.RetryPolicy = MaterializeRetryPolicy(a.RetryPolicy)
	if a.ParentClosePolicy == "" {
		a.ParentClosePolicy = ParentCloseTerminate
	}
	if a.IDReusePolicy == "" {
		a.IDReusePolicy = ReuseAllowDuplicate
	}
	if a.Priority == 0 {
		a.Priority = DefaultTaskPriority
	}
	if a.TaskTimeoutNs == 0 {
		a.TaskTimeoutNs = DefaultWorkflowTaskTimeoutS * NanosecondsPerSecond
	}
}

// TimeoutSeconds derives execution/run/task seconds from the
// nanosecond wire fields (section 7.7) so the child row stores
// integer seconds like any start.
func (a *ChildAttributes) TimeoutSeconds() (execSeconds, runSeconds, taskSeconds int64) {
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
