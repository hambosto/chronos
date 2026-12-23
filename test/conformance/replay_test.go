//go:build integration

package conformance_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W03_T05_replay proves deterministic replay
// (M2.6, W03/T05): a hello workflow completes end-to-end through
// the real server+SDK worker, its recorded history replays with
// identical commands, the pinned corpus file replays, and
// changed code (result/type) is detected as non-determinism
// naming the event (section 7.3).
func TestConformance_W03_T05_replay(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close probe listener: %v", err)
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     addr,
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	go func() { _ = server.Run(ctx) }()
	admin := server.Administration()
	suffix := time.Now().Format("150405.000000")
	nsName := "replay-ns-" + suffix
	if _, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name: nsName, RetentionSeconds: 259200,
	}); err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	auth := server.Authentication()
	_, plaintext, err := auth.Mint(ctx, authentication.MintRequest{
		Name: "replay-test-" + suffix, Role: authentication.RoleAdmin,
		Namespaces: []string{nsName},
	})
	if err != nil {
		t.Fatalf("mint api key: %v", err)
	}
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl, err := sdkclient.New(sdkclient.Options{
		Host: addr, Namespace: nsName, APIKey: plaintext, Identity: "replay-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()
	w, err := worker.New(cl, "replay-queue", worker.Options{Identity: "replay-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("Hello", func(wctx workflow.Context, input any) (any, error) {
		text, _ := input.(string)
		return fmt.Sprintf("hello %s", text), nil
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	workerDone := make(chan error, 1)
	go func() { workerDone <- w.Run(ctx) }()
	defer func() {
		w.Stop()
		select {
		case <-workerDone:
		case <-time.After(10 * time.Second):
			t.Error("worker did not stop")
		}
	}()
	handle, err := cl.ExecuteWorkflow(ctx, sdkclient.WorkflowOptions{
		ID: "hello-replay", TaskQueue: "replay-queue", WorkflowType: "Hello",
		Args: []any{"world"}, RequestID: "hello-replay-req",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("get: %v", err)
	}
	if result != "hello world" {
		t.Errorf("result = %q, want %q", result, "hello world")
	}
	// Recorded history replays with identical commands (W03):
	// export the live history, replay it through a fresh
	// replayer, and require a clean match.
	history, err := cl.GetHistory(ctx, "hello-replay")
	if err != nil {
		t.Fatalf("get history: %v", err)
	}
	doc := map[string]any{
		"workflow_type": "Hello",
		"workflow_id":   "hello-replay",
		"events":        []map[string]any{},
	}
	events := doc["events"].([]map[string]any)
	for _, event := range history {
		eventDoc := map[string]any{
			"event_id": event.EventID, "type": event.Type,
			"event_time": time.Unix(0, 0).UTC().Format(time.RFC3339),
		}
		var data any
		if err := json.Unmarshal(event.Data.Data, &data); err != nil {
			t.Fatalf("decode history event %d: %v", event.EventID, err)
		}
		eventDoc["data"] = data
		events = append(events, eventDoc)
	}
	doc["events"] = events
	docBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("Hello", func(wctx workflow.Context, input any) (any, error) {
		text, _ := input.(string)
		return fmt.Sprintf("hello %s", text), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := replayer.ReplayWorkflowHistory(ctx, docBytes); err != nil {
		t.Fatalf("replay recorded history: %v", err)
	}
	// Corpus baseline (T05): the pinned file replays cleanly.
	corpusPath := filepath.Join("testdata", "replay", "hello.json")
	if err := replayer.ReplayWorkflowHistoryFromJSONFile(ctx, corpusPath); err != nil {
		t.Fatalf("replay corpus hello: %v", err)
	}
	// Changed result is non-determinism naming the event (W03).
	changed := worker.NewWorkflowReplayer()
	if err := changed.RegisterWorkflow("Hello", func(wctx workflow.Context, input any) (any, error) {
		return "changed result", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := changed.ReplayWorkflowHistoryFromJSONFile(ctx, corpusPath); !errors.Is(err, worker.ErrNonDeterminism) {
		t.Errorf("changed replay err = %v, want ErrNonDeterminism", err)
	}
	// Unknown type is rejected (W03 changed activity/workflow type
	// detection surface at M2.6; activity commands land M3).
	unknown := []byte(`{"workflow_type":"Nope","workflow_id":"x","events":[{"event_id":1,"type":"ExecutionStarted","event_time":"2026-12-23T00:00:00Z","data":{}}]}`)
	if err := replayer.ReplayWorkflowHistory(ctx, unknown); !errors.Is(err, worker.ErrUnknownWorkflow) {
		t.Errorf("unknown replay err = %v, want ErrUnknownWorkflow", err)
	}
}
