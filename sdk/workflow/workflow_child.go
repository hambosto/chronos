package workflow

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"time"
)

// ErrChildWorkflowTypeRequired reports a child reference with
// no resolvable type name (empty string or non-function value).
var ErrChildWorkflowTypeRequired = errors.New("workflow: child workflow type is required")

// ErrChildWorkflowIDRequired reports child options without a
// workflow ID (required field, section 9.2).
var ErrChildWorkflowIDRequired = errors.New("workflow: child workflow id is required")

// ChildWorkflowFailedSummary is the default child failure
// message when history carries none (Appendix B).
const ChildWorkflowFailedSummary = "child workflow failed"

// Parent close policies (section 7.7): applied synchronously
// when the parent closes (DECISIONS §92/§93).
const (
	ParentCloseTerminate     = "terminate"
	ParentCloseRequestCancel = "request_cancel"
	ParentCloseAbandon       = "abandon"
)

// Timeouts carries workflow execution timeouts (Appendix B):
// execution unlimited (0), run defaults to execution, task
// 10s/max 120s/zero→10s (§93 item 9).
type Timeouts struct {
	ExecutionTimeout time.Duration
	RunTimeout       time.Duration
	TaskTimeout      time.Duration
}

// ChildWorkflowOptions carries per-child execution options
// (section 9.2, DECISIONS §92(13)/§93(9)): WorkflowID and
// WorkflowType are required; TaskQueue defaults to the parent
// queue; ParentClosePolicy defaults terminate;
// WaitForCancellation defaults false; IDReusePolicy defaults
// allow_duplicate; Priority defaults 3.
type ChildWorkflowOptions struct {
	Input               any
	Headers             map[string]string
	RetryPolicy         *RetryPolicy
	Annotations         map[string]string
	IndexedAttributes   map[string]any
	TaskQueue           string
	WorkflowType        string
	WorkflowID          string
	ParentClosePolicy   string
	IDReusePolicy       string
	CronSchedule        string
	Timeouts            Timeouts
	Priority            int16
	WaitForCancellation bool
	InheritBuild        bool
}

// WithChildOptions returns a context carrying child options
// for subsequent ExecuteChildWorkflow calls on it (section
// 9.2: per-command options ride the context, §9.7).
func WithChildOptions(ctx Context, opts *ChildWorkflowOptions) Context {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ctx
	}
	return &SchedulerScope{
		scope:           scope.scope,
		now:             scope.now,
		info:            scope.info,
		sched:           scope.sched,
		activityOptions: scope.activityOptions,
		childOptions:    opts,
	}
}

// ChildWorkflowError is the typed terminal-child failure seen
// by workflow code (Appendix B, DECISIONS §92(13)): initiated
// and started event identity plus the recorded cause.
type ChildWorkflowError struct {
	cause            error
	WorkflowID       string
	WorkflowType     string
	RunID            string
	StartedEventID   int64
	InitiatedEventID int64
}

// Error returns the child failure message.
func (e *ChildWorkflowError) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return ChildWorkflowFailedSummary
}

// Unwrap returns the recorded failure cause.
func (e *ChildWorkflowError) Unwrap() error { return e.cause }

// ChildWorkflowFuture is one in-flight child workflow result
// (section 9.2): Get parks until ChildWorkflowCompleted (or
// a terminal failure) resolves it. Cancellation is the
// single boolean wait-for-cancellation (§93 item 1):
// RequestCancel records the request; await reports — the
// workflow proceeds without waiting when wait is false. The
// underlying value always rides Future[any] (the recorded
// result decodes into T at resolution time, §7.3); GetAs
// re-types it for typed callers.
type ChildWorkflowFuture struct {
	future *Future[any]
	sched  *Scheduler
	id     string
	runID  string
}

// GetAs blocks until the child closes and re-types the
// result into T (typed facade over Get, section 18a.8).
func (f *ChildWorkflowFuture) GetAs[T any](ctx Context) (T, error) {
	value, err := f.Get(ctx)
	var zero T
	if err != nil {
		return zero, err
	}
	if value == nil {
		return zero, nil
	}
	typed, isTyped := value.(T)
	if !isTyped {
		return zero, NewApplicationError("child result type mismatch", "TypeMismatch", true)
	}
	return typed, nil
}

// Get blocks until the child closes, then returns its result
// (or the typed *ChildWorkflowError).
func (f *ChildWorkflowFuture) Get(ctx Context) (any, error) {
	return f.future.Get(ctx)
}

// GetID returns the child workflow ID.
func (f *ChildWorkflowFuture) GetID() string { return f.id }

// GetRunID returns the child run ID (empty until started).
func (f *ChildWorkflowFuture) GetRunID() string { return f.runID }

// RequestCancel records a cancellation request for the child
// (section 7.7): the server appends ExecutionCancelRequested
// to the child at most once. wait=true parks until the child
// acknowledges (its CancelRequested event lands in a later
// task); wait=false returns immediately and the child may
// still complete successfully.
func (f *ChildWorkflowFuture) RequestCancel(ctx Context, wait bool) error {
	if _, ok := ctx.(*SchedulerScope); !ok {
		return ErrNoScheduler
	}
	if f.sched == nil {
		return ErrNoScheduler
	}
	attrs, err := json.Marshal(map[string]any{
		"workflow_id": f.id,
		"run_id":      f.runID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("workflow: encode child cancel attrs: %w", err)
	}
	f.sched.commands = append(f.sched.commands, Command{
		Kind:  RequestCancelChildKind,
		Attrs: attrs,
	})
	if wait && !f.future.Ready() {
		// Park until the child terminal event resolves the
		// future (a later task feeds it). The server dedups
		// repeat cancels (§92(12)); the future carries the
		// child's own outcome.
		_, _ = f.future.Get(ctx)
	}
	return nil
}

// RequestCancelChildKind is the RequestCancelChildWorkflow
// command kind (Appendix D.1 family, section 7.7).
const RequestCancelChildKind = "RequestCancelChildWorkflow"

// RecordedChild is one child initiation already present in
// the delivered history (recorded-outcome feeding, section
// 7.3): the worker builds these from history before running
// workflow code; ExecuteChildWorkflow consumes them
// positionally and resolves futures from terminal outcomes
// without re-emitting commands.
type RecordedChild struct {
	WorkflowID       string
	WorkflowType     string
	RunID            string
	Result           []byte
	Failure          []byte
	InitiatedEventID int64
	StartedEventID   int64
	HasResult        bool
	Started          bool
	StartFailed      bool
	Completed        bool
	Failed           bool
	Canceled         bool
	TimedOut         bool
	Terminated       bool
}

// ExecuteChildWorkflow starts a child workflow by type name
// (or function value, named after the function) and returns
// its future (section 9.2). The single arg is the child
// input; options ride WithChildOptions or the defaults
// above. WorkflowID is required in options (§9.2): an empty
// ID on a fresh start resolves ErrChildWorkflowIDRequired;
// on replay the recorded initiation's ID is adopted (§7.3).
func ExecuteChildWorkflow(ctx Context, workflow any, args ...any) *ChildWorkflowFuture {
	return ExecuteChildWorkflowAs[any](ctx, workflow, args...)
}

// ExecuteChildWorkflowAs is the typed facade over
// ExecuteChildWorkflow: the recorded result decodes into T
// at resolution time.
func ExecuteChildWorkflowAs[T any](ctx Context, workflow any, args ...any) *ChildWorkflowFuture {
	typedFuture, typedSettable := NewSettableFuture[T]()
	future, settable := NewSettableFuture[any]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		settable.ResolveFirst(nil, ErrNoScheduler)
		typedSettable.ResolveFirst(nil, ErrNoScheduler)
		return &ChildWorkflowFuture{future: future}
	}
	sched := scope.sched
	future.SetWake(sched.Wake)
	typedFuture.SetWake(sched.Wake)
	// Resolve the type name (string literal wins; function
	// values name after the function, section 9.3).
	typeName := ""
	switch value := workflow.(type) {
	case string:
		typeName = value
	default:
		fn := reflect.ValueOf(workflow)
		if fn.Kind() == reflect.Func && !fn.IsNil() {
			name := runtime.FuncForPC(fn.Pointer()).Name()
			if _, after, found := strings.CutLast(name, "."); found {
				typeName = after
			}
		}
	}
	opts := ChildWorkflowOptions{}
	if scope.childOptions != nil {
		opts = *scope.childOptions
	}
	typeName = cmp.Or(opts.WorkflowType, typeName)
	if typeName == "" {
		settable.ResolveFirst(nil, ErrChildWorkflowTypeRequired)
		return &ChildWorkflowFuture{
			future: future,
			sched:  sched,
		}
	}
	childID := opts.WorkflowID
	sched.childSeq++
	if childID == "" && sched.childIndex < len(sched.recordedChildren) {
		// Replay feeding: the recorded initiation carries the
		// ID the original run chose (§7.3 positional match).
		childID = sched.recordedChildren[sched.childIndex].WorkflowID
	}
	if childID == "" {
		settable.ResolveFirst(nil, ErrChildWorkflowIDRequired)
		typedSettable.ResolveFirst(nil, ErrChildWorkflowIDRequired)
		return &ChildWorkflowFuture{
			future: future,
			sched:  sched,
		}
	}
	switch opts.ParentClosePolicy {
	case "", ParentCloseTerminate, ParentCloseRequestCancel, ParentCloseAbandon:
	default:
		settable.ResolveFirst(nil, fmt.Errorf("workflow: unknown parent close policy %q: %w", opts.ParentClosePolicy, ErrChildWorkflowTypeRequired))
		return &ChildWorkflowFuture{
			future: future,
			sched:  sched,
			id:     childID,
		}
	}
	if opts.Priority < 0 || opts.Priority > 5 {
		settable.ResolveFirst(nil, fmt.Errorf("workflow: child priority out of range: %w", ErrChildWorkflowTypeRequired))
		return &ChildWorkflowFuture{
			future: future,
			sched:  sched,
			id:     childID,
		}
	}
	handle := &ChildWorkflowFuture{
		future: future,
		sched:  sched,
		id:     childID,
	}
	// Recorded-outcome feeding: consume the next recorded
	// initiation positionally (section 7.3).
	if sched.childIndex < len(sched.recordedChildren) {
		rec := sched.recordedChildren[sched.childIndex]
		if rec.WorkflowType != typeName || rec.WorkflowID != childID {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (ChildWorkflowStartInitiated): child mismatch produced %s id %s recorded %s id %s: %w",
				rec.InitiatedEventID, typeName, childID, rec.WorkflowType, rec.WorkflowID, ErrNonDeterminism))
			return handle
		}
		sched.childIndex++
		handle.runID = rec.RunID
		switch {
		case rec.StartFailed:
			childErr := &ChildWorkflowError{
				WorkflowID:       rec.WorkflowID,
				WorkflowType:     rec.WorkflowType,
				RunID:            rec.RunID,
				StartedEventID:   rec.StartedEventID,
				InitiatedEventID: rec.InitiatedEventID,
				cause:            ErrChildWorkflowTypeRequired,
			}
			settable.ResolveFirst(nil, childErr)
			typedSettable.ResolveFirst(nil, childErr)
		case rec.Completed:
			var zero T
			if err := json.Unmarshal(rec.Result, &zero); err != nil {
				mismatch := NewApplicationError("child result decode failed", "TypeMismatch", true)
				settable.ResolveFirst(nil, mismatch)
				typedSettable.ResolveFirst(nil, mismatch)
				return handle
			}
			settable.ResolveFirst(zero, nil)
			typedSettable.ResolveFirst(zero, nil)
		case rec.Failed, rec.TimedOut, rec.Canceled, rec.Terminated:
			var failureAttrs struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			}
			_ = json.Unmarshal(rec.Failure, &failureAttrs)
			if failureAttrs.Message == "" {
				failureAttrs.Message = ChildWorkflowFailedSummary
			}
			terminalErr := &ChildWorkflowError{
				WorkflowID:       rec.WorkflowID,
				WorkflowType:     rec.WorkflowType,
				RunID:            rec.RunID,
				StartedEventID:   rec.StartedEventID,
				InitiatedEventID: rec.InitiatedEventID,
				cause:            NewApplicationError(failureAttrs.Message, cmp.Or(failureAttrs.Type, "ChildWorkflowError"), false),
			}
			settable.ResolveFirst(nil, terminalErr)
			typedSettable.ResolveFirst(nil, terminalErr)
		default:
			// Recorded but unfinished (started/pending when
			// this task was claimed): leave the future pending.
		}
		return handle
	}
	// Fresh start: emit the command; the future resolves
	// when the terminal event is fed in a later task.
	var input jsontext.Value
	source := opts.Input
	if len(args) > 0 && args[0] != nil {
		source = args[0]
	}
	if source != nil {
		raw, err := json.Marshal(source, json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, NewApplicationError("child input encode failed", "PayloadsTooLarge", true))
			return handle
		}
		input = jsontext.Value(raw)
	}
	var retryPolicy any
	if opts.RetryPolicy != nil {
		retryPolicy = struct {
			NonRetryableErrorTypes []string `json:"non_retryable_error_types,omitempty"`
			InitialIntervalNs      int64    `json:"initial_interval_ns"`
			BackoffCoefficient     float64  `json:"backoff_coefficient"`
			MaximumIntervalNs      int64    `json:"maximum_interval_ns"`
			MaximumAttempts        int32    `json:"maximum_attempts"`
		}{
			InitialIntervalNs:      int64(opts.RetryPolicy.InitialInterval),
			BackoffCoefficient:     opts.RetryPolicy.BackoffCoefficient,
			MaximumIntervalNs:      int64(opts.RetryPolicy.MaximumInterval),
			MaximumAttempts:        opts.RetryPolicy.MaximumAttempts,
			NonRetryableErrorTypes: opts.RetryPolicy.NonRetryableErrorTypes,
		}
	}
	queue := cmp.Or(opts.TaskQueue, scope.info.TaskQueue)
	parentClose := cmp.Or(opts.ParentClosePolicy, ParentCloseTerminate)
	reuse := cmp.Or(opts.IDReusePolicy, "allow_duplicate")
	priority := cmp.Or(opts.Priority, DefaultTaskPriority)
	attrs, err := json.Marshal(struct {
		Control             any               `json:"control"`
		RetryPolicy         any               `json:"retry_policy"`
		Headers             map[string]string `json:"header,omitempty"`
		Annotations         map[string]string `json:"annotations,omitempty"`
		IndexedAttributes   map[string]any    `json:"indexed_attributes,omitempty"`
		WorkflowID          string            `json:"workflow_id"`
		TaskQueue           string            `json:"task_queue"`
		ParentClosePolicy   string            `json:"parent_close_policy"`
		WorkflowType        string            `json:"workflow_type"`
		IDReusePolicy       string            `json:"id_reuse_policy"`
		CronSchedule        string            `json:"cron_schedule"`
		Input               jsontext.Value    `json:"input"`
		ExecutionTimeoutNs  int64             `json:"execution_timeout_ns"`
		RunTimeoutNs        int64             `json:"run_timeout_ns"`
		TaskTimeoutNs       int64             `json:"task_timeout_ns"`
		Priority            int16             `json:"priority"`
		WaitForCancellation bool              `json:"wait_for_cancellation"`
		InheritBuild        bool              `json:"inherit_build"`
	}{
		WorkflowID:          childID,
		WorkflowType:        typeName,
		TaskQueue:           queue,
		ParentClosePolicy:   parentClose,
		Input:               input,
		IDReusePolicy:       reuse,
		CronSchedule:        opts.CronSchedule,
		ExecutionTimeoutNs:  int64(opts.Timeouts.ExecutionTimeout),
		RunTimeoutNs:        int64(opts.Timeouts.RunTimeout),
		TaskTimeoutNs:       int64(opts.Timeouts.TaskTimeout),
		Priority:            priority,
		Headers:             opts.Headers,
		RetryPolicy:         retryPolicy,
		Annotations:         opts.Annotations,
		IndexedAttributes:   opts.IndexedAttributes,
		WaitForCancellation: opts.WaitForCancellation,
		InheritBuild:        opts.InheritBuild,
	}, json.Deterministic(true))
	if err != nil {
		settable.ResolveFirst(nil, NewApplicationError("child attrs encode failed", "PayloadsTooLarge", true))
		return handle
	}
	sched.commands = append(sched.commands, Command{
		Kind:  "StartChildWorkflow",
		Attrs: attrs,
	})
	return handle
}
