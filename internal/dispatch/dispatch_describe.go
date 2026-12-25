package dispatch

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// DescribeTaskQueue returns one queue's stats core (Q02) through
// the engine's stats port in one transaction.
func (s *Service) DescribeTaskQueue(ctx context.Context, in execution.DescribeQueueRequest) (execution.QueueDescription, error) {
	if ctx == nil {
		return execution.QueueDescription{}, persistence.ErrNilContext
	}
	desc, err := s.stats.DescribeTaskQueue(ctx, in)
	if err != nil {
		return execution.QueueDescription{}, fmt.Errorf("dispatch: describe task queue: %w", err)
	}
	return desc, nil
}
