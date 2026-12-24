package workflow

import (
	"slices"
	"strconv"
	"strings"
)

// QueryHandlerFunc answers one query (section 7.6): input
// is the raw query input payload bytes; the returned value
// is encoded by the worker's payload converter.
type QueryHandlerFunc func(input []byte) (any, error)

// SetQueryHandler registers the handler for one query type
// on the running workflow execution (section 7.6). The
// handler runs on the worker that claimed the query's task
// after workflow code reaches its task boundary; it reads
// live workflow state captured by the closure.
func SetQueryHandler(ctx Context, name string, handler QueryHandlerFunc) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	if handler == nil {
		return ErrNoScheduler
	}
	if scope.sched.queryHandlers == nil {
		scope.sched.queryHandlers = map[string]QueryHandlerFunc{}
	}
	scope.sched.queryHandlers[name] = handler
	return nil
}

// QueryHandlerFor returns the handler registered for name
// during this task execution (worker query dispatch).
func (s *Scheduler) QueryHandlerFor(name string) (QueryHandlerFunc, bool) {
	handler, ok := s.queryHandlers[name]
	return handler, ok
}

// QueryHandlerNames returns the registered query handler
// names in deterministic order (stack-trace snapshots).
func (s *Scheduler) QueryHandlerNames() []string {
	names := make([]string, 0, len(s.queryHandlers))
	for name := range s.queryHandlers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// StackTrace snapshots the workflow execution for the
// built-in __stack_trace query (section 7.6): identity,
// registered query handlers, and recorded-outcome feeding
// progress. Coroutine goroutine dumps are worker-internal
// and deliberately not exposed across the wire.
func (s *Scheduler) StackTrace() string {
	var builder strings.Builder
	builder.WriteString("workflow ")
	builder.WriteString(s.info.WorkflowType)
	builder.WriteString(" (")
	builder.WriteString(s.info.WorkflowID)
	builder.WriteString(") on task queue ")
	builder.WriteString(s.info.TaskQueue)
	builder.WriteString("\nquery handlers: ")
	names := s.QueryHandlerNames()
	if len(names) == 0 {
		builder.WriteString("(none)")
	} else {
		builder.WriteString(strings.Join(names, ", "))
	}
	builder.WriteString("\nrecorded activities consumed: ")
	builder.WriteString(strconv.Itoa(s.recordedIndex))
	builder.WriteString("/")
	builder.WriteString(strconv.Itoa(len(s.recorded)))
	builder.WriteString("\nrecorded timers consumed: ")
	builder.WriteString(strconv.Itoa(s.timerIndex))
	builder.WriteString("/")
	builder.WriteString(strconv.Itoa(len(s.recordedTimers)))
	builder.WriteString("\ncommands emitted: ")
	builder.WriteString(strconv.Itoa(len(s.commands)))
	builder.WriteString("\n")
	return builder.String()
}
