package session

import "errors"

// ErrFailed reports a failed host session.
var ErrFailed = errors.New("session: failed")

// ErrCreationTimeoutRequired reports a missing creation timeout.
var ErrCreationTimeoutRequired = errors.New("session: creation timeout is required")

// ErrExecutionTimeoutRequired reports a missing execution timeout.
var ErrExecutionTimeoutRequired = errors.New("session: execution timeout is required")
