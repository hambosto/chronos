package dispatch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// PollActivityTasks long-polls one activity task queue (section
// 7.4): same wait discipline as workflow polls — claim attempt
// first, then wakeup/sweep waits outside any transaction.
func (s *Service) PollActivityTasks(ctx context.Context, in PollRequest) (execution.ClaimedActivity, error) {
	if ctx == nil {
		return execution.ClaimedActivity{}, persistence.ErrNilContext
	}
	timeout := in.Timeout
	if timeout <= 0 || timeout > MaxPollTimeout {
		timeout = MaxPollTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if s.stats != nil && in.Identity != "" {
		if err := s.stats.RecordPoller(ctx, execution.PollerKey{
			NamespaceID: in.NamespaceID, Queue: in.Queue, Kind: "activity",
			Identity: in.Identity,
		}); err != nil {
			return execution.ClaimedActivity{}, err
		}
	}
	for {
		claimed, err := s.claimer.ClaimActivityTask(ctx, execution.ClaimRequest{
			NamespaceID: in.NamespaceID, Queue: in.Queue, Identity: in.Identity,
		})
		if err == nil {
			return claimed, nil
		}
		if !errors.Is(err, execution.ErrTaskNotAvailable) {
			return execution.ClaimedActivity{}, fmt.Errorf("dispatch: claim activity task: %w", err)
		}
		if ctx.Err() != nil {
			return execution.ClaimedActivity{}, ErrPollTimeout
		}
		waitCtx, waitCancel := context.WithTimeout(ctx, sweepInterval)
		if s.wakeup != nil {
			if err := s.wakeup.Wait(waitCtx); err != nil && ctx.Err() != nil {
				waitCancel()
				return execution.ClaimedActivity{}, ErrPollTimeout
			}
		} else {
			timer := time.NewTimer(sweepInterval)
			select {
			case <-waitCtx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		waitCancel()
		if ctx.Err() != nil {
			return execution.ClaimedActivity{}, ErrPollTimeout
		}
	}
}
