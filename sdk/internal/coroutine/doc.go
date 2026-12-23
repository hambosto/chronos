// Package coroutine is the deterministic workflow scheduler
// (section 9.2/9.5, section 18a.5): exactly one dispatcher
// goroutine owns the ready queue; each workflow coroutine parks
// on its private resume channel whenever it yields; the
// dispatcher's send is the happens-before edge that makes the
// single-runnable invariant race-free. Panics are recovered in
// the coroutine wrapper and reported as task failures — never a
// crash. Teardown aborts and joins every coroutine.
package coroutine
