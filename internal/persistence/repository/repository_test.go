package repository_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"go.uber.org/goleak"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/internal/persistence/repository"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/test/testdb"
)

// errWrongTx reports a transaction function handed a non-bundle Tx
// in tests (section 18.4: sentinel at file top).
var errWrongTx = errors.New("wrong tx type")

// TestMain ensures the integration-test database (testcontainers
// when the compose DSN is unset, DECISIONS section 58 A5), runs the
// suite, verifies no goroutines leak (section 18a.9; pgxpool's
// backgroundHealthCheck is the one exact-function ignore), and exits.
func TestMain(m *testing.M) {
	cleanup := testdb.EnsureDSN()
	code := m.Run()
	cleanup()
	if leaks := goleak.Find(

		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"),

		goleak.IgnoreAnyFunction("github.com/Microsoft/go-winio.ioCompletionProcessor"),

		goleak.IgnoreAnyFunction("github.com/testcontainers/testcontainers-go.(*Reaper).connect.func1"),
	); leaks != nil {

		fmt.Fprintf(os.Stderr, "goroutine leaks: %v\n", leaks)
		code = 1
	}
	os.Exit(code)
}

// TestTransactConcurrentNoLostUpdates proves optimistic concurrency at
// the real transaction site: N goroutines each lock-modify-write
// db_version with conflict retry through Bundle.Transact; the final
// row must reflect every increment (M1.2 Accept).
// StateRunning is the running execution seed state.
const StateRunning = "running"

func TestTransactConcurrentNoLostUpdates(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	ctx := t.Context()
	dbPool, err := pool.Open(ctx, pool.Options{
		DSN:             dsn,
		MaxConns:        20,
		MinConns:        2,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
		PingTimeout:     5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := dbPool.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if _, _, err := dbPool.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	bundle := repository.New(dbPool.PGX())
	nsID := uuid.NewV7()
	runID := uuid.NewV7()
	key := execution.Key{
		NamespaceID: nsID,
		WorkflowID:  "wf",
		RunID:       runID,
	}
	err = bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return errWrongTx
		}
		if err := repos.Namespaces.Insert(ctx, &namespace.InsertParams{
			ID:               nsID,
			Name:             "ns-" + nsID.String(),
			RetentionSeconds: 259200,
			CreatedAt:        repos.Now(),
		}); err != nil {
			return fmt.Errorf("test transact concurrent no lost updates: %w", err)
		}
		return repos.Executions.InsertRow(ctx, &execution.Execution{
			NamespaceID:   nsID,
			WorkflowID:    "wf",
			RunID:         runID,
			Kind:          "workflow",
			WorkflowType:  "T",
			TaskQueue:     "q",
			State:         StateRunning,
			Status:        StateRunning,
			Paused:        false,
			NextEventID:   1,
			DBVersion:     0,
			TaskTimeoutS:  10,
			Attempt:       1,
			FirstRunID:    runID,
			PriorityKey:   3,
			MutableState:  []byte("{}"),
			HistoryLength: 0,
			HistoryBytes:  0,
			Version:       0,
			StartTime:     repos.Now(),
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	const Workers = 20
	var succeeded atomic.Int64
	var waitGroup sync.WaitGroup
	for range Workers {
		waitGroup.Go(func() {
			for range 100 {
				err := bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
					repos, ok := tx.(repository.Repositories)
					if !ok {
						return errWrongTx
					}
					row, err := repos.LockExecution(ctx, key)
					if err != nil {
						return fmt.Errorf("test transact concurrent no lost updates: %w", err)
					}
					row.DBVersion++
					return repos.UpdateExecution(ctx, &execution.Write{
						Row:               &row,
						ExpectedDBVersion: row.DBVersion - 1,
					})
				})
				if err == nil {
					succeeded.Add(1)
					return
				}
				if !errors.Is(err, persistence.ErrVersionConflict) {
					t.Errorf("transact: %v", err)
					return
				}
			}
			t.Error("worker never succeeded in 100 retries")
		})
	}
	waitGroup.Wait()
	if got := succeeded.Load(); got != Workers {
		t.Errorf("succeeded = %d, want %d", got, Workers)
	}
	var finalVersion int64
	err = bundle.Transact(ctx, func(ctx context.Context, tx persistence.Tx) error {
		repos, ok := tx.(repository.Repositories)
		if !ok {
			return errWrongTx
		}
		row, err := repos.ExecutionSnapshot(ctx, key)
		if err != nil {
			return fmt.Errorf("test transact concurrent no lost updates: %w", err)
		}
		finalVersion = row.DBVersion
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if finalVersion != Workers {
		t.Errorf("db_version = %d, want %d (lost update)", finalVersion, Workers)
	}
}
