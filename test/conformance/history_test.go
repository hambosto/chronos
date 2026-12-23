//go:build integration

package conformance_test

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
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
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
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
	defer func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	suffix := now.Format("150405.000000")
	nsName := "hist-ns-" + suffix
	nsID, err := server.Administration().RegisterNamespace(ctx, administration.RegisterRequest{
		Name: nsName, RetentionSeconds: 259200,
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	engine := server.Engine()
	runID := uuid.NewV7()
	key := execution.Key{NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID}
	if _, err := engine.StartWorkflow(ctx, execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "hist-wf",
		WorkflowType: "T", TaskQueue: "q", RunID: runID, Input: []byte("{}"),
	}); err != nil {
		t.Fatalf("start: %v", err)
	}
	// Dense appends 3,4,5 via the execution service.
	for i := int64(3); i <= 5; i++ {
		payload, _ := json.Marshal(map[string]any{"n": i})
		if err := engine.AppendEvents(ctx, execution.AppendRequest{
			NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
			Events: []execution.AppendEvent{{EventID: i, Type: "WorkflowTaskStarted", Data: payload}},
		}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	hist, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID, FromEventID: 1, Limit: 100,
	})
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
	// Gap append is rejected with the density sentinel (I1).
	{
		payload, _ := json.Marshal(map[string]any{"n": 99})
		err := engine.AppendEvents(ctx, execution.AppendRequest{
			NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
			Events: []execution.AppendEvent{{EventID: 99, Type: "WorkflowTaskStarted", Data: payload}},
		})
		if !errors.Is(err, execution.ErrHistoryGap) {
			t.Errorf("gap append err = %v, want ErrHistoryGap", err)
		}
	}
	// Rebuild equals persisted mutable state (I2).
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
	}); err != nil {
		t.Errorf("verify: %v", err)
	}
	_ = key
	// Describe returns dense history length.
	desc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
	})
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
		if err := engine.AppendEvents(ctx, execution.AppendRequest{
			NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID, Events: events,
		}); err != nil {
			t.Fatalf("property batch %d append: %v", batch, err)
		}
		if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
			NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
		}); err != nil {
			t.Fatalf("property batch %d verify: %v", batch, err)
		}
		if rng.Intn(2) == 0 {
			payload, _ := json.Marshal(map[string]any{"gap": batch})
			err := engine.AppendEvents(ctx, execution.AppendRequest{
				NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
				Events: []execution.AppendEvent{{EventID: nextID + 5, Type: "WorkflowTaskStarted", Data: payload}},
			})
			if !errors.Is(err, execution.ErrHistoryGap) {
				t.Fatalf("property batch %d: gap err = %v, want ErrHistoryGap", batch, err)
			}
		}
	}
	full, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID, FromEventID: 1, Limit: 1000,
	})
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
	// Close then append must fail with the closed sentinel (I7), and
	// describe reads back closed/completed with the terminal event.
	if err := engine.CloseExecution(ctx, execution.CloseRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID, Status: "completed",
	}); err != nil {
		t.Fatalf("close: %v", err)
	}
	{
		payload, _ := json.Marshal(map[string]any{"n": nextID})
		err := engine.AppendEvents(ctx, execution.AppendRequest{
			NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
			Events: []execution.AppendEvent{{EventID: nextID, Type: "WorkflowTaskStarted", Data: payload}},
		})
		if !errors.Is(err, execution.ErrExecutionClosed) {
			t.Errorf("append after close err = %v, want ErrExecutionClosed", err)
		}
	}
	closedDesc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
	})
	if err != nil {
		t.Fatalf("describe closed: %v", err)
	}
	if closedDesc.State != "closed" || closedDesc.Status != "completed" {
		t.Errorf("closed describe = %+v, want closed/completed", closedDesc)
	}
	if closedDesc.HistoryLength != nextID {
		t.Errorf("closed history length = %d, want %d (incl. terminal event)", closedDesc.HistoryLength, nextID)
	}
	// Verify still passes on the closed run (fold includes terminal).
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID, WorkflowID: "hist-wf", RunID: runID,
	}); err != nil {
		t.Errorf("verify closed: %v", err)
	}
}
