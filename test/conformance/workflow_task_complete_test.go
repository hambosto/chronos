//go:build integration

package conformance_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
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
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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
	admin := server.Administration()
	engine := server.Engine()
	dispatcher := server.Dispatcher()
	suffix := time.Now().Format("150405.000000")
	nsName := "wft-ns-" + suffix
	nsID, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name: nsName, RetentionSeconds: 259200,
	})
	if err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	// Empty completion reschedules immediately; buffered events
	// seeded during the outstanding task flush after
	// WorkflowTaskCompleted in arrival order (§65 mechanism),
	// then the completion's own commands apply in order (I4).
	runA, err := engine.StartWorkflow(ctx, execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "wf-a",
		WorkflowType: "Order", TaskQueue: "q-a",
		RunID: uuid.NewV7(), Input: []byte(`{}`), RequestID: "req-wf-a",
	})
	if err != nil {
		t.Fatalf("start wf-a: %v", err)
	}
	claimA1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "q-a", Identity: "worker-1",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-a: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, execution.BufferRequest{
		NamespaceID: nsID, WorkflowID: "wf-a", RunID: runA,
		EventType: "Signaled", Data: []byte(`{"name":"first"}`),
	}); err != nil {
		t.Fatalf("buffer first: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, execution.BufferRequest{
		NamespaceID: nsID, WorkflowID: "wf-a", RunID: runA,
		EventType: "Signaled", Data: []byte(`{"name":"second"}`),
	}); err != nil {
		t.Fatalf("buffer second: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimA1.Token,
		Commands: []execution.Command{
			{Kind: "CompleteWorkflow", Result: json.RawMessage(`{"ok":true}`)},
		},
	}); err != nil {
		t.Fatalf("complete wf-a: %v", err)
	}
	wantA := []string{
		"ExecutionStarted", "WorkflowTaskScheduled", "WorkflowTaskStarted",
		"WorkflowTaskCompleted", "Signaled", "Signaled", "WorkflowExecutionCompleted",
	}
	eventsA, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID, WorkflowID: "wf-a", RunID: runA,
		FromEventID: 1, Limit: 100,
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
		NamespaceID: nsID, WorkflowID: "wf-a", RunID: runA,
	}); err != nil {
		t.Errorf("wf-a verify (I2): %v", err)
	}
	// Double completion with the consumed token is stale (I6).
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimA1.Token,
	}); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("double complete err = %v, want ErrStaleToken", err)
	}

	// Empty (zero-command) completion reschedules immediately at
	// the next attempt (§7.2.6: fresh task, attempt incremented).
	runB, err := engine.StartWorkflow(ctx, execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "wf-b",
		WorkflowType: "Order", TaskQueue: "q-b",
		RunID: uuid.NewV7(), Input: []byte(`{}`), RequestID: "req-wf-b",
	})
	if err != nil {
		t.Fatalf("start wf-b: %v", err)
	}
	claimB1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "q-b", Identity: "worker-1",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimB1.Token,
	}); err != nil {
		t.Fatalf("complete wf-b empty: %v", err)
	}
	claimB2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "q-b", Identity: "worker-1",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b reschedule: %v", err)
	}
	if claimB2.Attempt != 2 || claimB2.ScheduledEventID <= claimB1.ScheduledEventID {
		t.Errorf("wf-b reschedule scheduled=%d attempt=%d, want > %d / 2",
			claimB2.ScheduledEventID, claimB2.Attempt, claimB1.ScheduledEventID)
	}

	// Fail on attempt > 1 with a non-UnhandledCommand cause is
	// dropped (invalid argument, no event, §7.2.6); the task
	// times out instead and still reschedules.
	if err := engine.FailWorkflowTask(ctx, execution.FailRequest{
		Token: claimB2.Token, Cause: "WorkerUnhandledFailure",
	}); !errors.Is(err, execution.ErrWorkflowTaskAttemptDropped) {
		t.Errorf("fail wf-b attempt 2 err = %v, want ErrWorkflowTaskAttemptDropped", err)
	}
	// The dropped failure appended nothing: history still ends at
	// the attempt-2 Started event (event 6).
	eventsB, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID, WorkflowID: "wf-b", RunID: runB,
		FromEventID: 1, Limit: 100,
	})
	if err != nil {
		t.Fatalf("history wf-b: %v", err)
	}
	gotB := make([]string, 0, len(eventsB))
	for _, event := range eventsB {
		gotB = append(gotB, event.Type)
	}
	wantB := []string{
		"ExecutionStarted", "WorkflowTaskScheduled", "WorkflowTaskStarted",
		"WorkflowTaskCompleted", "WorkflowTaskScheduled", "WorkflowTaskStarted",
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
		Token: claimB2.Token, Cause: "UnhandledCommand",
	}); err != nil {
		t.Fatalf("fail wf-b UnhandledCommand: %v", err)
	}
	claimB3, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "q-b", Identity: "worker-1",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b attempt 3: %v", err)
	}
	if claimB3.Attempt != 3 {
		t.Errorf("wf-b after UnhandledCommand attempt = %d, want 3", claimB3.Attempt)
	}

	// Timeout reschedules; after attempt 3 the start-to-close
	// timeout gains the extended interval (5s base doubling,
	// capped 10m, §7.2.6/§7.32). Attempt-3 claim shows offset 0.
	if dt := claimB3.StartedTimeout(); dt != 10*time.Second {
		t.Errorf("attempt-3 timeout = %v, want 10s base", dt)
	}
	if err := engine.TimeoutWorkflowTask(ctx, execution.TimeoutRequest{
		Token: claimB3.Token,
	}); err != nil {
		t.Fatalf("timeout wf-b attempt 3: %v", err)
	}
	claimB4, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "q-b", Identity: "worker-1",
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-b attempt 4: %v", err)
	}
	if claimB4.Attempt != 4 {
		t.Errorf("wf-b after timeout attempt = %d, want 4", claimB4.Attempt)
	}
	claimB5 := claimB4
	// First extension interval is 5s: attempt 4 timeout = 15s.
	if dt := claimB5.StartedTimeout(); dt != 15*time.Second {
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
		Token: claimB5.Token, ExpectedDbVersion: 1,
	}); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("stale db_version complete err = %v, want ErrStaleToken", err)
	}
	// Clean close of wf-b leaves I2 verify passing.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimB5.Token,
		Commands: []execution.Command{
			{Kind: "FailWorkflow", Failure: json.RawMessage(`{"message":"boom"}`)},
		},
	}); err != nil {
		t.Fatalf("fail-workflow wf-b: %v", err)
	}
	desc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "wf-b", RunID: runB,
	})
	if err != nil {
		t.Fatalf("describe wf-b: %v", err)
	}
	if desc.State != "closed" || desc.Status != "failed" {
		t.Errorf("wf-b describe = %+v, want closed/failed", desc)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID, WorkflowID: "wf-b", RunID: runB,
	}); err != nil {
		t.Errorf("wf-b verify (I2): %v", err)
	}

	// Buffering with no outstanding task is a precondition error.
	runC, err := engine.StartWorkflow(ctx, execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "wf-c",
		WorkflowType: "Order", TaskQueue: "q-c",
		RunID: uuid.NewV7(), Input: []byte(`{}`), RequestID: "req-wf-c",
	})
	if err != nil {
		t.Fatalf("start wf-c: %v", err)
	}
	if err := engine.BufferWorkflowTaskEvent(ctx, execution.BufferRequest{
		NamespaceID: nsID, WorkflowID: "wf-c", RunID: runC,
		EventType: "Signaled", Data: []byte(`{}`),
	}); !errors.Is(err, execution.ErrNoWorkflowTask) {
		t.Errorf("buffer without task err = %v, want ErrNoWorkflowTask", err)
	}

	// Backoff storage: a failed task's queue row is due
	// immediately (fresh task attempt, immediate reschedule,
	// §7.2.6); the persisted timeout extension lives on the
	// in-flight task record, not a poll delay.
	pool, err := pgxpool.New(ctx, dsn)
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
