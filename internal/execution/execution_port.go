package execution

import (
	"context"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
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

	KindWorkflow = "workflow"
	KindActivity = "activity"
	KindBridge   = "bridge"
)

// Event types (Appendix C; produced/consumed by name here and in
// the wire handlers — one spelling per type).
const (
	EventExecutionStarted           = "ExecutionStarted"
	EventWorkflowTaskScheduled      = "WorkflowTaskScheduled"
	EventWorkflowTaskStarted        = "WorkflowTaskStarted"
	EventWorkflowTaskCompleted      = "WorkflowTaskCompleted"
	EventWorkflowTaskFailed         = "WorkflowTaskFailed"
	EventWorkflowTaskTimedOut       = "WorkflowTaskTimedOut"
	EventWorkflowExecutionCompleted = "WorkflowExecutionCompleted"
	EventWorkflowExecutionFailed    = "WorkflowExecutionFailed"
	EventWorkflowExecutionCanceled  = "WorkflowExecutionCanceled"
	EventExecutionTimedOut          = "ExecutionTimedOut"
	EventExecutionTerminated        = "ExecutionTerminated"
	EventSignaled                   = "Signaled"
	EventActivityScheduled          = "ActivityScheduled"
	EventActivityStarted            = "ActivityStarted"
	EventActivityCompleted          = "ActivityCompleted"
	EventActivityFailed             = "ActivityFailed"
	EventActivityTimedOut           = "ActivityTimedOut"
	EventActivityCancelRequested    = "ActivityCancelRequested"
	EventActivityCanceled           = "ActivityCanceled"
	EventTimerStarted               = "TimerStarted"
	EventTimerFired                 = "TimerFired"
	EventTimerCanceled              = "TimerCanceled"
	EventUpdateAccepted             = "UpdateAccepted"
	EventUpdateCompleted            = "UpdateCompleted"
	EventUpdateAdmitted             = "UpdateAdmitted"
	EventAnnotationsModified        = "AnnotationsModified"
	EventIndexedAttributesUpserted  = "IndexedAttributesUpserted"
	EventMarkerRecorded             = "MarkerRecorded"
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
)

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

// TxClock is the transaction-timestamp surface (section 18.6):
// the one instant every stamp and expiry derivation in this
// transaction uses.
type TxClock interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
}

// CurrentPointerStore is the current-execution pointer surface:
// claim, lock, resolve, and repoint the current row per workflow ID.
type CurrentPointerStore interface {
	// NamespaceID resolves a namespace name to its UUIDv7 id.
	NamespaceID(ctx context.Context, name string) (uuid.UUID, error)
	// ClaimCurrent inserts the current pointer if absent, serializing
	// concurrent starts per workflow ID before the lock.
	ClaimCurrent(ctx context.Context, in *Current) error
	// LockCurrent locks the current-execution row for update.
	LockCurrent(ctx context.Context, in CurrentKey) (Current, error)
	// CurrentRun resolves the current run ID for one workflow ID.
	CurrentRun(ctx context.Context, in CurrentKey) (Current, error)
	// UpsertCurrent points current_executions at the given run.
	UpsertCurrent(ctx context.Context, in *Current) error
}

// ExecutionRowStore is the execution-row surface: lock, read,
// insert, and CAS-update one execution row.
type ExecutionRowStore interface {
	// LockExecution locks one execution row for update.
	LockExecution(ctx context.Context, in Key) (Execution, error)
	// LockClosedExecutions locks retained closed executions, newest first.
	LockClosedExecutions(ctx context.Context, in WorkflowKey) ([]Execution, error)
	// ExecutionByRequestID returns the execution a transport request_id started.
	ExecutionByRequestID(ctx context.Context, in RequestIDKey) (Execution, error)
	// ExecutionSnapshot reads one execution row without locking.
	ExecutionSnapshot(ctx context.Context, in Key) (Execution, error)
	// InsertExecution inserts one execution row.
	InsertExecution(ctx context.Context, in *Execution) error
	// UpdateExecution applies one CAS execution-state update.
	UpdateExecution(ctx context.Context, in *Write) error
}

// CatalogStore is the visibility-catalog surface: lock, insert,
// update, and attribute-definition reads.
type CatalogStore interface {
	// LockCatalog locks one catalog row for update.
	LockCatalog(ctx context.Context, in CatalogKey) (Catalog, error)
	// InsertCatalog inserts one catalog row.
	InsertCatalog(ctx context.Context, in *Catalog) error
	// UpdateCatalog updates one catalog row.
	UpdateCatalog(ctx context.Context, in *Catalog) error
	// ListIndexedAttributeDefs lists one namespace's
	// registered typed attributes (W14 validation).
	ListIndexedAttributeDefs(ctx context.Context, in CatalogKey) ([]IndexedAttributeDef, error)
}

// WorkflowQueueStore is the workflow-task queue surface: claim,
// insert, and delete workflow queue rows.
type WorkflowQueueStore interface {
	// ClaimWorkflowTask claims one due workflow queue row lock-first
	// (FOR UPDATE SKIP LOCKED) inside the caller's transaction.
	ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error)
	// DeleteQueueTask deletes one queue row by id (claim cleanup).
	DeleteQueueTask(ctx context.Context, id int64) error
	// InsertQueueTask inserts one queue task.
	InsertQueueTask(ctx context.Context, in *QueueTask) error
	// DeleteQueueTasksForRun deletes pending queue tasks for one run.
	DeleteQueueTasksForRun(ctx context.Context, in Key) error
	// DeleteQueueTaskByScheduled deletes one scheduled workflow task
	// row (fail/timeout reschedule replaces it).
	DeleteQueueTaskByScheduled(ctx context.Context, in Key, ScheduledEventID int64) error
}

// ActivityQueueStore is the activity-task queue surface: claim,
// lease, insert, and delete activity queue rows.
type ActivityQueueStore interface {
	// ClaimActivityTask claims one due activity queue row lock-first
	// (FOR UPDATE SKIP LOCKED) inside the caller's transaction.
	ClaimActivityTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error)
	// LeaseActivityTask renews one claimed activity row's due
	// time and attempt inside the caller's transaction.
	LeaseActivityTask(ctx context.Context, id int64, attempt int32, visibleAt time.Time) error
	// DeleteActivityQueueTaskByScheduled deletes one activity queue
	// row by scheduled event (terminal/retry replaces the lease row).
	DeleteActivityQueueTaskByScheduled(ctx context.Context, in Key, ScheduledEventID int64) error
}

// QueueObserver records task-queue poller liveness and stats events
// (Q02 rates, §7.15) and reads backlog/rate aggregates.
type QueueObserver interface {
	// RecordPoller upserts one poller's liveness stamps (Q02).
	RecordPoller(ctx context.Context, in *PollerKey) error
	// RecordQueueEvent appends one add/dispatch/delete queue-stats
	// event inside the caller's transaction (Q02 rates).
	RecordQueueEvent(ctx context.Context, in *QueueEvent) error
	// ListPollers returns pollers live at now (5-minute expiry, Q02).
	ListPollers(ctx context.Context, in *PollerKey) ([]PollerRow, error)
	// BacklogStats returns the pending count and oldest visible_at.
	BacklogStats(ctx context.Context, in QueueStatsKey) (int64, time.Time, error)
	// RateCounts returns 30-second window event counts (Q02).
	RateCounts(ctx context.Context, in QueueStatsKey) (map[string]int64, error)
}

// TimerStore is the timer-task surface: insert, claim due, and
// delete user/activity timers.
type TimerStore interface {
	// InsertTimer inserts one timer task.
	InsertTimer(ctx context.Context, in *Timer) error
	// ClaimDueTimer claims one due timer row lock-first
	// inside the caller's transaction (activity timeouts and
	// user timers; widened per milestone).
	ClaimDueTimer(ctx context.Context, now time.Time) (TimerRow, error)
	// NextTimerWait returns the DB-computed wait until the
	// nearest pending claimed-kind timer.
	NextTimerWait(ctx context.Context) (time.Duration, error)
	// DeleteTimerTask deletes one timer row by id.
	DeleteTimerTask(ctx context.Context, id int64) error
	// DeleteTimerByScheduledKind deletes pending timers of
	// one kind for one scheduled event (user-timer cancel).
	DeleteTimerByScheduledKind(ctx context.Context, in Key, ScheduledEventID int64, kind string) error
	// DeleteActivityTimers deletes all pending activity timers
	// for one scheduled activity.
	DeleteActivityTimers(ctx context.Context, in Key, ScheduledEventID int64) error
	// DeleteActivityTimerByKind deletes pending timers of one
	// kind for one scheduled activity.
	DeleteActivityTimerByKind(ctx context.Context, in Key, ScheduledEventID int64, kind string) error
	// DeleteTimersForRun deletes timer tasks for one run.
	DeleteTimersForRun(ctx context.Context, in Key) error
}

// HistoryStore is the dense-history append/read surface (I1) plus
// the in-transaction task wakeup signal.
type HistoryStore interface {
	// NotifyTasks issues the in-transaction chronos_tasks wakeup.
	NotifyTasks(ctx context.Context, payload string) error
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []persistence.Event) error
	// HistoryEvents reads dense history events from fromEventID (I1).
	HistoryEvents(ctx context.Context, in HistoryQuery) ([]persistence.Event, error)
}

// Transaction is the concrete transaction-bound bundle handed to
// transition functions (section 18a.3): one named field per
// single-responsibility port above (section 18.2), so every call
// site names the store it touches. The persistence adapter
// supplies it bound to the open transaction, delegating 1:1 to
// per-domain repositories (section 18a.6). Every method runs
// inside that one transaction.
type Transaction struct {
	Clock         TxClock
	Current       CurrentPointerStore
	Rows          ExecutionRowStore
	Catalog       CatalogStore
	WorkflowTasks WorkflowQueueStore
	ActivityTasks ActivityQueueStore
	Observer      QueueObserver
	Timers        TimerStore
	History       HistoryStore
}

// WorkflowKey identifies one workflow ID inside a namespace.
type WorkflowKey struct {
	WorkflowID  string
	NamespaceID uuid.UUID
}

// Key identifies one execution row.
type Key struct {
	WorkflowID  string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// CurrentKey identifies the current-execution pointer row.
type CurrentKey struct {
	WorkflowID  string
	NamespaceID uuid.UUID
}

// RequestIDKey identifies a transport-level start retry.
type RequestIDKey struct {
	WorkflowID  string
	RequestID   string
	NamespaceID uuid.UUID
}

// IndexedAttributeDef is one registered typed attribute
// (section 7.11; CRUD lands M7.2).
type IndexedAttributeDef struct {
	Name string
	Type string
}

// CatalogKey identifies one catalog row.
type CatalogKey struct {
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// PollerKey identifies one task-queue poller liveness row (Q02).
type PollerKey struct {
	At          time.Time
	Queue       string
	Kind        string
	Identity    string
	NamespaceID uuid.UUID
}

// QueueEvent is one task-queue stats event (Q02 rates).
type QueueEvent struct {
	At          time.Time
	Queue       string
	Kind        string
	Event       string
	NamespaceID uuid.UUID
}

// PollerRow is one live poller row (Q02).
type PollerRow struct {
	LastPollAt   time.Time
	LastAccessAt time.Time
	Identity     string
}

// QueueStatsKey identifies one task queue for stats reads (Q02).
type QueueStatsKey struct {
	At          time.Time
	Queue       string
	Kind        string
	NamespaceID uuid.UUID
}

// HistoryQuery selects a dense history page (I1).
type HistoryQuery struct {
	WorkflowID  string
	FromEventID int64
	Limit       int32
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Current is the current-execution pointer for one workflow ID.
type Current struct {
	WorkflowID  string
	State       string
	Status      string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Execution is the execution state carried across the port.
type Execution struct {
	StartTime           time.Time
	StartDelayS         *int32
	ActivityID          *string
	ResetFromRunID      *uuid.UUID
	AffinityQueue       *string
	ReleaseName         *string
	Behavior            *string
	PinnedBuild         *string
	RolledFromRunID     *uuid.UUID
	CloseTime           *time.Time
	ActivityType        *string
	AffinityWorker      *string
	ExecutionTimeoutS   *int32
	RunTimeoutS         *int32
	WorkflowType        string
	WorkflowID          string
	Status              string
	State               string
	TaskQueue           string
	Kind                string
	SessionBinding      []byte
	RetryPolicy         []byte
	Annotations         []byte
	IndexedAttributes   []byte
	UserMetadata        []byte
	Parent              []byte
	ClosedByPrincipal   []byte
	SpeculativeTask     []byte
	BuildOverride       []byte
	LastWorkerPrincipal []byte
	StartedByPrincipal  []byte
	MutableState        []byte
	PauseInfo           []byte
	VirtualTime         []byte
	HistoryBytes        int64
	NextEventID         int64
	HistoryLength       int64
	Version             int64
	DBVersion           int64
	TaskTimeoutS        int32
	Attempt             int32
	PriorityKey         int16
	NamespaceID         uuid.UUID
	FirstRunID          uuid.UUID
	RunID               uuid.UUID
	Paused              bool
}

// Write is one CAS execution-state update.
type Write struct {
	Row               *Execution
	ExpectedDBVersion int64
}

// Catalog is the catalog projection carried across the port.
type Catalog struct {
	StartTime            time.Time
	RootRunID            *string
	ExecutionTime        *time.Time
	VersioningBehavior   *string
	Build                *string
	ActivityID           *string
	ActivityType         *string
	BatchNamespace       *string
	ReleaseName          *string
	RootWorkflowID       *string
	ParentRunID          *string
	BatchUser            *string
	CloseTime            *time.Time
	HistoryLength        *int64
	HistorySizeBytes     *int64
	StateTransitionCount *int64
	ParentWorkflowID     *string
	Status               string
	WorkflowType         string
	TaskQueue            string
	WorkflowID           string
	Kind                 string
	IndexedAttributes    []byte
	Principal            []byte
	UsedBuilds           []string
	Annotations          []byte
	ExternalPayloadSize  int64
	ExternalPayloadCount int32
	NamespaceID          uuid.UUID
	RunID                uuid.UUID
	Paused               bool
}

// QueueTask is one queue task inserted inside a transaction.
type QueueTask struct {
	VisibleAt        time.Time
	ExpiresAt        *time.Time
	Build            *string
	FairnessKey      *string
	ConcurrencyKey   *string
	Queue            string
	Kind             string
	WorkflowID       string
	Vtime            float64
	ScheduledEventID int64
	Attempt          int32
	FairnessWeight   float32
	Priority         int16
	NamespaceID      uuid.UUID
	RunID            uuid.UUID
}

// TimerRow is one claimed timer task row (processor input).
type TimerRow struct {
	FireAt      time.Time
	EventID     *int64
	Attempt     *int32
	WorkflowID  string
	Kind        string
	Payload     []byte
	ID          int64
	Version     int64
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Timer is one timer task inserted inside a transaction.
type Timer struct {
	FireAt      time.Time
	EventID     *int64
	Attempt     *int32
	WorkflowID  string
	Kind        string
	Payload     []byte
	Version     int64
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Description is the describe summary (history length + next id).
type Description struct {
	State         string
	Status        string
	HistoryLength int64
	NextEventID   int64
}
