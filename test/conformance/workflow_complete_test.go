//go:build integration

package conformance_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_M22_complete proves the workflow-task lifecycle
// (M2.2; invariants I3/I4/I6, section 7.2): ordered atomic command
// application, buffered events flushing in arrival order after
// WorkflowTaskCompleted, immediate reschedule, fail/timeout
// reschedule with later-starting-timeout extension after attempt
// 3, and stale token/db_version/attempt rejections.
func TestConformance_M22_complete(t *testing.T) {
	t.Parallel()
	h := NewHarness(t, "")
	ctx := h.Context()
	server := h.Server()
	engine := server.Engine()
	dispatcher := server.Dispatcher()
	nsName := h.Namespace()
	nsID := h.NamespaceID()

	// Buffered events seeded during the outstanding task
	// flush in arrival order (§65 mechanism; a closing task
	// fails UnhandledCommand per §73(3) instead of applying
	// its commands), then a clean completion's commands apply
	// in order (I4).
	runAOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-a",
		WorkflowType: "Order",
		TaskQueue:    "q-a",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-a",
	})
	if err != nil {
		t.Fatalf("start wf-a: %v", err)
	}
	claimA1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-a",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-a: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, &execution.BufferRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		RunID:       runAOutcome.RunID,
		EventType:   "ExecutionSignaled",
		Data:        []byte(`{"name":"first"}`),
	}); err != nil {
		t.Fatalf("buffer first: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, &execution.BufferRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		RunID:       runAOutcome.RunID,
		EventType:   "ExecutionSignaled",
		Data:        []byte(`{"name":"second"}`),
	}); err != nil {
		t.Fatalf("buffer second: %v", err)
	}
	// Completing a closing task with buffered signals fails
	// it UnhandledCommand (§7.2.6/7.6, DECISIONS §73(3)): the
	// buffered signals flush in arrival order after the
	// failure and a fresh task is scheduled instead of the
	// workflow closing.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimA1.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`{"ok":true}`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-a closing: %v", err)
	}
	eventsA1, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		RunID:       runAOutcome.RunID,
		FromEventID: 1,
		Limit:       100,
	})
	if err != nil {
		t.Fatalf("history wf-a after closing task: %v", err)
	}
	gotA1 := make([]string, 0, len(eventsA1))
	for _, event := range eventsA1 {
		gotA1 = append(gotA1, event.Type)
	}
	wantA1 := []string{
		"ExecutionStarted",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskFailed",
		"ExecutionSignaled",
		"ExecutionSignaled",
		"WorkflowTaskScheduled",
	}
	if len(gotA1) != len(wantA1) {
		t.Fatalf("wf-a closing history = %v, want %v", gotA1, wantA1)
	}
	for i := range wantA1 {
		if gotA1[i] != wantA1[i] {
			t.Errorf("wf-a closing event %d = %s, want %s (full %v)", i+1, gotA1[i], wantA1[i], gotA1)
		}
	}
	var failedAttrs struct {
		Cause string `json:"cause"`
	}
	if err := json.Unmarshal(eventsA1[3].Data, &failedAttrs); err != nil || failedAttrs.Cause != "UnhandledCommand" {
		t.Errorf("wf-a failure cause = %q (err %v), want UnhandledCommand", failedAttrs.Cause, err)
	}
	for i, wantName := range []string{
		"first",
		"second",
	} {
		var signalAttrs struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(eventsA1[4+i].Data, &signalAttrs); err != nil || signalAttrs.Name != wantName {
			t.Errorf("wf-a flushed signal %d name = %q (err %v), want %q", i, signalAttrs.Name, err, wantName)
		}
	}
	// New signals during the closing retry are BusyWorkflow.
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		Name:        "late",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrBusyWorkflow) {
		t.Errorf("signal during closing retry err = %v, want ErrBusyWorkflow", err)
	}
	claimA2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-a",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-a retry: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimA2.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`{"ok":true}`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-a retry: %v", err)
	}
	wantA := []string{
		"ExecutionStarted",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskFailed",
		"ExecutionSignaled",
		"ExecutionSignaled",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskCompleted",
		"ExecutionCompleted",
	}
	eventsA, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		RunID:       runAOutcome.RunID,
		FromEventID: 1,
		Limit:       100,
	})
	if err != nil {
		t.Fatalf("history wf-a: %v", err)
	}
	gotA := make([]string, 0, len(eventsA))
	for _, event := range eventsA {
		gotA = append(gotA, event.Type)
	}
	if len(gotA) != len(wantA) {
		t.Fatalf("wf-a history = %v, want %v", gotA, wantA)
	}
	for i := range wantA {
		if gotA[i] != wantA[i] {
			t.Errorf("wf-a event %d = %s, want %s (full %v)", i+1, gotA[i], wantA[i], gotA)
		}
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-a",
		RunID:       runAOutcome.RunID,
	}); err != nil {
		t.Errorf("wf-a verify (I2): %v", err)
	}
	// Double completion with the consumed token is stale (I6).
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimA1.Token,
	}); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("double complete err = %v, want ErrStaleToken", err)
	}

	// Empty (zero-command) completion with nothing flushed
	// does NOT reschedule (DECISIONS §73(4)): a task parked
	// on a future event waits until a signal schedules its
	// next task instead of spinning fresh attempts.
	runBOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-b",
		WorkflowType: "Order",
		TaskQueue:    "q-b",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-b",
	})
	if err != nil {
		t.Fatalf("start wf-b: %v", err)
	}
	claimB1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimB1.Token,
	}); err != nil {
		t.Fatalf("complete wf-b empty: %v", err)
	}
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     500 * time.Millisecond,
	}); !errors.Is(err, dispatch.ErrPollTimeout) {
		t.Errorf("poll q-b after empty completion err = %v, want ErrPollTimeout", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-b",
		Name:        "wake",
		Input:       []byte(`{}`),
	}); err != nil {
		t.Fatalf("signal wf-b wake: %v", err)
	}
	claimB2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b after signal: %v", err)
	}
	if claimB2.Attempt != 1 || claimB2.ScheduledEventID <= claimB1.ScheduledEventID {
		t.Errorf("wf-b signal task scheduled=%d attempt=%d, want > %d / 1",
			claimB2.ScheduledEventID, claimB2.Attempt, claimB1.ScheduledEventID)
	}

	// Fail on attempt 1 records WorkflowTaskFailed and
	// reschedules at attempt 2 (§7.2.6).
	if err := engine.FailWorkflowTask(ctx, execution.FailRequest{
		Token: claimB2.Token,
		Cause: "WorkerUnhandledFailure",
	}); err != nil {
		t.Fatalf("fail wf-b attempt 1: %v", err)
	}
	claimB3, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b attempt 2: %v", err)
	}
	if claimB3.Attempt != 2 {
		t.Errorf("wf-b after attempt-1 failure attempt = %d, want 2", claimB3.Attempt)
	}
	// Fail on attempt > 1 with a non-UnhandledCommand cause is
	// dropped (invalid argument, no event, §7.2.6); the task
	// times out instead and still reschedules.
	if err := engine.FailWorkflowTask(ctx, execution.FailRequest{
		Token: claimB3.Token,
		Cause: "WorkerUnhandledFailure",
	}); !errors.Is(err, execution.ErrWorkflowTaskAttemptDropped) {
		t.Errorf("fail wf-b attempt 2 err = %v, want ErrWorkflowTaskAttemptDropped", err)
	}
	// The dropped failure appended nothing: history still ends
	// at the attempt-2 Started event (event 10).
	eventsB, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-b",
		RunID:       runBOutcome.RunID,
		FromEventID: 1,
		Limit:       100,
	})
	if err != nil {
		t.Fatalf("history wf-b: %v", err)
	}
	gotB := make([]string, 0, len(eventsB))
	for _, event := range eventsB {
		gotB = append(gotB, event.Type)
	}
	wantB := []string{
		"ExecutionStarted",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskCompleted",
		"ExecutionSignaled",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskFailed",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
	}
	if len(gotB) != len(wantB) {
		t.Fatalf("wf-b history = %v, want %v", gotB, wantB)
	}
	for i := range wantB {
		if gotB[i] != wantB[i] {
			t.Errorf("wf-b event %d = %s, want %s (full %v)", i+1, gotB[i], wantB[i], gotB)
		}
	}
	// Attempt-2 fail with UnhandledCommand records and reschedules
	// (§7.2.6 signal-while-closing path).
	if err := engine.FailWorkflowTask(ctx, execution.FailRequest{
		Token: claimB3.Token,
		Cause: "UnhandledCommand",
	}); err != nil {
		t.Fatalf("fail wf-b UnhandledCommand: %v", err)
	}
	claimB4, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b attempt 3: %v", err)
	}
	if claimB4.Attempt != 3 {
		t.Errorf("wf-b after UnhandledCommand attempt = %d, want 3", claimB4.Attempt)
	}

	// Timeout reschedules; after attempt 3 the start-to-close
	// timeout gains the extended interval (5s base doubling,
	// capped 10m, §7.2.6/§7.32). Attempt-3 claim shows offset 0.
	if dt := execution.StartedTimeout(&claimB4); dt != 10*time.Second {
		t.Errorf("attempt-3 timeout = %v, want 10s base", dt)
	}
	if err := engine.TimeoutWorkflowTask(ctx, execution.TimeoutRequest{
		Token: claimB4.Token,
	}); err != nil {
		t.Fatalf("timeout wf-b attempt 3: %v", err)
	}
	claimB5, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-b",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b attempt 4: %v", err)
	}
	if claimB5.Attempt != 4 {
		t.Errorf("wf-b after timeout attempt = %d, want 4", claimB5.Attempt)
	}
	// First extension interval is 5s: attempt 4 timeout = 15s.
	if dt := execution.StartedTimeout(&claimB5); dt != 15*time.Second {
		t.Errorf("attempt-4 timeout = %v, want 15s (10s + 5s extension)", dt)
	}
	// Forged attempt token is stale even with a fresh-looking shape.
	forged := claimB5.Token
	var tok execution.WorkflowTaskToken
	if err := json.Unmarshal(forged, &tok); err != nil {
		t.Fatal(err)
	}
	tok.Attempt = 99
	forgedBytes, err := tok.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: forgedBytes,
	}); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("forged complete err = %v, want ErrStaleToken", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: []byte("garbage"),
	}); !errors.Is(err, execution.ErrInvalidToken) {
		t.Errorf("garbage complete err = %v, want ErrInvalidToken", err)
	}
	// db_version CAS precondition: completion at a stale
	// expected version is rejected before any event appends.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:             claimB5.Token,
		ExpectedDBVersion: 1,
	}); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("stale db_version complete err = %v, want ErrStaleToken", err)
	}
	// Clean close of wf-b leaves I2 verify passing.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimB5.Token,
		Commands: []execution.Command{
			{
				Kind:    "FailWorkflow",
				Failure: jsontext.Value(`{"message":"boom"}`),
			},
		},
	}); err != nil {
		t.Fatalf("fail-workflow wf-b: %v", err)
	}
	desc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-b",
		RunID:       runBOutcome.RunID,
	})
	if err != nil {
		t.Fatalf("describe wf-b: %v", err)
	}
	if desc.State != "closed" || desc.Status != "failed" {
		t.Errorf("wf-b describe = %+v, want closed/failed", desc)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-b",
		RunID:       runBOutcome.RunID,
	}); err != nil {
		t.Errorf("wf-b verify (I2): %v", err)
	}

	// Buffering with no outstanding task is a precondition error.
	runCOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-c",
		WorkflowType: "Order",
		TaskQueue:    "q-c",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-c",
	})
	if err != nil {
		t.Fatalf("start wf-c: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, &execution.BufferRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-c",
		RunID:       runCOutcome.RunID,
		EventType:   "ExecutionSignaled",
		Data:        []byte(`{}`),
	}); !errors.Is(err, execution.ErrNoWorkflowTask) {
		t.Errorf("buffer without task err = %v, want ErrNoWorkflowTask", err)
	}

	// Backoff storage: a failed task's queue row is due
	// immediately (fresh task attempt, immediate reschedule,
	// §7.2.6); the persisted timeout extension lives on the
	// in-flight task record, not a poll delay.
	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var visibleCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM queue_tasks
		WHERE namespace_id = $1 AND queue = 'q-b'`, nsID).Scan(&visibleCount); err != nil {
		t.Fatal(err)
	}
	// wf-b closed: no pending queue row remains (terminal close
	// deletes pending tasks like Terminate does).
	if visibleCount != 0 {
		t.Errorf("closed wf-b queue rows = %d, want 0", visibleCount)
	}
}
