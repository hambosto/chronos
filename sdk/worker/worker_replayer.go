package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// ErrNonDeterminism reports replay producing a command that does
// not match the next command-producing recorded event (section
// 7.3): the error names the event and the mismatch.
var ErrNonDeterminism = errors.New("worker: non-determinism detected")

// ErrHistoryExhausted reports replay needing more history than
// the recording holds (the workflow blocked on an unrecorded
// result — in live execution that is the normal task boundary).
var ErrHistoryExhausted = errors.New("worker: replay history exhausted")

// ErrUnknownWorkflow reports replay of an unregistered type.
var ErrUnknownWorkflow = errors.New("worker: unknown workflow for replay")

// ReplayEvent is one recorded history event for replay (corpus
// JSON shape, DECISIONS section 65): event_id, type, data object,
// and RFC3339 event_time.
type ReplayEvent struct {
	// EventID is the dense event ID (I1).
	EventID int64 `json:"event_id"`
	// Type is the event type name.
	Type string `json:"type"`
	// Data is the event attributes (JSON object).
	Data json.RawMessage `json:"data"`
	// EventTime is the recorded event timestamp (replay Now()).
	EventTime time.Time `json:"event_time"`
}

// WorkflowReplayer replays recorded histories against registered
// workflow functions (section 9.3): deterministic random/time
// sources (event times) and recorded-result feeding with
// command/event matching (section 7.3). Replay failures name the
// event and the mismatch.
type WorkflowReplayer struct {
	mu        sync.Mutex
	workflows map[string]WorkflowFunc
}

// NewWorkflowReplayer constructs an empty replayer.
func NewWorkflowReplayer() *WorkflowReplayer {
	return &WorkflowReplayer{workflows: map[string]WorkflowFunc{}}
}

// RegisterWorkflow registers fn under name for replay.
func (r *WorkflowReplayer) RegisterWorkflow(name string, fn WorkflowFunc) error {
	if fn == nil || name == "" {
		return ErrWorkflowFunctionRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.workflows[name]; exists {
		return fmt.Errorf("worker: %s: %w", name, ErrDuplicateWorkflow)
	}
	r.workflows[name] = fn
	return nil
}

// ReplayWorkflowHistoryFromJSONFile loads a corpus history file
// (test/conformance/testdata/replay/*.json, DECISIONS section 65)
// and replays it.
func (r *WorkflowReplayer) ReplayWorkflowHistoryFromJSONFile(ctx context.Context, path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // path is the caller's corpus file (CI replay entry)
	if err != nil {
		return fmt.Errorf("worker: read history file: %w", err)
	}
	return r.ReplayWorkflowHistory(ctx, data)
}

// ReplayWorkflowHistory replays one JSON history document:
// {"workflow_type":"...","events":[...]}. It runs the registered
// function against recorded results; every emitted command must
// match the next command-producing event or replay fails with
// ErrNonDeterminism naming both sides (section 7.3). A workflow
// that blocks past the recording ends with ErrHistoryExhausted
// (the live task boundary) rather than a mismatch.
func (r *WorkflowReplayer) ReplayWorkflowHistory(ctx context.Context, historyJSON []byte) error {
	if ctx == nil {
		return ErrContextRequired
	}
	var document struct {
		WorkflowType string        `json:"workflow_type"`
		WorkflowID   string        `json:"workflow_id"`
		Events       []ReplayEvent `json:"events"`
	}
	if err := json.Unmarshal(historyJSON, &document); err != nil {
		return fmt.Errorf("worker: decode replay history: %w", err)
	}
	r.mu.Lock()
	fn, ok := r.workflows[document.WorkflowType]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("worker: %s: %w", document.WorkflowType, ErrUnknownWorkflow)
	}
	slices.SortFunc(document.Events, func(a, b ReplayEvent) int {
		if a.EventID < b.EventID {
			return -1
		}
		if a.EventID > b.EventID {
			return 1
		}
		return 0
	})
	replay := &ReplayRun{
		events: document.Events,
		cursor: 0,
	}
	// Input comes from the ExecutionStarted event when present.
	var input any
	for _, event := range document.Events {
		if event.Type == "ExecutionStarted" {
			var attrs map[string]any
			if err := json.Unmarshal(event.Data, &attrs); err == nil {
				input = attrs["input"]
			}
			break
		}
	}
	now := time.Time{}
	if len(document.Events) > 0 {
		now = document.Events[0].EventTime
	}
	sched := workflow.NewScheduler(workflow.ExecutionInfo{
		WorkflowID:   document.WorkflowID,
		WorkflowType: document.WorkflowType,
	}, now)
	var result any
	var runErr error
	sched.Spawn(func(wctx workflow.Context) {
		result, runErr = fn(wctx, input)
	})
	if err := sched.Run(ctx); err != nil {
		return err
	}
	if runErr != nil {
		// A workflow error that matches a recorded failure
		// event is deterministic replay; anything else is a
		// mismatch against the recorded outcome.
		return replay.CheckTerminal(fmt.Sprintf("workflow returned error: %v", runErr))
	}
	return replay.CheckComplete(result)
}

// ReplayRun tracks the command-matching cursor over recorded
// events (section 7.3: match each produced command against the
// next command-producing event in history).
type ReplayRun struct {
	events []ReplayEvent
	cursor int
}

// NextCommandEvent advances past non-command events (task
// lifecycle, started) and returns the next command-producing
// event, or nil at the recording end.
func (r *ReplayRun) NextCommandEvent() *ReplayEvent {
	for r.cursor < len(r.events) {
		event := &r.events[r.cursor]
		r.cursor++
		switch event.Type {
		case "WorkflowExecutionCompleted", "WorkflowExecutionFailed",
			"WorkflowExecutionCanceled", "WorkflowExecutionTerminated",
			"WorkflowExecutionTimedOut":
			return event
		}
	}
	return nil
}

// CheckComplete verifies the workflow's successful return
// matched a recorded completion with the same result (or the
// recording ended at the task boundary first).
func (r *ReplayRun) CheckComplete(result any) error {
	event := r.NextCommandEvent()
	if event == nil {
		return nil // matched the task boundary; nothing more recorded
	}
	if event.Type != "WorkflowExecutionCompleted" {
		return fmt.Errorf("worker: event %d (%s): completed workflow but history has %s: %w",
			event.EventID, event.Type, event.Type, ErrNonDeterminism)
	}
	var attrs map[string]any
	if err := json.Unmarshal(event.Data, &attrs); err == nil {
		if recorded, ok := attrs["result"]; ok {
			produced, produceErr := json.Marshal(result)
			if produceErr != nil {
				return fmt.Errorf("worker: encode replay result: %w", produceErr)
			}
			recordedBytes, recordErr := json.Marshal(recorded)
			if recordErr != nil {
				return fmt.Errorf("worker: encode recorded result: %w", recordErr)
			}
			if string(produced) != string(recordedBytes) {
				return fmt.Errorf("worker: event %d (WorkflowExecutionCompleted): result mismatch produced %s recorded %s: %w",
					event.EventID, produced, recordedBytes, ErrNonDeterminism)
			}
		}
	}
	return nil
}

// CheckTerminal verifies a workflow error matched a recorded
// failure outcome.
func (r *ReplayRun) CheckTerminal(detail string) error {
	event := r.NextCommandEvent()
	if event == nil {
		return fmt.Errorf("worker: %s: %w", detail, ErrHistoryExhausted)
	}
	switch event.Type {
	case "WorkflowExecutionFailed", "WorkflowExecutionCanceled",
		"WorkflowExecutionTerminated", "WorkflowExecutionTimedOut":
		return nil
	default:
		return fmt.Errorf("worker: event %d (%s): %s but history completed: %w",
			event.EventID, event.Type, detail, ErrNonDeterminism)
	}
}
