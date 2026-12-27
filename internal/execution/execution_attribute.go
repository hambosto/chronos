package execution

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// IsBuiltinAttribute reports whether name is a built-in
// catalog attribute: system-owned and rejected as a workflow
// upsert target (section 7.11).
func (s *Service) IsBuiltinAttribute(name string) bool {
	switch name {
	case "WorkflowId", "RunId", "WorkflowType",
		"TaskQueue", "ExecutionStatus", "CloseTime",
		"StartTime", "ExecutionTime", "HistoryLength",
		"HistorySizeBytes", "StateTransitionCount",
		"ParentWorkflowId", "ParentRunId",
		"RootWorkflowId", "RootRunId",
		"BuildId", "ReleaseName", ChangeVersionsAttribute:
		return true
	default:
		return false
	}
}

// AnnotationAttributes decodes one ModifyAnnotations
// command (Appendix D.1: merged upserts; empty deletes).
func (c *Command) AnnotationAttributes() (map[string]string, error) {
	if len(c.Result) == 0 {
		return nil, fmt.Errorf("execution: %w: BadModifyAnnotationsAttributes: empty attributes", ErrInvalidCommand)
	}
	var attrs struct {
		Annotations map[string]string `json:"annotations"`
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return nil, fmt.Errorf("execution: BadModifyAnnotationsAttributes: %w: %w", ErrInvalidCommand, err)
	}
	if len(attrs.Annotations) == 0 {
		return nil, fmt.Errorf("execution: %w: BadModifyAnnotationsAttributes: no annotations", ErrInvalidCommand)
	}
	total := 0
	for key, value := range attrs.Annotations {
		if key == "" {
			return nil, fmt.Errorf("execution: %w: BadModifyAnnotationsAttributes: empty key", ErrInvalidCommand)
		}
		total += len(key) + len(value)
		if len(key) > 1024 || len(value) > 4096 {
			return nil, fmt.Errorf("execution: %w: BadModifyAnnotationsAttributes: oversized entry", ErrInvalidCommand)
		}
	}
	if total > 16<<10 {
		return nil, fmt.Errorf("execution: %w: BadModifyAnnotationsAttributes: annotations too large", ErrInvalidCommand)
	}
	return attrs.Annotations, nil
}

// IndexedAttributes decodes one UpsertIndexedAttributes
// command into typed values (Appendix D.1).
func (c *Command) IndexedAttributes() (map[string]any, error) {
	if len(c.Result) == 0 {
		return nil, fmt.Errorf("execution: %w: BadIndexedAttributes: empty attributes", ErrInvalidCommand)
	}
	var attrs struct {
		IndexedAttributes map[string]any `json:"indexed_attributes"`
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return nil, fmt.Errorf("execution: BadIndexedAttributes: %w: %w", ErrInvalidCommand, err)
	}
	if len(attrs.IndexedAttributes) == 0 {
		return nil, fmt.Errorf("execution: %w: BadIndexedAttributes: no attributes", ErrInvalidCommand)
	}
	return attrs.IndexedAttributes, nil
}

// ValidateIndexedUpsert checks one upsert batch against
// the namespace's registered definitions and the Appendix
// A size limits (section 7.6/7.11; DECISIONS section
// 73(7)): built-in names rejected, unregistered names
// rejected, per-type shapes enforced (Bool bool; Int
// integral number; Double number; Datetime RFC3339 string;
// Keyword/Text string within limits; KeywordList array of
// strings). Any failure aborts the whole completion.
func (s *Service) ValidateIndexedUpsert(ctx context.Context, txn CatalogStore, namespaceID uuid.UUID, upserts map[string]any) error {
	defs, err := txn.ListIndexedAttributeDefs(ctx, CatalogKey{NamespaceID: namespaceID})
	if err != nil {
		return fmt.Errorf("execution: list indexed attribute defs: %w", err)
	}
	registered := map[string]string{}
	for _, def := range defs {
		registered[def.Name] = def.Type
	}
	limits := settings.Defaults()
	total := 0
	for name, value := range upserts {
		// SDK-maintained reserved attribute (upstream
		// TemporalChangeVersion): VersionGate's first-record
		// upsert arrives here as a KeywordList of
		// "changeID-version" pairs without namespace
		// registration; validate its shape but accept it.
		// User workflow upserts of this key are rejected by the
		// SDK guard AND by IsBuiltinAttribute below for every
		// other name — ChangeVersions is the one exception the
		// SDK itself writes.
		if name == ChangeVersionsAttribute {
			encoded, merr := json.Marshal(value, json.Deterministic(true))
			if merr != nil {
				return fmt.Errorf("execution: %w: BadIndexedAttributes: %q unencodable", ErrInvalidCommand, name)
			}
			if len(encoded) > limits.IndexedValueBytes {
				return fmt.Errorf("execution: %w: BadIndexedAttributes: %q value too large", ErrInvalidCommand, name)
			}
			total += len(encoded) + len(name)
			if err := s.CheckIndexedType(name, "KeywordList", value, &limits); err != nil {
				return err
			}
			continue
		}
		if s.IsBuiltinAttribute(name) {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: built-in attribute %q is system-owned", ErrInvalidCommand, name)
		}
		attrType, known := registered[name]
		if !known {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: unregistered attribute %q", ErrInvalidCommand, name)
		}
		encoded, merr := json.Marshal(value, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q unencodable", ErrInvalidCommand, name)
		}
		if len(encoded) > limits.IndexedValueBytes {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q value too large", ErrInvalidCommand, name)
		}
		total += len(encoded) + len(name)
		if err := s.CheckIndexedType(name, attrType, value, &limits); err != nil {
			return err
		}
	}
	if total > limits.IndexedTotalBytes {
		return fmt.Errorf("execution: %w: BadIndexedAttributes: total size exceeds limit", ErrInvalidCommand)
	}
	return nil
}

// SyncCatalogAttributes rewrites the catalog annotation and
// indexed-attribute columns from mutable state when a batch
// touched them, inside the caller's transaction (section 7.6,
// X07: catalog rides the same commit as history). A missing
// catalog row is a no-op (the execution row is the record);
// other lock failures abort the completion. touchedAnnotations
// and touchedIndexed report whether the batch modified either
// family (the validated per-command maps' non-emptiness).
func (s *Service) SyncCatalogAttributes(
	ctx context.Context,
	txn CatalogStore,
	namespaceID uuid.UUID,
	runID uuid.UUID,
	mutable *MutableState,
	touchedAnnotations, touchedIndexed bool,
) error {
	if !touchedAnnotations && !touchedIndexed {
		return nil
	}
	key := CatalogKey{
		NamespaceID: namespaceID,
		RunID:       runID,
	}
	catalog, err := txn.LockCatalog(ctx, key)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock catalog for upsert: %w", err)
	}
	if touchedAnnotations {
		encoded, merr := json.Marshal(mutable.Annotations, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("execution: catalog annotations: %w", merr)
		}
		catalog.Annotations = encoded
	}
	if touchedIndexed {
		encoded, merr := json.Marshal(mutable.IndexedAttributes, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("execution: catalog indexed attributes: %w", merr)
		}
		catalog.IndexedAttributes = encoded
	}
	if err := txn.UpdateCatalog(ctx, &catalog); err != nil {
		return fmt.Errorf("execution: catalog upsert update: %w", err)
	}
	return nil
}

// CheckIndexedType validates one value against its
// registered type (section 7.11 limits).
func (s *Service) CheckIndexedType(name, attrType string, value any, limits *settings.Limits) error {
	switch attrType {
	case "Bool":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be Bool", ErrInvalidCommand, name)
		}
	case "Int":
		number, ok := value.(float64)
		if !ok || number != float64(int64(number)) {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be Int", ErrInvalidCommand, name)
		}
	case "Double":
		if _, ok := value.(float64); !ok {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be Double", ErrInvalidCommand, name)
		}
	case "Datetime":
		text, ok := value.(string)
		if !ok || !strings.Contains(text, "T") {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be Datetime", ErrInvalidCommand, name)
		}
	case "Keyword", "Text":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be string", ErrInvalidCommand, name)
		}
		if len([]rune(text)) > limits.IndexedStringChars {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q string too long", ErrInvalidCommand, name)
		}
	case "KeywordList":
		items, ok := value.([]any)
		if !ok {
			return fmt.Errorf("execution: %w: BadIndexedAttributes: %q must be KeywordList", ErrInvalidCommand, name)
		}
		for _, item := range items {
			text, isText := item.(string)
			if !isText {
				return fmt.Errorf("execution: %w: BadIndexedAttributes: %q entries must be strings", ErrInvalidCommand, name)
			}
			if len([]rune(text)) > limits.IndexedStringChars {
				return fmt.Errorf("execution: %w: BadIndexedAttributes: %q entry too long", ErrInvalidCommand, name)
			}
		}
	default:
		return fmt.Errorf("execution: %w: BadIndexedAttributes: %q unknown type %q", ErrInvalidCommand, name, attrType)
	}
	return nil
}
