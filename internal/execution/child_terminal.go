package execution

// ChildTerminalEvent maps one execution close status to the
// parent-side child terminal event (Appendix C): the parent
// observes ChildWorkflow* terminal events for its children.
func ChildTerminalEvent(status string) string {
	switch status {
	case StatusCompleted:
		return EventChildWorkflowCompleted
	case StatusFailed:
		return EventChildWorkflowFailed
	case StatusCanceled:
		return EventChildWorkflowCanceled
	case StatusTerminated:
		return EventChildWorkflowTerminated
	case StatusTimedOut:
		return EventChildWorkflowTimedOut
	default:
		return ""
	}
}
