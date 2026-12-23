// Package workflow is the workflow-function authoring surface
// (section 17.1): the trusted Context passed to workflow
// functions. The deterministic coroutine scheduler (M2.5) runs
// functions against recorded history; M2.4 provides the context
// shell the worker executes fresh tasks with.
package workflow
