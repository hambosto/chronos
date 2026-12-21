// Package workflow is the deterministic workflow API sketch (section 9.2/9.7).
//
// Files (section 18.1): workflow.go (Context), workflow_errors.go (application/cancellation/timeout errors), workflow_activity.go (RetryPolicy, ActivityOptions, activity execution), workflow_future.go (Future), workflow_timer.go (Sleep, Timer), workflow_runtime.go (Go, Now, Logger, Info), workflow_compensation.go (CompensationPlan), workflow_handler.go (query/update handlers).
package workflow
