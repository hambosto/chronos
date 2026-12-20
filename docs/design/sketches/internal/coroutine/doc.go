// Package coroutine sketches the deterministic coroutine scheduler
// contract (section 18a.5). It declares the public contract only.
//
// Invariants the product implementation must keep:
//   - exactly one dispatcher goroutine owns the ready queue;
//   - each coroutine goroutine parks on a private resume channel and
//     only the dispatcher ever sends on it (the happens-before edge);
//   - coroutines yield before parking by sending on the shared events
//     channel, in fixed (spawn, deadline, sequence) order;
//   - panics are recovered in the coroutine wrapper and reported to
//     the dispatcher, never escaping the goroutine;
//   - teardown aborts and joins every parked coroutine, so -race and
//     goleak prove zero survivors.
package coroutine
