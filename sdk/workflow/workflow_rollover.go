package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
)

// Rollover error family (section 9.2, DECISIONS §92(13)):
// returning a RolloverError from a workflow function emits
// the Rollover command instead of failing the workflow.

// ErrRollover is the sentinel IsRolloverError matches.
var ErrRollover = errors.New("workflow: rollover requested")

// RolloverErrorOptions carries rollover command options
// (section 9.2): InitialBehavior unset = pinned/default;
// "following" opts the new run into auto-upgrade.
type RolloverErrorOptions struct {
	InitialBehavior string
}

// RolloverError is the typed rollover request returned from
// workflow code (section 9.2).
type RolloverError struct {
	cause   error
	Options RolloverErrorOptions
}

// Error returns the rollover message.
func (e *RolloverError) Error() string { return "workflow: rollover requested" }

// Unwrap returns the underlying cause when present.
func (e *RolloverError) Unwrap() error { return e.cause }

// Is reports this error matches ErrRollover.
func (e *RolloverError) Is(target error) bool { return target == ErrRollover }

// NewRolloverError builds a rollover request with defaults
// (section 9.2).
func NewRolloverError() error { return &RolloverError{} }

// NewRolloverErrorWithOptions builds a rollover request with
// options (section 9.2).
func NewRolloverErrorWithOptions(opts RolloverErrorOptions) error {
	return &RolloverError{Options: opts}
}

// IsRolloverError reports whether err is a rollover request
// (section 9.2).
func IsRolloverError(err error) bool {
	var rolloverErr *RolloverError
	return errors.As(err, &rolloverErr)
}

// EncodeRolloverAttrs encodes one Rollover command's
// attributes (Appendix D.1): workflow type/task queue
// inherit from the closing run when empty; initiator is
// workflow for workflow-issued rollovers (DECISIONS §93(1)).
func EncodeRolloverAttrs(workflowType, taskQueue string, input any, initialBehavior string) ([]byte, error) {
	var inputValue jsontext.Value
	if input != nil {
		raw, err := json.Marshal(input, json.Deterministic(true))
		if err != nil {
			return nil, fmt.Errorf("workflow: encode rollover input: %w", err)
		}
		inputValue = jsontext.Value(raw)
	}
	attrs, err := json.Marshal(struct {
		WorkflowType    string         `json:"workflow_type"`
		TaskQueue       string         `json:"task_queue"`
		Initiator       string         `json:"initiator"`
		InitialBehavior string         `json:"initial_behavior,omitempty"`
		Input           jsontext.Value `json:"input"`
	}{
		WorkflowType:    workflowType,
		TaskQueue:       taskQueue,
		Input:           inputValue,
		Initiator:       "workflow",
		InitialBehavior: initialBehavior,
	}, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("workflow: encode rollover attrs: %w", err)
	}
	return attrs, nil
}
