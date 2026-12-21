package queue

import (
	"chronos/design/sketches/internal/persistence"
	"chronos/design/sketches/internal/persistence/query"
	"time"
)

// queriesClaimParams maps the shared claim request onto the
// generated claim parameters. now is the database timestamp input
// (section 18.6) — adapters never read the application wall-clock.
func queryClaimParams(req persistence.ClaimRequest, now time.Time) query.ClaimWorkflowTaskParams {
	return query.ClaimWorkflowTaskParams{
		NamespaceID: req.NamespaceID,
		Queue:       req.Queue,
		Now:         now.UnixNano(),
		LimitCount:  req.Limit,
	}
}
