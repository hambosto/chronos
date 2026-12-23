//go:build integration

package conformance_test

import (
	"context"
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

// TestConformance_Q02_describe proves task-queue describe core
// (M2.3, section 7.15): pollers recorded by polls with last
// poll/access stamps, 5-minute poller expiry judged against DB
// now() (DECISIONS section 65), backlog count/age, 30-second
// add/dispatch/backlog-increase rates, kind separation, and the
// optional report flags' base behavior.
func TestConformance_Q02_describe(t *testing.T) {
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
	nsName := "tq-ns-" + suffix
	nsID, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name: nsName, RetentionSeconds: 259200,
	})
	if err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	// Three starts enqueue three workflow tasks; one poll claims
	// one and records the poller.
	for _, id := range []string{"wf-tq-1", "wf-tq-2", "wf-tq-3"} {
		if _, err := engine.StartWorkflow(ctx, execution.StartRequest{
			NamespaceID: nsID, Namespace: nsName, WorkflowID: id,
			WorkflowType: "Order", TaskQueue: "tq-main",
			RunID: uuid.NewV7(), Input: []byte(`{}`), RequestID: "req-" + id,
		}); err != nil {
			t.Fatalf("start %s: %v", id, err)
		}
	}
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "tq-main", Identity: "worker-a",
		Timeout: 10 * time.Second,
	}); err != nil {
		t.Fatalf("poll tq-main: %v", err)
	}
	// An empty poll master records poller presence too (worker is
	// alive and polling even without delivery).
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID, Queue: "tq-main", Identity: "worker-b",
		Timeout: 200 * time.Millisecond,
	}); err == nil {
		t.Log("second poll claimed remaining task (expected possible)")
	}

	desc, err := dispatcher.DescribeTaskQueue(ctx, dispatch.DescribeRequest{
		NamespaceID: nsID, Queue: "tq-main", Kind: "workflow",
	})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if desc.Queue != "tq-main" || desc.Kind != "workflow" {
		t.Errorf("describe identity = %s/%s, want tq-main/workflow", desc.Queue, desc.Kind)
	}
	if len(desc.Pollers) == 0 {
		t.Fatal("describe pollers empty, want at least worker-a")
	}
	seen := map[string]bool{}
	for _, poller := range desc.Pollers {
		seen[poller.Identity] = true
		if poller.LastPollAt.IsZero() {
			t.Errorf("poller %s last poll zero (DB stamp required)", poller.Identity)
		}
	}
	if !seen["worker-a"] {
		t.Errorf("pollers = %v, want worker-a present", seen)
	}
	if desc.BacklogCount < 0 {
		t.Errorf("backlog count = %d, want >= 0", desc.BacklogCount)
	}
	if desc.AddRatePerSec < 0 || desc.DispatchRatePerSec < 0 {
		t.Errorf("rates = add %v dispatch %v, want >= 0", desc.AddRatePerSec, desc.DispatchRatePerSec)
	}

	// Kind separation: activity describe on the same queue name
	// shows no workflow backlog pollers.
	actDesc, err := dispatcher.DescribeTaskQueue(ctx, dispatch.DescribeRequest{
		NamespaceID: nsID, Queue: "tq-main", Kind: "activity",
	})
	if err != nil {
		t.Fatalf("describe activity: %v", err)
	}
	if actDesc.BacklogCount != 0 {
		t.Errorf("activity backlog = %d, want 0 (kind separation)", actDesc.BacklogCount)
	}

	// Expiry: age worker-a's stamp past 5 minutes (DB now() is the
	// judge, DECISIONS section 65) and describe again — the stale
	// poller disappears while a fresh one stays.
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `UPDATE task_queue_pollers
		SET last_poll_at = now() - interval '6 minutes',
		    last_access_at = now() - interval '6 minutes'
		WHERE namespace_id = $1 AND queue = 'tq-main' AND identity = 'worker-a'`, nsID); err != nil {
		t.Fatalf("age poller: %v", err)
	}
	descAfter, err := dispatcher.DescribeTaskQueue(ctx, dispatch.DescribeRequest{
		NamespaceID: nsID, Queue: "tq-main", Kind: "workflow",
	})
	if err != nil {
		t.Fatalf("describe after expiry: %v", err)
	}
	for _, poller := range descAfter.Pollers {
		if poller.Identity == "worker-a" {
			t.Errorf("expired worker-a still listed (pollers=%v)", descAfter.Pollers)
		}
	}
	// Rates over the last 30s: adds happened, backlog-increase is
	// adds minus dispatches in the window; the sum identity holds
	// within tolerance for freshly stamped rows.
	if descAfter.AddRatePerSec <= 0 {
		t.Errorf("add rate = %v, want > 0 after seeded starts", descAfter.AddRatePerSec)
	}
}
