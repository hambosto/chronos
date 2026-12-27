package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
)

// External outcome errors (upstream signal/cancel-external
// failure causes, internal_event_handlers.go:2288-2295):
// unknown target namespace/workflow resolve the operation
// future with a typed error the workflow can branch on.
var (
	// ErrUnknownExternalWorkflow reports a signal/cancel to a
	// workflow that does not exist (delivery failed not-found).
	ErrUnknownExternalWorkflow = errors.New("workflow: unknown external workflow")
	// ErrExternalNamespaceNotFound reports a signal/cancel into
	// a namespace that does not exist.
	ErrExternalNamespaceNotFound = errors.New("workflow: external namespace not found")
	// ErrExternalDeliveryFailed matches any other delivery
	// failure cause; the cause string rides wrapped.
	ErrExternalDeliveryFailed = errors.New("workflow: external delivery failed")
)

// External delivery failure cause strings (server vocabulary).
const (
	ExternalWorkflowNotFoundCause  = "ExternalWorkflowExecutionNotFound"
	ExternalNamespaceNotFoundCause = "NamespaceNotFound"
)

// External signal/cancel command kinds (Appendix D.1,
// section 7.7).
const (
	SignalExternalKind        = "SignalExternal"
	RequestCancelExternalKind = "RequestCancelExternal"
	ExternalWorkflowIDAttrKey = "workflow_id"
	ExternalRunIDAttrKey      = "run_id"
	SignalNameAttrKey         = "signal_name"
	ChildWorkflowOnlyAttrKey  = "child_workflow_only"
	ExternalControlAttrKey    = "control"
	ExternalReasonAttrKey     = "reason"
)

// RecordedExternal is one initiated external operation
// already present in the delivered history (recorded-outcome
// feeding, section 7.3): SignalExternalWorkflow /
// RequestCancelExternalWorkflow consume them positionally
// without re-emitting commands. Outcome fields fold the
// delivered ExternalSignaled/ExternalSignalFailed /
// ExternalCancelRequested/ExternalCancelFailed events keyed by
// InitiatedEventID (upstream handleSignalExternal...Completed/
// Failed): Completed resolves nil, Failed resolves the typed
// cause error.
type RecordedExternal struct {
	WorkflowID       string
	SignalName       string
	Outcome          string
	InitiatedEventID int64
	Resolved         bool
	Signal           bool
}

// SignalExternalWorkflow records one external signal
// initiation (section 7.7): the server appends
// ExternalSignalInitiated and delivers through the outbox
// with retries; control rides verbatim and is never
// interpreted by the server (DECISIONS §92(6)). Options ride
// WithExternalSignalOptions on the context. The returned
// future resolves when the delivery outcome folds
// (ExternalSignaled → nil, ExternalSignalFailed → typed
// cause), mirroring upstream SignalExternalWorkflow (Future).
func SignalExternalWorkflow(ctx Context, workflowID, signalName string, input any) *Future[any] {
	future, settable := NewSettableFuture[any]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		settable.ResolveFirst(nil, ErrNoScheduler)
		return future
	}
	if workflowID == "" || signalName == "" {
		settable.ResolveFirst(nil, ErrChildWorkflowTypeRequired)
		return future
	}
	sched := scope.sched
	future.SetWake(sched.Wake)
	opts := ExternalOptions{}
	if scope.externalOptions != nil {
		opts = *scope.externalOptions
	}
	// Recorded-outcome feeding: consume positionally and
	// resolve from the folded outcome.
	if sched.externalIndex < len(sched.recordedExternals) {
		rec := sched.recordedExternals[sched.externalIndex]
		if !rec.Signal || rec.WorkflowID != workflowID || rec.SignalName != signalName {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (ExternalSignalInitiated): external signal mismatch: %w",
				rec.InitiatedEventID, ErrNonDeterminism))
			return future
		}
		sched.externalIndex++
		if rec.Resolved {
			// Folded failure cause → typed error (upstream
			// internal_event_handlers.go:2288-2295 causes).
			switch rec.Outcome {
			case ExternalWorkflowNotFoundCause:
				settable.ResolveFirst(nil, ErrUnknownExternalWorkflow)
			case ExternalNamespaceNotFoundCause:
				settable.ResolveFirst(nil, ErrExternalNamespaceNotFound)
			case "":
				settable.ResolveFirst(nil, nil)
			default:
				settable.ResolveFirst(nil, fmt.Errorf("workflow: external delivery failed: %s: %w", rec.Outcome, ErrExternalDeliveryFailed))
			}
		}
		return future
	}
	var inputValue jsontext.Value
	if input != nil {
		raw, err := json.Marshal(input, json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: encode external signal input: %w", err))
			return future
		}
		inputValue = jsontext.Value(raw)
	}
	var controlValue jsontext.Value
	if opts.Control != nil {
		raw, err := json.Marshal(opts.Control, json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: encode external control: %w", err))
			return future
		}
		controlValue = jsontext.Value(raw)
	}
	attrs, err := json.Marshal(struct {
		Header            map[string]string `json:"header,omitempty"`
		Namespace         string            `json:"namespace"`
		WorkflowID        string            `json:"workflow_id"`
		RunID             string            `json:"run_id"`
		SignalName        string            `json:"signal_name"`
		Input             jsontext.Value    `json:"input"`
		Control           jsontext.Value    `json:"control"`
		ChildWorkflowOnly bool              `json:"child_workflow_only"`
	}{
		Namespace:         opts.Namespace,
		WorkflowID:        workflowID,
		RunID:             opts.RunID,
		SignalName:        signalName,
		Input:             inputValue,
		Control:           controlValue,
		ChildWorkflowOnly: opts.ChildWorkflowOnly,
		Header:            opts.Headers,
	}, json.Deterministic(true))
	if err != nil {
		settable.ResolveFirst(nil, fmt.Errorf("workflow: encode external signal attrs: %w", err))
		return future
	}
	sched.commands = append(sched.commands, Command{
		Kind:  SignalExternalKind,
		Attrs: attrs,
	})
	return future
}

// RequestCancelExternalWorkflow records one external cancel
// initiation (section 7.7): the server appends
// ExternalCancelInitiated and delivers through the outbox;
// the target observes ExecutionCancelRequested at most once
// (DECISIONS §92(12)). The returned future resolves on the
// folded outcome (ExternalCancelRequested → nil,
// ExternalCancelFailed → typed cause), mirroring upstream
// RequestCancelExternalWorkflow (Future).
func RequestCancelExternalWorkflow(ctx Context, workflowID string, opts *ExternalOptions) *Future[any] {
	future, settable := NewSettableFuture[any]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		settable.ResolveFirst(nil, ErrNoScheduler)
		return future
	}
	if workflowID == "" {
		settable.ResolveFirst(nil, ErrChildWorkflowTypeRequired)
		return future
	}
	sched := scope.sched
	future.SetWake(sched.Wake)
	if opts == nil {
		opts = &ExternalOptions{}
	}
	// Recorded-outcome feeding: consume positionally and
	// resolve from the folded outcome.
	if sched.externalIndex < len(sched.recordedExternals) {
		rec := sched.recordedExternals[sched.externalIndex]
		if rec.Signal || rec.WorkflowID != workflowID {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (ExternalCancelInitiated): external cancel mismatch: %w",
				rec.InitiatedEventID, ErrNonDeterminism))
			return future
		}
		sched.externalIndex++
		if rec.Resolved {
			switch rec.Outcome {
			case ExternalWorkflowNotFoundCause:
				settable.ResolveFirst(nil, ErrUnknownExternalWorkflow)
			case ExternalNamespaceNotFoundCause:
				settable.ResolveFirst(nil, ErrExternalNamespaceNotFound)
			case "":
				settable.ResolveFirst(nil, nil)
			default:
				settable.ResolveFirst(nil, fmt.Errorf("workflow: external delivery failed: %s: %w", rec.Outcome, ErrExternalDeliveryFailed))
			}
		}
		return future
	}
	var controlValue jsontext.Value
	if opts.Control != nil {
		raw, err := json.Marshal(opts.Control, json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: encode external control: %w", err))
			return future
		}
		controlValue = jsontext.Value(raw)
	}
	attrs, err := json.Marshal(struct {
		Namespace         string         `json:"namespace"`
		WorkflowID        string         `json:"workflow_id"`
		RunID             string         `json:"run_id"`
		Reason            string         `json:"reason"`
		Control           jsontext.Value `json:"control"`
		ChildWorkflowOnly bool           `json:"child_workflow_only"`
	}{
		Namespace:         opts.Namespace,
		WorkflowID:        workflowID,
		RunID:             opts.RunID,
		Reason:            opts.Reason,
		Control:           controlValue,
		ChildWorkflowOnly: opts.ChildWorkflowOnly,
	}, json.Deterministic(true))
	if err != nil {
		settable.ResolveFirst(nil, fmt.Errorf("workflow: encode external cancel attrs: %w", err))
		return future
	}
	sched.commands = append(sched.commands, Command{
		Kind:  RequestCancelExternalKind,
		Attrs: attrs,
	})
	return future
}

// ExternalOptions carries per-call external options
// (section 7.7): RunID empty targets the current run;
// ChildWorkflowOnly restricts delivery to a child of the
// caller; Control is opaque bytes copied verbatim.
type ExternalOptions struct {
	Control           any
	Headers           map[string]string
	Namespace         string
	RunID             string
	Reason            string
	ChildWorkflowOnly bool
}

// WithExternalSignalOptions returns a context carrying
// external options for subsequent SignalExternalWorkflow
// calls on it (section 9.2).
func WithExternalSignalOptions(ctx Context, opts *ExternalOptions) Context {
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
		childOptions:    scope.childOptions,
		externalOptions: opts,
	}
}
