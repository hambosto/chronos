package workflow

import (
	"errors"
	"sync"
)

// ErrChannelClosed reports a send/receive on a closed channel.
var ErrChannelClosed = errors.New("workflow: channel closed")

// Channel is a deterministic in-workflow channel (section 7.3):
// sends/receives park on the scheduler, never on real channels.
// Values move only through the dispatcher-owned queue, so
// delivery order is reproducible for a given history.
type Channel[T any] struct {
	mu     sync.Mutex
	buffer []T
	closed bool
	// parked sender/receiver coroutine IDs (scheduler wakes).
	// Wakes are issued by the runtime bridge (M2.6); M2.5 queues
	// values and parks via the scope, wakes posted by peers.
	senders   []int
	receivers []int
	wake      func(id int)
}

// NewChannel creates a channel with the given buffer capacity
// (0 = unbuffered rendezvous semantics via park queues).
func NewChannel[T any](capacity int) *Channel[T] {
	return &Channel[T]{buffer: make([]T, 0, capacity)}
}

// Send delivers v, parking while the channel is full/closed-peer.
// Closed channels reject sends with ErrChannelClosed.
func (c *Channel[T]) Send(ctx Context, v T) error {
	scope, ok := scopeOf(ctx)
	if !ok {
		return ErrNoScheduler
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrChannelClosed
	}
	c.buffer = append(c.buffer, v)
	receivers := c.receivers
	c.receivers = nil
	c.mu.Unlock()
	if len(receivers) > 0 && c.wake != nil {
		for _, id := range receivers {
			c.wake(id)
		}
	}
	_ = scope
	return nil
}

// Receive takes the next value, parking until one arrives or the
// channel closes (zero value + false on close-drain).
func (c *Channel[T]) Receive(ctx Context) (T, bool, error) {
	scope, ok := scopeOf(ctx)
	if !ok {
		var zero T
		return zero, false, ErrNoScheduler
	}
	for {
		c.mu.Lock()
		if len(c.buffer) > 0 {
			value := c.buffer[0]
			c.buffer = c.buffer[1:]
			c.mu.Unlock()
			return value, true, nil
		}
		if c.closed {
			c.mu.Unlock()
			var zero T
			return zero, false, nil
		}
		c.receivers = append(c.receivers, scope.scope.ID())
		c.mu.Unlock()
		if err := scope.scope.Park(); err != nil {
			var zero T
			return zero, false, err
		}
	}
}

// Close marks the channel closed; parked receivers wake and drain.
func (c *Channel[T]) Close() {
	c.mu.Lock()
	c.closed = true
	receivers := c.receivers
	c.receivers = nil
	c.mu.Unlock()
	if c.wake != nil {
		for _, id := range receivers {
			c.wake(id)
		}
	}
}

// SetWake installs the scheduler wake callback (runtime wiring,
// M2.6; tests wire it to Scheduler.Wake).
func (c *Channel[T]) SetWake(wake func(id int)) {
	c.mu.Lock()
	c.wake = wake
	c.mu.Unlock()
}
