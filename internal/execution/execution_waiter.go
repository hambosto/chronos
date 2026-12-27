package execution

import (
	"errors"
	"sync"
)

// ErrDuplicateWaiter reports a second waiter registration for
// an ID that already has one (query/update wait scope).
var ErrDuplicateWaiter = errors.New("execution: waiter already registered")

// Waiters is the ephemeral in-memory waiter registry (§7.6/§7.66):
// query/update callers park here until a worker outcome wakes
// them after commit. Durable state never depends on it; a
// process restart re-registers on re-poll. Single-owner under
// its mutex; maps are never shared outside.
type Waiters struct {
	queryWaiters     map[string]chan QueryOutcome
	updateWaiters    map[string]chan UpdateOutcome
	bufferedOutcomes map[string][]UpdateOutcome
	mu               sync.Mutex
}

// RegisterQuery installs one query waiter (duplicate IDs are
// ErrDuplicateWaiter; callers map to their sentinel).
func (w *Waiters) RegisterQuery(queryID string) (chan QueryOutcome, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.queryWaiters == nil {
		w.queryWaiters = map[string]chan QueryOutcome{}
	}
	if _, exists := w.queryWaiters[queryID]; exists {
		return nil, ErrDuplicateWaiter
	}
	waiter := make(chan QueryOutcome, 1)
	w.queryWaiters[queryID] = waiter
	return waiter, nil
}

// UnregisterQuery drops a query waiter.
func (w *Waiters) UnregisterQuery(queryID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.queryWaiters, queryID)
}

// WakeQuery delivers one outcome to the registered waiter.
func (w *Waiters) WakeQuery(queryID string, outcome *QueryOutcome) {
	w.mu.Lock()
	waiter, exists := w.queryWaiters[queryID]
	delete(w.queryWaiters, queryID)
	w.mu.Unlock()
	if !exists {
		return
	}
	select {
	case waiter <- *outcome:
	default:
	}
}

// RegisterUpdate installs one update waiter (duplicate IDs are
// ErrDuplicateWaiter; callers map to their sentinel).
func (w *Waiters) RegisterUpdate(updateID string) (chan UpdateOutcome, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.updateWaiters == nil {
		w.updateWaiters = map[string]chan UpdateOutcome{}
	}
	if _, exists := w.updateWaiters[updateID]; exists {
		return nil, ErrDuplicateWaiter
	}
	waiter := make(chan UpdateOutcome, 1)
	w.updateWaiters[updateID] = waiter
	return waiter, nil
}

// UnregisterUpdate drops an update waiter.
func (w *Waiters) UnregisterUpdate(updateID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.updateWaiters, updateID)
}

// WakeUpdate delivers one outcome to the registered waiter,
// or buffers it when the caller is between stages (accepted
// re-wait): a confirmed stage is never lost.
func (w *Waiters) WakeUpdate(updateID string, outcome *UpdateOutcome) {
	w.mu.Lock()
	if w.bufferedOutcomes == nil {
		w.bufferedOutcomes = map[string][]UpdateOutcome{}
	}
	w.bufferedOutcomes[updateID] = append(w.bufferedOutcomes[updateID], *outcome)
	waiter, exists := w.updateWaiters[updateID]
	delete(w.updateWaiters, updateID)
	w.mu.Unlock()
	if !exists {
		return
	}
	select {
	case waiter <- *outcome:
	default:
	}
}

// TakeBufferedOutcomes drains buffered outcomes for one
// update ID (stage re-wait consumption).
func (w *Waiters) TakeBufferedOutcomes(updateID string) []UpdateOutcome {
	w.mu.Lock()
	defer w.mu.Unlock()
	outcomes := w.bufferedOutcomes[updateID]
	delete(w.bufferedOutcomes, updateID)
	return outcomes
}

// RegisterUpdateWaiter installs the one-shot waiter for an
// update ID (duplicate registration is invalid).
func (s *Service) RegisterUpdateWaiter(updateID string) (chan UpdateOutcome, error) {
	waiter, err := s.waiters.RegisterUpdate(updateID)
	if err != nil {
		return nil, ErrInvalidUpdate
	}
	return waiter, nil
}

// UnregisterUpdateWaiter drops an update waiter.
func (s *Service) UnregisterUpdateWaiter(updateID string) {
	s.waiters.UnregisterUpdate(updateID)
}

// WakeUpdate delivers one outcome to the registered waiter,
// or buffers it when the caller is between stages (accepted
// re-wait): a confirmed stage is never lost.
func (s *Service) WakeUpdate(updateID string, outcome *UpdateOutcome) {
	s.waiters.WakeUpdate(updateID, outcome)
}

// TakeBufferedOutcomes drains buffered outcomes for one
// update ID (stage re-wait consumption).
func (s *Service) TakeBufferedOutcomes(updateID string) []UpdateOutcome {
	return s.waiters.TakeBufferedOutcomes(updateID)
}
