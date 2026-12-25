package workflow

import (
	"encoding/json/v2"
	"fmt"
)

// UpsertAnnotations merges annotations into the workflow's
// annotation set (section 7.6): an empty value deletes the
// key. The server appends AnnotationsModified and updates
// the catalog in the same transaction.
func UpsertAnnotations(ctx Context, annotations map[string]string) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	encoded, err := json.Marshal(map[string]any{"annotations": annotations}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("upsert annotations: %w", err)
	}
	scope.sched.commands = append(scope.sched.commands, Command{
		Kind:  "ModifyAnnotations",
		Attrs: encoded,
	})
	return nil
}

// UpsertIndexedAttributes upserts typed indexed attributes
// (section 7.6): the server validates registration, types
// and limits (Appendix A/E) and fails the task on violation
// without mutating the catalog.
func UpsertIndexedAttributes(ctx Context, attributes map[string]any) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	encoded, err := json.Marshal(map[string]any{"indexed_attributes": attributes}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("upsert indexed attributes: %w", err)
	}
	scope.sched.commands = append(scope.sched.commands, Command{
		Kind:  "UpsertIndexedAttributes",
		Attrs: encoded,
	})
	return nil
}
