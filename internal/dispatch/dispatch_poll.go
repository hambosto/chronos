package dispatch

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// ErrPollTimeout reports a long-poll that elapsed with no task
// claimed (section 7.2 step 1: up to 60s). The wire layer maps it
// to an empty poll response; it is not a failed poll.
var ErrPollTimeout = errors.New("dispatch: poll timed out with no task")

// MaxPollTimeout caps one long-poll (section 7.2 step 1).
const MaxPollTimeout = 60 * time.Second

// MinPollTimeout floors one long-poll (section 8: caller
// deadline honoured within [2s, 60s]).
const MinPollTimeout = 2 * time.Second

// SweepInterval bounds wakeup latency when a notification is
// missed: the claim sweep re-attempts at this cadence regardless
// of LISTEN availability (section 3 fallback).
const SweepInterval = 500 * time.Millisecond

// PollRequest selects one long-poll (section 7.2 step 1). Timeout
// zero or negative means the 60s maximum; longer values clamp to
// the maximum.
type PollRequest struct {
	Queue       string
	Identity    string
	Timeout     time.Duration
	NamespaceID uuid.UUID
}

// Poll long-polls one workflow task queue: it attempts the claim
// transaction first, then waits outside any transaction on the
// wakeup (with bounded claim sweeps) until the timeout or ctx
// ends. A claimed task returns immediately; expiry with no task
// is ErrPollTimeout.
func (s *Service) Poll(ctx context.Context, req PollRequest) (execution.ClaimedTask, error) {
	if ctx == nil {
		return execution.ClaimedTask{}, persistence.ErrNilContext
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = MaxPollTimeout
	}
	if timeout < MinPollTimeout {
		timeout = MinPollTimeout
	}
	if timeout > MaxPollTimeout {
		timeout = MaxPollTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Stamp liveness before waiting so describe sees this poller
	// even on an empty poll (Q02); the stamp transaction is
	// short and outside any claim transaction.
	if s.stats != nil && req.Identity != "" {
		if err := s.stats.RecordPoller(ctx, &execution.PollerKey{
			NamespaceID: req.NamespaceID,
			Queue:       req.Queue,
			Kind:        "workflow",
			Identity:    req.Identity,
		}); err != nil {
			return execution.ClaimedTask{}, fmt.Errorf("dispatch: record workflow poller: %w", err)
		}
	}
	for {
		claimed, err := s.claimer.ClaimWorkflowTask(ctx, persistence.ClaimRequest{
			NamespaceID: req.NamespaceID,
			Queue:       req.Queue,
		})
		if err == nil {
			return claimed, nil
		}
		if !errors.Is(err, execution.ErrTaskNotAvailable) {
			return execution.ClaimedTask{}, fmt.Errorf("dispatch: claim workflow task: %w", err)
		}
		if ctx.Err() != nil {
			return execution.ClaimedTask{}, ErrPollTimeout
		}
		// Wait outside any transaction: wakeup notification, a
		// bounded sweep timer, or ctx end — never time.After in
		// this loop (timer stopped on every exit path).
		waitCtx, waitCancel := context.WithTimeout(ctx, SweepInterval)
		if s.wakeup != nil {
			if err := s.wakeup.Wait(waitCtx); err != nil && ctx.Err() != nil {
				waitCancel()
				return execution.ClaimedTask{}, ErrPollTimeout
			}
		} else {
			timer := time.NewTimer(SweepInterval)
			select {
			case <-waitCtx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		waitCancel()
		if ctx.Err() != nil {
			return execution.ClaimedTask{}, ErrPollTimeout
		}
	}
}
