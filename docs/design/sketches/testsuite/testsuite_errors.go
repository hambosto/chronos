package testsuite

import "errors"

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("testsuite: activity function is required")
