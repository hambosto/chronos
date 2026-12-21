// Package workflow is the deterministic workflow API sketch (section 9.2/9.7).
//
// Files (section 18.1): workflow.go (Context), workflow_activity.go (application-error family at top, RetryPolicy, ActivityOptions, activity execution, Future), workflow_timer.go (Sleep, Timer), workflow_runtime.go (ErrCanceled/CanceledError/TimeoutError at top, Go, Now, Logger, Info, query/update handlers), workflow_compensation.go (CompensationPlan).
package workflow
