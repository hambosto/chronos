package dispatch

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// DescribeRequest selects one task-queue describe (Q02, section
// 7.15 core: pollers, backlog, 30-second rates). Report flags
// (--disable-stats, --legacy-mode, config/reachability reports)
// and priority stats land with their owning tasks (Q12/Q02-full).
type DescribeRequest = execution.DescribeQueueRequest

// DescribeTaskQueue returns one queue's stats core (Q02) through
// the engine's stats port in one transaction.
func (s *Service) DescribeTaskQueue(ctx context.Context, in DescribeRequest) (execution.QueueDescription, error) {
	if ctx == nil {
		return execution.QueueDescription{}, persistence.ErrNilContext
	}
	desc, err := s.stats.DescribeTaskQueue(ctx, in)
	if err != nil {
		return execution.QueueDescription{}, fmt.Errorf("dispatch: describe task queue: %w", err)
	}
	return desc, nil
}
