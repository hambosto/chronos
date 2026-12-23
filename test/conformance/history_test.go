//go:build integration

package conformance_test

import (
	"context"
	"encoding/json"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_I1I2I7_history proves append-only dense history,
// mutable-state rebuild equality, and closed-execution immutability
// (M1.7).
func TestConformance_I1I2I7_history(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now() // test seed timestamp (DECISIONS section 60)
	suffix := now.Format("150405.000000")
	nsName := "hist-ns-" + suffix
	nsID, err := server.Administration().RegisterNamespace(ctx, now, nsName, 3, false, "", nil)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	engine := server.Engine()
	runID, err := engine.StartWorkflow(ctx, execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "hist-wf",
		WorkflowType: "T", TaskQueue: "q", Now: now, Input: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	// Dense appends 3,4,5 via the execution service.
	for i := int64(3); i <= 5; i++ {
		data, _ := json.Marshal(map[string]any{"n": i})
		if err := engine.AppendEvents(ctx, now, nsID, "hist-wf", runID, []execution.AppendEvent{{
			EventID: i, Type: "WorkflowTaskStarted", Data: data,
		}}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	hist, err := engine.GetHistory(ctx, now, nsID, "hist-wf", runID, 1, 100)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(hist) != 5 {
		t.Fatalf("history len = %d, want 5", len(hist))
	}
	for i, ev := range hist {
		if ev.EventID != int64(i+1) {
			t.Errorf("event %d id = %d, want dense %d", i, ev.EventID, i+1)
		}
	}
	// Gap append is rejected (dense invariant).
	data, _ := json.Marshal(map[string]any{"n": 99})
	if err := engine.AppendEvents(ctx, now, nsID, "hist-wf", runID, []execution.AppendEvent{{
		EventID: 99, Type: "WorkflowTaskStarted", Data: data,
	}}); err == nil {
		t.Error("gap append must be rejected")
	}
	// Rebuild equals persisted mutable state.
	if err := engine.VerifyMutableState(ctx, now, nsID, "hist-wf", runID); err != nil {
		t.Errorf("verify: %v", err)
	}
	// Describe returns dense history length.
	desc, err := engine.DescribeWorkflow(ctx, now, nsID, "hist-wf", runID)
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if desc.HistoryLength != 5 || desc.NextEventID != 6 {
		t.Errorf("describe = %+v, want history 5 next 6", desc)
	}
	// Property phase (I1/I2): seeded-random batches keep history
	// dense, rebuild-equal, and gap appends always rejected.
	rng := rand.New(rand.NewSource(42))
	eventTypes := []string{"WorkflowTaskStarted", "ActivityScheduled", "TimerStarted", "SignalReceived"}
	nextID := int64(6)
	for batch := 0; batch < 25; batch++ {
		size := 1 + rng.Intn(3)
		events := make([]execution.AppendEvent, 0, size)
		for i := 0; i < size; i++ {
			payload, _ := json.Marshal(map[string]any{"batch": batch, "seq": i})
			events = append(events, execution.AppendEvent{
				EventID: nextID, Type: eventTypes[rng.Intn(len(eventTypes))], Data: payload,
			})
			nextID++
		}
		if err := engine.AppendEvents(ctx, now, nsID, "hist-wf", runID, events); err != nil {
			t.Fatalf("property batch %d append: %v", batch, err)
		}
		if err := engine.VerifyMutableState(ctx, now, nsID, "hist-wf", runID); err != nil {
			t.Fatalf("property batch %d verify: %v", batch, err)
		}
		if rng.Intn(2) == 0 {
			gapData, _ := json.Marshal(map[string]any{"gap": batch})
			if err := engine.AppendEvents(ctx, now, nsID, "hist-wf", runID, []execution.AppendEvent{{
				EventID: nextID + 5, Type: "WorkflowTaskStarted", Data: gapData,
			}}); err == nil {
				t.Fatalf("property batch %d: gap append must be rejected", batch)
			}
		}
	}
	full, err := engine.GetHistory(ctx, now, nsID, "hist-wf", runID, 1, 1000)
	if err != nil {
		t.Fatalf("property history: %v", err)
	}
	if int64(len(full)) != nextID-1 {
		t.Fatalf("property history len = %d, want %d", len(full), nextID-1)
	}
	for i, ev := range full {
		if ev.EventID != int64(i+1) {
			t.Fatalf("property history event %d id = %d, want dense %d", i, ev.EventID, i+1)
		}
	}
	// Close then append must fail (I7 immutability).
	if err := engine.CloseExecution(ctx, now, nsID, "hist-wf", runID, "completed"); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := engine.AppendEvents(ctx, now, nsID, "hist-wf", runID, []execution.AppendEvent{{
		EventID: nextID, Type: "WorkflowTaskStarted", Data: data,
	}}); err == nil {
		t.Error("append after close must fail (I7)")
	}
}
