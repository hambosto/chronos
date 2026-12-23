package execution

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"
)

// RebuildMutableState replays history into mutable state (I2). The
// rebuild folds event attributes into the persisted shape: request_id,
// input, identity and headers come from ExecutionStarted; later
// events are recorded by id/type for verify parity. Full transition
// folding lands with the workflow-task engine (M2.2).
func RebuildMutableState(ctx context.Context, store Store, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID) ([]byte, error) {
	events, err := store.History(ctx, now, namespaceID, workflowID, runID, 1, 100000)
	if err != nil {
		return nil, err
	}
	folded := make([]any, 0, len(events))
	state := map[string]any{
		"request_id": nil,
		"events":     folded,
	}
	for _, event := range events {
		var attrs map[string]any
		if err := json.Unmarshal(event.Data, &attrs); err != nil {
			return nil, fmt.Errorf("execution: decode event %d: %w", event.EventID, err)
		}
		if event.Type == "ExecutionStarted" {
			if v, ok := attrs["identity"]; ok {
				state["identity"] = v
			}
			if v, ok := attrs["input"]; ok {
				state["input"] = v
			}
			if v, ok := attrs["request_id"]; ok {
				state["request_id"] = v
			}
			if v, ok := attrs["headers"]; ok {
				state["headers"] = v
			}
		}
		folded = append(folded, map[string]any{
			"id": event.EventID, "type": event.Type,
		})
	}
	state["events"] = folded
	encoded, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("execution: marshal rebuilt: %w", err)
	}
	return encoded, nil
}
