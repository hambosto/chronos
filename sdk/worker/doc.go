// Package worker runs workflow tasks from one queue (section
// 17.1): RegisterWorkflow binds functions by name, Run long-polls
// and executes fresh tasks, Stop drains gracefully. The
// deterministic scheduler (M2.5) replaces fresh execution with
// replay; the poll/complete loop here is the honest M2.4 core
// (each task runs its registered function once, input decoded
// from the started history).
package worker
