//go:build integration

package conformance_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_W06_update_validation proves update input
// validation at the engine boundary (part of W06): an empty
// update name is rejected with ErrInvalidUpdate before any
// history write.
func TestConformance_W06_update_validation(t *testing.T) {
	t.Parallel()
	h := NewHarness(t, "")
	ctx := h.Context()
	engine := h.Server().Engine()
	if _, err := engine.UpdateWorkflow(ctx, &execution.UpdateRequest{
		NamespaceID: h.NamespaceID(),
		WorkflowID:  "wf-uraw",
		Name:        "",
		UpdateID:    "x",
	}); !errors.Is(err, execution.ErrInvalidUpdate) {
		t.Errorf("update empty name err = %v, want ErrInvalidUpdate", err)
	}
}
