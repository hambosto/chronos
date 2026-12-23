package repository_test

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/internal/persistence/query"
	"go.uber.org/goleak"
)

// TestMain verifies no goroutines leak (section 18a.9); pgxpool's
// backgroundHealthCheck is the one exact-function ignore.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"))
}

// TestTransactConcurrentNoLostUpdates proves optimistic concurrency:
// N goroutines each read-modify-write db_version with conflict retry;
// the final row must reflect every increment (M1.2 Accept).
func TestTransactConcurrentNoLostUpdates(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := pool.Open(ctx, dsn, 20, 2, time.Hour, 30*time.Minute, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := p.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if _, _, err := p.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	nsID := uuid.NewV7()
	runID := uuid.NewV7()
	raw := query.New(p.PGX())
	now := time.Now() // raw seed rows bypass Transact in this test (DECISIONS section 62)
	if err := raw.InsertNamespace(ctx, query.InsertNamespaceParams{
		ID: nsID, Name: "ns-" + nsID.String(), RetentionDays: 3,
		State: "registered", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := raw.InsertExecution(ctx, query.InsertExecutionParams{
		NamespaceID: nsID, WorkflowID: "wf", RunID: runID, Kind: "workflow",
		WorkflowType: "T", TaskQueue: "q", State: "running", Status: "running",
		Paused: false, NextEventID: 1, DbVersion: 0, TaskTimeoutS: 10,
		Attempt: 1, FirstRunID: runID, PriorityKey: 3,
		MutableState: []byte("{}"), HistoryLength: 0, HistoryBytes: 0,
		Version: 0, StartTime: now,
	}); err != nil {
		t.Fatal(err)
	}
	const workers = 20
	var succeeded atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range 100 {
				row, err := raw.GetExecution(ctx, query.GetExecutionParams{
					NamespaceID: nsID, WorkflowID: "wf", RunID: runID,
				})
				if err != nil {
					t.Errorf("get: %v", err)
					return
				}
				updated, err := raw.UpdateExecutionState(ctx, query.UpdateExecutionStateParams{
					State: row.State, Status: row.Status, Paused: row.Paused,
					NextEventID: row.NextEventID, DbVersion: row.DbVersion + 1,
					Attempt: row.Attempt, MutableState: row.MutableState,
					HistoryLength: row.HistoryLength, HistoryBytes: row.HistoryBytes,
					NamespaceID: nsID, WorkflowID: "wf", RunID: runID,
					ExpectedDbVersion: row.DbVersion,
				})
				if err != nil {
					t.Errorf("update: %v", err)
					return
				}
				if updated == 1 {
					succeeded.Add(1)
					return
				}
			}
			t.Error("worker never succeeded in 100 retries")
		})
	}
	wg.Wait()
	if got := succeeded.Load(); got != workers {
		t.Errorf("succeeded = %d, want %d", got, workers)
	}
	final, err := raw.GetExecution(ctx, query.GetExecutionParams{
		NamespaceID: nsID, WorkflowID: "wf", RunID: runID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if final.DbVersion != workers {
		t.Errorf("db_version = %d, want %d (lost update)", final.DbVersion, workers)
	}
}
