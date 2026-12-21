package proxy

import "errors"

// ErrClientRequired reports a missing client.
var ErrClientRequired = errors.New("proxy: client is required")
