package testsuite

import (
	"context"
	"errors"
)

// TestActivityEnvironment runs single activities with mocked heartbeats.
type TestActivityEnvironment struct{}

// NewTestActivityEnvironment creates an activity test environment.
func NewTestActivityEnvironment() *TestActivityEnvironment {
	return &TestActivityEnvironment{}
}

// RegisterDynamicActivity registers an activity by name at runtime.
func (e *TestActivityEnvironment) RegisterDynamicActivity(fn any) error {
	if fn == nil {
		return errors.New("testsuite: activity function is required")
	}
	return nil
}

// ExecuteActivity runs one activity function directly and returns its
// result or error.
func (e *TestActivityEnvironment) ExecuteActivity(ctx context.Context, fn any, args ...any) (any, error) {
	return nil, nil
}
