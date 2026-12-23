package dispatch

import (
	"context"

	"github.com/hambosto/chronos/internal/execution"
)

// PollWorkflowTask is the gateway-facing poll surface (section
// 7.2 step 1): it delegates to Poll, which stamps the poller and
// claims inside the engine's transaction.
func (s *Service) PollWorkflowTask(ctx context.Context, in PollRequest) (execution.ClaimedTask, error) {
	return s.Poll(ctx, in)
}
