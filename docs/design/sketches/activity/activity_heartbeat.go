package activity

import (
	"context"
)

// RecordHeartbeat durably records heartbeat details for this attempt.
func RecordHeartbeat(ctx context.Context, details ...any) error { return nil }

// HasHeartbeatDetails reports whether details were recorded.
func HasHeartbeatDetails(ctx context.Context) bool { return false }

// HeartbeatDetails returns the last recorded heartbeat details.
func HeartbeatDetails(ctx context.Context) []any { return []any{} }
