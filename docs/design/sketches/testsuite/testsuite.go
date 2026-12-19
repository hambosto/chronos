// Package testsuite is the unit-test environment API sketch (section 9.3).
package testsuite

import (
	"errors"
	"time"
)

// TestingT is the subset of testing.T the environments report through.
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}

// WorkflowTestEnvironment runs workflows in-process with mocked
// activities and automatic time skipping.
type WorkflowTestEnvironment struct{}

// NewWorkflowTestEnvironment creates a workflow test environment.
func NewWorkflowTestEnvironment() *WorkflowTestEnvironment {
	return &WorkflowTestEnvironment{}
}

// RegisterMockActivity registers a mock for one activity function.
func (e *WorkflowTestEnvironment) RegisterMockActivity(fn any) error {
	if fn == nil {
		return errors.New("testsuite: activity function is required")
	}
	return nil
}

// ExecuteWorkflow runs one workflow function and returns its result.
func (e *WorkflowTestEnvironment) ExecuteWorkflow(fn any, args ...any) any { return nil }

// SetTestTimeout bounds one test environment execution.
func (e *WorkflowTestEnvironment) SetTestTimeout(d time.Duration) {}

// AssertExpectations verifies all registered mocks were satisfied.
func (e *WorkflowTestEnvironment) AssertExpectations(t TestingT) {}

// TestActivityEnvironment runs single activities with mocked heartbeats.
type TestActivityEnvironment struct{}

// NewTestActivityEnvironment creates an activity test environment.
func NewTestActivityEnvironment() *TestActivityEnvironment {
	return &TestActivityEnvironment{}
}

// RegisterDynamicActivity registers an activity by name at runtime.
func (e *TestActivityEnvironment) RegisterDynamicActivity(fn any) error { return nil }

// ExecuteActivity runs one activity function directly.
func (e *TestActivityEnvironment) ExecuteActivity(fn any, args ...any) error { return nil }
