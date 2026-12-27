package execution

import (
	"context"
	"uuid"
)

// Execution states/statuses (section 6 CHECK enums; one spelling
// per value, owned here — never scatter raw literals).
const (
	StateRunning = "running"
	StateClosed  = "closed"

	StatusRunning    = "running"
	StatusCompleted  = "completed"
	StatusFailed     = "failed"
	StatusCanceled   = "canceled"
	StatusTerminated = "terminated"
	StatusTimedOut   = "timed_out"
	StatusRolledOver = "rolled_over"

	KindWorkflow = "workflow"
	KindActivity = "activity"
	KindBridge   = "bridge"
)

// ServerErrorFailureType is the retry-classification type for
// recorded server failures (oversize conversions, A04).
const ServerErrorFailureType = "ServerError"

// ChangeVersionsAttribute is the SDK-maintained reserved
// catalog attribute (upstream TemporalChangeVersion).
const ChangeVersionsAttribute = "ChangeVersions"

// Event types (Appendix C; produced/consumed by name here and in
// the wire handlers — one spelling per type).
const (
	EventExecutionStarted            = "ExecutionStarted"
	EventWorkflowTaskScheduled       = "WorkflowTaskScheduled"
	EventWorkflowTaskStarted         = "WorkflowTaskStarted"
	EventWorkflowTaskCompleted       = "WorkflowTaskCompleted"
	EventWorkflowTaskFailed          = "WorkflowTaskFailed"
	EventWorkflowTaskTimedOut        = "WorkflowTaskTimedOut"
	EventExecutionCompleted          = "ExecutionCompleted"
	EventExecutionFailed             = "ExecutionFailed"
	EventExecutionCanceled           = "ExecutionCanceled"
	EventExecutionTimedOut           = "ExecutionTimedOut"
	EventExecutionTerminated         = "ExecutionTerminated"
	EventExecutionSignaled           = "ExecutionSignaled"
	EventActivityScheduled           = "ActivityScheduled"
	EventActivityStarted             = "ActivityStarted"
	EventActivityCompleted           = "ActivityCompleted"
	EventActivityFailed              = "ActivityFailed"
	EventActivityTimedOut            = "ActivityTimedOut"
	EventActivityCancelRequested     = "ActivityCancelRequested"
	EventActivityCanceled            = "ActivityCanceled"
	EventTimerStarted                = "TimerStarted"
	EventTimerFired                  = "TimerFired"
	EventTimerCanceled               = "TimerCanceled"
	EventUpdateAccepted              = "UpdateAccepted"
	EventUpdateCompleted             = "UpdateCompleted"
	EventUpdateAdmitted              = "UpdateAdmitted"
	EventAnnotationsModified         = "AnnotationsModified"
	EventIndexedAttributesUpserted   = "IndexedAttributesUpserted"
	EventMarkerRecorded              = "MarkerRecorded"
	EventChildWorkflowStartInitiated = "ChildWorkflowStartInitiated"
	EventChildWorkflowStartFailed    = "ChildWorkflowStartFailed"
	EventChildWorkflowStarted        = "ChildWorkflowStarted"
	EventChildWorkflowCompleted      = "ChildWorkflowCompleted"
	EventChildWorkflowFailed         = "ChildWorkflowFailed"
	EventChildWorkflowCanceled       = "ChildWorkflowCanceled"
	EventChildWorkflowTimedOut       = "ChildWorkflowTimedOut"
	EventChildWorkflowTerminated     = "ChildWorkflowTerminated"
	EventExecutionCancelRequested    = "ExecutionCancelRequested"
	EventExternalSignalInitiated     = "ExternalSignalInitiated"
	EventExternalSignalFailed        = "ExternalSignalFailed"
	EventExternalSignaled            = "ExternalSignaled"
	EventExternalCancelInitiated     = "ExternalCancelInitiated"
	EventExternalCancelFailed        = "ExternalCancelFailed"
	EventExternalCancelRequested     = "ExternalCancelRequested"
	EventExecutionRolledOver         = "ExecutionRolledOver"
)

// Activity statuses in mutable state (section 7.4): scheduled
// (queued for the current attempt) or running (dispatched).
const (
	ActivityStatusScheduled = "scheduled"
	ActivityStatusRunning   = "running"
)

// Activity timeout kinds (Appendix B TimeoutError kinds, wire
// spelling in failure payloads).
const (
	TimeoutKindScheduleToStart = "SCHEDULE_TO_START"
	TimeoutKindStartToClose    = "START_TO_CLOSE"
	TimeoutKindScheduleToClose = "SCHEDULE_TO_CLOSE"
	TimeoutKindHeartbeat       = "HEARTBEAT"
	TimeoutKindUnspecified     = "TIMEOUT_UNSPECIFIED"
)

// Activity timer kinds (timer_tasks rows for section 7.4
// timeouts; the activity_% prefix is the processor's claim).
const (
	TimerActivityScheduleToStart = "activity_schedule_to_start"
	TimerActivityStartToClose    = "activity_start_to_close"
	TimerActivityScheduleToClose = "activity_schedule_to_close"
	TimerActivityHeartbeat       = "activity_heartbeat"
)

// TimerUser is the timer_tasks kind for durable user timers
// (section 7.5 StartTimer rows; linked by TimerStarted event).
const TimerUser = "user_timer"

// Workflow timeout timer kinds (timer_tasks rows armed at
// start, Appendix B) and their ExecutionTimedOut timeout_type
// spellings (DECISIONS section 70(4)).
const (
	TimerExecutionTimeout = "execution_timeout"
	TimerRunTimeout       = "run_timeout"

	// TimerWorkflowTaskTimeout is the server-side workflow-task
	// start-to-close timer row armed at claim (upstream
	// WorkflowTaskTimeoutTask, task_generator.go:556-573): fires
	// WorkflowTaskTimedOut{START_TO_CLOSE} + reschedule when the
	// claimed worker never completes. Deleted on complete/fail.
	TimerWorkflowTaskTimeout = "workflow_task_timeout"

	TimeoutTypeExecution = "EXECUTION"
	TimeoutTypeRun       = "RUN"
)

// Activity retry states (Appendix B; recorded on terminal events).
const (
	RetryStateInProgress          = "in_progress"
	RetryStateNonRetryableFailure = "non_retryable_failure"
	RetryStateTimeout             = "timeout"
	RetryStateMaximumAttempts     = "maximum_attempts_reached"
	RetryStatePolicyNotSet        = "retry_policy_not_set"
	RetryStateInternalServerError = "internal_server_error"
	RetryStateCancelRequested     = "cancel_requested"
)

// Dense seed event IDs for a fresh execution history.
const (
	StartedEventID   = 1
	ScheduledEventID = 2
	NextEventID      = 3
	InitialDBVersion = 1
	// ScheduledHistoryLength counts started+scheduled seed events.
	ScheduledHistoryLength = 2
)

// Task priority scale (section 7.15): higher runs first; internal
// requeues invert around maxPriority.
const (
	DefaultTaskPriority = 3
	MaxTaskPriority     = 6
)

// MaxFailedAttempts bounds query buffering after repeated failures.
const MaxFailedAttempts = 3

// EmptyEventBytes is the byte length of the "{}" scheduled event.
const EmptyEventBytes = 2

// Workflow-task timeout bounds in seconds (section 7.2).
const (
	DefaultWorkflowTaskTimeoutS = 10
	MaxWorkflowTaskTimeoutS     = 120
)

// HistoryPageSize bounds one fold page read (section 7.15).
const HistoryPageSize = 1000

// RateWindowSeconds is the queue-rate measurement window (30s).
const RateWindowSeconds = 30

// History attribute JSON keys (Appendix D.1 payload shapes).
const (
	ScheduledEventIDKey             = "scheduled_event_id"
	StartedEventIDKey               = "started_event_id"
	WorkflowTaskCompletedEventIDKey = "workflow_task_completed_event_id"
	ResultKey                       = "result"
	FailureKey                      = "failure"
	RetryStateKey                   = "retry_state"
	IdentityKey                     = "identity"
	AttemptKey                      = "attempt"
	LastFailureKey                  = "last_failure"
	TimerIDKey                      = "timer_id"
	NewRunIDKey                     = "new_run_id"
	CauseKey                        = "cause"
	ReasonKey                       = "reason"
	DetailsKey                      = "details"
	LatestCancelRequestedIDKey      = "latest_cancel_requested_event_id"
)

// NanosecondsPerSecond converts nanosecond wire durations to
// the integer-second columns starts store (Appendix B).
const NanosecondsPerSecond = 1_000_000_000

// Queue event kinds recorded in queue_events (section 7.15).
const (
	QueueEventAdd      = "add"
	QueueEventDispatch = "dispatch"
)

// Command kinds in a completion batch (Appendix D.1).
const (
	CommandScheduleActivity        = "ScheduleActivity"
	CommandRequestCancelActivity   = "RequestCancelActivity"
	CommandStartTimer              = "StartTimer"
	CommandCancelTimer             = "CancelTimer"
	CommandCompleteWorkflow        = "CompleteWorkflow"
	CommandFailWorkflow            = "FailWorkflow"
	CommandCancelWorkflow          = "CancelWorkflow"
	CommandModifyAnnotations       = "ModifyAnnotations"
	CommandUpsertIndexedAttributes = "UpsertIndexedAttributes"
	CommandRecordMarker            = "RecordMarker"
	CommandUpdateResponse          = "UpdateResponse"
	CommandStartChildWorkflow      = "StartChildWorkflow"
	CommandRequestCancelChild      = "RequestCancelChildWorkflow"
	CommandSignalExternal          = "SignalExternal"
	CommandRequestCancelExternal   = "RequestCancelExternal"
	CommandRollover                = "Rollover"
)

// UnhandledCommandCause marks a workflow-task failure cause (section 7.2.6).
const UnhandledCommandCause = "UnhandledCommand"

// Persistence is the execution slice's one-method transaction port
// (section 18.2: consumer-declared, narrow). The composition root
// wires it over the repository bundle; execution imports no driver,
// query, or repository types (section 17.2).
type Persistence interface {
	// Transact runs fn inside one transaction whose timestamp the
	// transaction itself stamps (section 18.6, DECISIONS section 62).
	Transact(ctx context.Context, fn func(context.Context, Transaction) error) error
}

// Description is the describe summary (identity + status).
type Description struct {
	WorkflowID          string
	WorkflowType        string
	State               string
	Status              string
	RunID               uuid.UUID
	FirstExecutionRunID uuid.UUID
	HistoryLength       int64
	NextEventID         int64
}
