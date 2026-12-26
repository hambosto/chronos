package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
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
// without re-emitting commands.
type RecordedExternal struct {
	WorkflowID       string
	SignalName       string
	InitiatedEventID int64
	Signal           bool
}

// SignalExternalWorkflow records one external signal
// initiation (section 7.7): the server appends
// ExternalSignalInitiated and delivers through the outbox
// with retries; control rides verbatim and is never
// interpreted by the server (DECISIONS §92(6)). Options ride
// WithExternalSignalOptions on the context.
func SignalExternalWorkflow(ctx Context, workflowID, signalName string, input any) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	if workflowID == "" || signalName == "" {
		return ErrChildWorkflowTypeRequired
	}
	sched := scope.sched
	opts := ExternalOptions{}
	if scope.externalOptions != nil {
		opts = *scope.externalOptions
	}
	// Recorded-outcome feeding: consume positionally.
	if sched.externalIndex < len(sched.recordedExternals) {
		rec := sched.recordedExternals[sched.externalIndex]
		if !rec.Signal || rec.WorkflowID != workflowID || rec.SignalName != signalName {
			return fmt.Errorf("workflow: event %d (ExternalSignalInitiated): external signal mismatch: %w",
				rec.InitiatedEventID, ErrNonDeterminism)
		}
		sched.externalIndex++
		return nil
	}
	var inputValue jsontext.Value
	if input != nil {
		raw, err := json.Marshal(input, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("workflow: encode external signal input: %w", err)
		}
		inputValue = jsontext.Value(raw)
	}
	var controlValue jsontext.Value
	if opts.Control != nil {
		raw, err := json.Marshal(opts.Control, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("workflow: encode external control: %w", err)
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
		return fmt.Errorf("workflow: encode external signal attrs: %w", err)
	}
	sched.commands = append(sched.commands, Command{
		Kind:  SignalExternalKind,
		Attrs: attrs,
	})
	return nil
}

// RequestCancelExternalWorkflow records one external cancel
// initiation (section 7.7): the server appends
// ExternalCancelInitiated and delivers through the outbox;
// the target observes ExecutionCancelRequested at most once
// (DECISIONS §92(12)).
func RequestCancelExternalWorkflow(ctx Context, workflowID string, opts *ExternalOptions) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	if workflowID == "" {
		return ErrChildWorkflowTypeRequired
	}
	sched := scope.sched
	if opts == nil {
		opts = &ExternalOptions{}
	}
	// Recorded-outcome feeding: consume positionally.
	if sched.externalIndex < len(sched.recordedExternals) {
		rec := sched.recordedExternals[sched.externalIndex]
		if rec.Signal || rec.WorkflowID != workflowID {
			return fmt.Errorf("workflow: event %d (ExternalCancelInitiated): external cancel mismatch: %w",
				rec.InitiatedEventID, ErrNonDeterminism)
		}
		sched.externalIndex++
		return nil
	}
	var controlValue jsontext.Value
	if opts.Control != nil {
		raw, err := json.Marshal(opts.Control, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("workflow: encode external control: %w", err)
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
		return fmt.Errorf("workflow: encode external cancel attrs: %w", err)
	}
	sched.commands = append(sched.commands, Command{
		Kind:  RequestCancelExternalKind,
		Attrs: attrs,
	})
	return nil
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
