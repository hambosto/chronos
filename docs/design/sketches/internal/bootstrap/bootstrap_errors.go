package bootstrap

import "errors"

// ErrGraceMustBePositive reports a non-positive shutdown grace.
var ErrGraceMustBePositive = errors.New("bootstrap: grace must be positive")
