package execution_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/execution"
)

// TestWaitersRegistry pins the waiter lifecycle (§7.6):
// duplicate registration rejected, wake delivers once and
// buffers, buffered outcomes drain exactly once.
func TestWaitersRegistry(t *testing.T) {
	t.Parallel()
	svc := execution.New(nil)

	if _, err := svc.RegisterQueryWaiter("q1"); err != nil {
		t.Fatalf("register query: %v", err)
	}
	if _, err := svc.RegisterQueryWaiter("q1"); !errors.Is(err, execution.ErrInvalidQuery) {
		t.Errorf("duplicate query err = %v, want ErrInvalidQuery", err)
	}
	svc.WakeQuery("q1", &execution.QueryOutcome{})
	svc.UnregisterQueryWaiter("q1")
	svc.WakeQuery("missing", &execution.QueryOutcome{})

	updater, err := svc.RegisterUpdateWaiter("u1")
	if err != nil {
		t.Fatalf("register update: %v", err)
	}
	if _, err := svc.RegisterUpdateWaiter("u1"); !errors.Is(err, execution.ErrInvalidUpdate) {
		t.Errorf("duplicate update err = %v, want ErrInvalidUpdate", err)
	}
	svc.WakeUpdate("u1", &execution.UpdateOutcome{Stage: execution.UpdateStageAccepted})
	select {
	case got := <-updater:
		if got.Stage != execution.UpdateStageAccepted {
			t.Errorf("update wake stage = %q, want accepted", got.Stage)
		}
	default:
		t.Fatal("update wake not delivered")
	}
	// Wake with no waiter buffers for the re-wait drain.
	svc.WakeUpdate("u2", &execution.UpdateOutcome{Stage: execution.UpdateStageCompleted})
	buffered := svc.TakeBufferedOutcomes("u2")
	if len(buffered) != 1 || buffered[0].Stage != execution.UpdateStageCompleted {
		t.Errorf("buffered = %+v, want one completed", buffered)
	}
	if again := svc.TakeBufferedOutcomes("u2"); len(again) != 0 {
		t.Errorf("second drain = %+v, want empty", again)
	}
	svc.UnregisterUpdateWaiter("u1")
}
