package workflow

import (
	"encoding/json/v2"
	"errors"
	"fmt"
)

// ErrReservedAttributeKey reports an upsert of the reserved
// ChangeVersions key (VersionGate-maintained only).
var ErrReservedAttributeKey = errors.New("workflow: reserved attribute key cannot be set")

// IndexedAttributesAttrKey is the UpsertIndexedAttributes
// command payload key (Appendix D.1).
const IndexedAttributesAttrKey = "indexed_attributes"

// UpsertAnnotations merges annotations into the workflow's
// annotation set (section 7.6): an empty value deletes the
// key. The server appends AnnotationsModified and updates
// the catalog in the same transaction. On replay the
// recorded event is consumed positionally and nothing is
// re-emitted (§7.3 — re-emitting inflated history each task).
func UpsertAnnotations(ctx Context, annotations map[string]string) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	sched := scope.sched
	if sched.annotationIndex < len(sched.recordedAnnotations) {
		sched.annotationIndex++
		return nil
	}
	return sched.EmitAttributeCommand("ModifyAnnotations", map[string]any{"annotations": annotations})
}

// UpsertIndexedAttributes upserts typed indexed attributes
// (section 7.6): the server validates registration, types
// and limits (Appendix A/E) and fails the task on violation
// without mutating the catalog. Replay consumes the recorded
// event positionally without re-emitting (§7.3).
func UpsertIndexedAttributes(ctx Context, attributes map[string]any) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	// Reserved-key guard (upstream TemporalChangeVersion
	// reserved, workflow.go:2073-2074): ChangeVersions is
	// maintained by VersionGate only.
	if _, reserved := attributes[ChangeVersionsAttrKey]; reserved {
		return fmt.Errorf("workflow: %s is a reserved key that cannot be set, please use other key: %w", ChangeVersionsAttrKey, ErrReservedAttributeKey)
	}
	sched := scope.sched
	if sched.indexedIndex < len(sched.recordedIndexed) {
		sched.indexedIndex++
		return nil
	}
	return sched.EmitAttributeCommand("UpsertIndexedAttributes", map[string]any{IndexedAttributesAttrKey: attributes})
}

// EmitAttributeCommand encodes and appends one attribute
// command deterministically (§7.3 shared encoding).
func (s *Scheduler) EmitAttributeCommand(kind string, attrs map[string]any) error {
	encoded, err := s.EncodeAttributeCommand(kind, attrs)
	if err != nil {
		return err
	}
	s.commands = append(s.commands, Command{
		Kind:  kind,
		Attrs: encoded,
	})
	return nil
}

// EncodeAttributeCommand encodes one attribute command's
// attributes deterministically (§7.3 shared encoding).
func (s *Scheduler) EncodeAttributeCommand(_ string, attrs map[string]any) ([]byte, error) {
	encoded, err := json.Marshal(attrs, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("workflow: encode attribute command: %w", err)
	}
	return encoded, nil
}
