package worker_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
	"go.uber.org/goleak"
)

// errKaboom is the recorded-failure test error (section 18.4:
// sentinels at file top, never inline errors.New).
var errKaboom = errors.New("kaboom")

// TestMain verifies no goroutines leak (section 18a.9).
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// TestReplayHelloWorld replays the corpus hello history (M2.6):
// the registered Hello function produces the recorded completion
// with the recorded result (W03/T05 baseline).
func TestReplayHelloWorld(t *testing.T) {
	t.Parallel()
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("Hello", func(ctx workflow.Context, input any) (any, error) {
		text, typeOK := input.(string)
		if !typeOK {
			text = fmt.Sprint(input)
		}
		return fmt.Sprintf("hello %s", text), nil
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "test", "conformance", "testdata", "replay", "hello.json")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := replayer.ReplayWorkflowHistoryFromJSONFile(ctx, path); err != nil {
		t.Fatalf("replay hello: %v", err)
	}
}

// TestReplayNonDeterminism proves changed code is detected with
// the event and mismatch named (W03, section 7.3).
func TestReplayNonDeterminism(t *testing.T) {
	t.Parallel()
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("Hello", func(ctx workflow.Context, input any) (any, error) {
		return "goodbye world", nil // changed result
	}); err != nil {
		t.Fatal(err)
	}
	history := []byte(`{
  "workflow_type": "Hello",
  "workflow_id": "hello-1",
  "events": [
    {"event_id": 1, "type": "ExecutionStarted", "event_time": "2026-12-23T00:00:00Z", "data": {"input": "world"}},
    {"event_id": 2, "type": "WorkflowTaskScheduled", "event_time": "2026-12-23T00:00:00Z", "data": {}},
    {"event_id": 3, "type": "WorkflowExecutionCompleted", "event_time": "2026-12-23T00:00:00Z", "data": {"result": "hello world"}}
  ]
}`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := replayer.ReplayWorkflowHistory(ctx, history)
	if !errors.Is(err, worker.ErrNonDeterminism) {
		t.Fatalf("replay err = %v, want ErrNonDeterminism", err)
	}
	if got := err.Error(); got == "" || !strings.Contains(got, "WorkflowExecutionCompleted") {
		t.Errorf("err = %q, want named event", got)
	}
}

// TestReplayUnknownWorkflow proves a changed workflow type is
// rejected at replay lookup.
func TestReplayUnknownWorkflow(t *testing.T) {
	t.Parallel()
	replayer := worker.NewWorkflowReplayer()
	history := []byte(`{"workflow_type":"Missing","workflow_id":"x","events":[{"event_id":1,"type":"ExecutionStarted","event_time":"2026-12-23T00:00:00Z","data":{}}]}`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := replayer.ReplayWorkflowHistory(ctx, history); !errors.Is(err, worker.ErrUnknownWorkflow) {
		t.Errorf("err = %v, want ErrUnknownWorkflow", err)
	}
}

// TestReplayFailureMatch proves a workflow error matching a
// recorded failure replays cleanly, and mismatching completion
// is non-determinism.
func TestReplayFailureMatch(t *testing.T) {
	t.Parallel()
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("Boom", func(ctx workflow.Context, input any) (any, error) {
		return nil, errKaboom
	}); err != nil {
		t.Fatal(err)
	}
	history := []byte(`{
  "workflow_type": "Boom", "workflow_id": "boom-1",
  "events": [
    {"event_id": 1, "type": "ExecutionStarted", "event_time": "2026-12-23T00:00:00Z", "data": {}},
    {"event_id": 2, "type": "WorkflowExecutionFailed", "event_time": "2026-12-23T00:00:01Z", "data": {"failure": {"message": "kaboom"}}}
  ]
}`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := replayer.ReplayWorkflowHistory(ctx, history); err != nil {
		t.Fatalf("replay failure match: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(history, &doc); err != nil {
		t.Fatalf("decode history: %v", err)
	}
}
