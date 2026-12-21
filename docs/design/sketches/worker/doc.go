// Package worker is the Chronos worker API sketch (section 9.3/9.7).
//
// Files (section 18.1): worker.go (sentinels at top, Worker, New, Info snapshot), worker_options.go (validation sentinels at top, Options, Validate, PollerBehavior, SessionMode, BuildOptions/ReleaseOptions/PreferredVersionProvider), worker_register.go (registration sentinels at top, Register*), worker_run.go (ErrContextRequired at top, Run, Stop, InterruptChannel).
package worker
