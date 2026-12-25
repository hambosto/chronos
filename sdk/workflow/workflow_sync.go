package workflow

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// ErrMutexLocked reports a double-lock attempt (deadlock shape;
// workflow mutexes never block on real mutexes, section 18a.5).
var ErrMutexLocked = errors.New("workflow: mutex already locked")

// Mutex is a deterministic coroutine mutex: Lock parks until the
// holder unlocks (scheduler wakes), never on a real sync.Mutex.
// Safe within one scheduler execution; do not share across them.
type Mutex struct {
	wake    func(id int)
	waiters []int
	mu      sync.Mutex
	locked  bool
}

// NewMutex creates an unlocked workflow mutex.
func NewMutex() *Mutex { return &Mutex{} }

// SetWake installs the scheduler wake callback.
func (m *Mutex) SetWake(wake func(id int)) {
	m.mu.Lock()
	m.wake = wake
	m.mu.Unlock()
}

// Lock acquires the mutex, parking while held.
func (m *Mutex) Lock(ctx Context) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		return ErrNoScheduler
	}
	for {
		m.mu.Lock()
		if !m.locked {
			m.locked = true
			m.mu.Unlock()
			return nil
		}
		m.waiters = append(m.waiters, scope.scope.ID())
		m.mu.Unlock()
		if err := scope.scope.Park(); err != nil {
			m.mu.Lock()
			if i := slices.Index(m.waiters, scope.scope.ID()); i >= 0 {
				m.waiters = slices.Delete(m.waiters, i, i+1)
			}
			m.mu.Unlock()
			return fmt.Errorf("lock: %w", err)
		}
	}
}

// Unlock releases the mutex and wakes the longest-waiting locker.
func (m *Mutex) Unlock() {
	m.mu.Lock()
	m.locked = false
	var wakeID int
	haveWaiter := false
	if len(m.waiters) > 0 {
		wakeID = m.waiters[0]
		m.waiters = m.waiters[1:]
		haveWaiter = true
	}
	wake := m.wake
	m.mu.Unlock()
	if haveWaiter && wake != nil {
		wake(wakeID)
	}
}

// WaitGroup is a deterministic coroutine wait group.
type WaitGroup struct {
	wake    func(id int)
	waiters []int
	count   int
	mu      sync.Mutex
}

// NewWaitGroup creates a zero-count wait group.
func NewWaitGroup() *WaitGroup { return &WaitGroup{} }

// SetWake installs the scheduler wake callback.
func (w *WaitGroup) SetWake(wake func(id int)) {
	w.mu.Lock()
	w.wake = wake
	w.mu.Unlock()
}

// Add adjusts the counter by delta.
func (w *WaitGroup) Add(delta int) {
	w.mu.Lock()
	w.count += delta
	var wakeIDs []int
	if w.count <= 0 {
		wakeIDs = w.waiters
		w.waiters = nil
	}
	wake := w.wake
	w.mu.Unlock()
	if wake != nil {
		for _, id := range wakeIDs {
			wake(id)
		}
	}
}

// Done decrements the counter by one.
func (w *WaitGroup) Done() { w.Add(-1) }

// Wait parks until the counter reaches zero.
func (w *WaitGroup) Wait(ctx Context) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		return ErrNoScheduler
	}
	for {
		w.mu.Lock()
		if w.count <= 0 {
			w.mu.Unlock()
			return nil
		}
		w.waiters = append(w.waiters, scope.scope.ID())
		w.mu.Unlock()
		if err := scope.scope.Park(); err != nil {
			w.mu.Lock()
			if i := slices.Index(w.waiters, scope.scope.ID()); i >= 0 {
				w.waiters = slices.Delete(w.waiters, i, i+1)
			}
			w.mu.Unlock()
			return fmt.Errorf("wait: %w", err)
		}
	}
}
