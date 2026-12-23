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
// delivery order is reproducible for a given history. A full
// channel parks senders; an empty one parks receivers; capacity
// 0 is a rendezvous (send completes only when a receiver takes).
type Channel[T any] struct {
	mu       sync.Mutex
	buffer   []T
	capacity int
	closed   bool
	// Parked sender values by coroutine ID (FIFO wake order).
	pending   []PendingSend[T]
	receivers []int
	wake      func(id int)
}

// PendingSend is one parked sender's value (channel-internal
// queue entry; fields stay unexported per section 18.2).
type PendingSend[T any] struct {
	id    int
	value T
}

// NewChannel creates a channel with the given buffer capacity
// (0 = unbuffered rendezvous semantics via pending sends).
func NewChannel[T any](capacity int) *Channel[T] {
	if capacity < 0 {
		capacity = 0
	}
	return &Channel[T]{buffer: make([]T, 0, capacity), capacity: capacity}
}

// Send delivers v, parking while the channel is full. Closed
// channels reject sends with ErrChannelClosed.
func (c *Channel[T]) Send(ctx Context, v T) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		return ErrNoScheduler
	}
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return ErrChannelClosed
		}
		if len(c.buffer) < c.capacity {
			c.buffer = append(c.buffer, v)
			receivers := c.receivers
			c.receivers = nil
			c.mu.Unlock()
			if len(receivers) > 0 && c.wake != nil {
				for _, id := range receivers {
					c.wake(id)
				}
			}
			return nil
		}
		c.pending = append(c.pending, PendingSend[T]{id: scope.scope.ID(), value: v})
		c.mu.Unlock()
		if err := scope.scope.Park(); err != nil {
			return err
		}
		// Woken: a receiver took a slot (or rendezvous-paired).
		// Our value moved into the buffer during that take if
		// capacity allowed, or we were paired directly.
		c.mu.Lock()
		stillPending := false
		for _, pending := range c.pending {
			if pending.id == scope.scope.ID() {
				stillPending = true
				break
			}
		}
		c.mu.Unlock()
		if !stillPending {
			return nil
		}
	}
}

// Receive takes the next value, parking until one arrives or the
// channel closes (zero value + false on close-drain). Taking a
// value frees a slot: the longest-waiting parked sender moves
// its value into the buffer and wakes.
func (c *Channel[T]) Receive(ctx Context) (T, bool, error) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		var zero T
		return zero, false, ErrNoScheduler
	}
	for {
		c.mu.Lock()
		if len(c.buffer) > 0 {
			value := c.buffer[0]
			c.buffer = c.buffer[1:]
			var wakeID int
			waitsSender := false
			if len(c.pending) > 0 && len(c.buffer) < c.capacity {
				head := c.pending[0]
				c.pending = c.pending[1:]
				c.buffer = append(c.buffer, head.value)
				wakeID = head.id
				waitsSender = true
			}
			wake := c.wake
			c.mu.Unlock()
			if waitsSender && wake != nil {
				wake(wakeID)
			}
			return value, true, nil
		}
		if len(c.pending) > 0 && c.capacity == 0 {
			// Rendezvous: take the longest-waiting sender's
			// value directly and wake it.
			head := c.pending[0]
			c.pending = c.pending[1:]
			wakeID := head.id
			wake := c.wake
			c.mu.Unlock()
			if wake != nil {
				wake(wakeID)
			}
			return head.value, true, nil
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

// Close marks the channel closed; parked receivers and senders
// wake (receivers drain, senders observe ErrChannelClosed).
func (c *Channel[T]) Close() {
	c.mu.Lock()
	c.closed = true
	receivers := c.receivers
	c.receivers = nil
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	if c.wake != nil {
		for _, id := range receivers {
			c.wake(id)
		}
		for _, entry := range pending {
			c.wake(entry.id)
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
