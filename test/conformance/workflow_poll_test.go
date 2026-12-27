//go:build integration

package conformance_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_Q01_poll proves the dispatcher claim and long-poll
// (M2.1): SKIP LOCKED claim appends WorkflowTaskStarted and deletes
// the queue row in one transaction, the token carries (namespace,
// workflow/run, scheduled event, attempt), stale queue rows are
// dropped without blocking the poll, empty polls time out, and 50
// concurrent Pollers claim 50 tasks exactly once.
func TestConformance_Q01_poll(t *testing.T) {
	t.Parallel()
	h := NewHarness(t, "")
	ctx := h.Context()
	server := h.Server()
	engine := server.Engine()
	dispatcher := server.Dispatcher()
	if dispatcher == nil {
		t.Fatal("server has no dispatch service")
	}
	nsName := h.Namespace()
	nsID := h.NamespaceID()
	// One poll claims the task: token fields, Started appended,
	// history delivered dense through the started event.
	runIDOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-one",
		WorkflowType: "Order",
		TaskQueue:    "q-one",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-one",
	})
	if err != nil {
		t.Fatalf("start wf-one: %v", err)
	}
	claimed, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-one",
		Identity:    "worker-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if claimed.WorkflowID != "wf-one" || claimed.RunID != runIDOutcome.RunID {
		t.Errorf("claimed = %s/%v, want wf-one/%v", claimed.WorkflowID, claimed.RunID, runIDOutcome.RunID)
	}
	if claimed.ScheduledEventID != 2 || claimed.StartedEventID != 3 || claimed.Attempt != 1 {
		t.Errorf("claimed ids scheduled=%d started=%d attempt=%d, want 2/3/1",
			claimed.ScheduledEventID, claimed.StartedEventID, claimed.Attempt)
	}
	token, err := execution.DecodeWorkflowTaskToken(claimed.Token)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if token.NamespaceID != nsID || token.WorkflowID != "wf-one" || token.RunID != runIDOutcome.RunID ||
		token.ScheduledEventID != 2 || token.Attempt != 1 {
		t.Errorf("token = %+v, want namespace/workflow/run/scheduled 2/attempt 1", token)
	}
	if len(claimed.History) != 3 ||
		claimed.History[0].Type != "ExecutionStarted" ||
		claimed.History[1].Type != "WorkflowTaskScheduled" ||
		claimed.History[2].Type != "WorkflowTaskStarted" {
		t.Errorf("history = %+v, want Started/Scheduled/Started dense", claimed.History)
	}
	if err := engine.ValidateWorkflowTaskToken(ctx, claimed.Token); err != nil {
		t.Errorf("validate fresh token: %v", err)
	}
	// Tampered attempt and garbage bytes are stale/invalid tokens.
	token.Attempt = 99
	forged, err := token.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.ValidateWorkflowTaskToken(ctx, forged); !errors.Is(err, execution.ErrStaleToken) {
		t.Errorf("forged token err = %v, want ErrStaleToken", err)
	}
	if err := engine.ValidateWorkflowTaskToken(ctx, []byte("not-a-token")); !errors.Is(err, execution.ErrInvalidToken) {
		t.Errorf("garbage token err = %v, want ErrInvalidToken", err)
	}
	// The claimed task is gone from the queue: a second poll on the
	// now-empty queue times out instead of redelivering.
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-one",
		Identity:    "worker-1",
		Timeout:     300 * time.Millisecond,
	}); !errors.Is(err, dispatch.ErrPollTimeout) {
		t.Errorf("empty poll err = %v, want ErrPollTimeout", err)
	}

	// Stale queue rows (unknown run) are dropped inside the claim
	// loop; the poll still delivers the next real task.
	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO queue_tasks (
		namespace_id, queue, kind, workflow_id, run_id, scheduled_event_id,
		attempt, priority, fairness_weight, vtime, visible_at)
		VALUES ($1, 'q-stale', 'workflow', 'wf-ghost', $2, 2, 1, 3, 1, 0, now())`,
		nsID, uuid.NewV7()); err != nil {
		t.Fatalf("seed stale queue row: %v", err)
	}
	staleRunOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-real",
		WorkflowType: "Order",
		TaskQueue:    "q-stale",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-real",
	})
	if err != nil {
		t.Fatalf("start wf-real: %v", err)
	}
	gotStale, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-stale",
		Identity:    "worker-2",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll past stale row: %v", err)
	}
	if gotStale.RunID != staleRunOutcome.RunID {
		t.Errorf("poll past stale claimed %v, want %v", gotStale.RunID, staleRunOutcome.RunID)
	}

	// 50 concurrent Pollers claim 50 tasks exactly once each.
	const Pollers = 50
	want := map[uuid.UUID]bool{}
	for i := range Pollers {
		workflowID := fmt.Sprintf("wf-race-%d", i)
		raceRunOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
			NamespaceID:  nsID,
			Namespace:    nsName,
			WorkflowID:   workflowID,
			WorkflowType: "Order",
			TaskQueue:    "q-race",
			RunID:        uuid.NewV7(),
			Input:        []byte(`{}`),
			RequestID:    "req-" + workflowID,
		})
		if err != nil {
			t.Fatalf("start %s: %v", workflowID, err)
		}
		want[raceRunOutcome.RunID] = false
	}
	var wg sync.WaitGroup
	got := make(chan execution.ClaimedTask, Pollers)
	errs := make(chan error, Pollers)
	for range Pollers {
		wg.Go(func() {
			claimed, err := dispatcher.Poll(ctx, dispatch.PollRequest{
				NamespaceID: nsID,
				Queue:       "q-race",
				Identity:    "racer",
				Timeout:     30 * time.Second,
			})
			if err != nil {
				errs <- err
				return
			}
			got <- claimed
		})
	}
	wg.Wait()
	close(got)
	close(errs)
	for err := range errs {
		t.Errorf("concurrent poll: %v", err)
	}
	claimedCount := 0
	for claimed := range got {
		claimedCount++
		if seen, known := want[claimed.RunID]; !known || seen {
			t.Errorf("duplicate/unknown claim %v (known=%v seen=%v)", claimed.RunID, known, seen)
			continue
		}
		want[claimed.RunID] = true
		if err := engine.ValidateWorkflowTaskToken(ctx, claimed.Token); err != nil {
			t.Errorf("validate raced token %v: %v", claimed.WorkflowID, err)
		}
	}
	if claimedCount != Pollers {
		t.Errorf("claimed %d tasks, want %d", claimedCount, Pollers)
	}
}
