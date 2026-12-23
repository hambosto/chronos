// Package testsuite is the unit-test environment API sketch (section 9.3).
//
// Files (section 18.1): testsuite.go (TestingT), workflow_environment.go (WorkflowTestEnvironment), activity_environment.go (TestActivityEnvironment) — one environment per file.
package testsuite

import "errors"

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("testsuite: activity function is required")

// TestingT is the subset of testing.T the environments report through.
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}
