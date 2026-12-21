package testsuite

import "errors"

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("testsuite: activity function is required")

// TestingT is the subset of testing.T the environments report through.
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}
