package local

import "errors"

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("local: context is required")
