package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// TestChannelCapacityBlocks proves a bounded channel blocks the
// sender while full (section 7.3 deterministic primitives; the
// pre-cleanup Send appended unconditionally, ignoring capacity).
func TestChannelCapacityBlocks(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "cap"}, time.Unix(0, 0))
	channel := workflow.NewChannel[int](1)
	channel.SetWake(sched.Wake)
	var order []string
	sched.Spawn(func(ctx workflow.Context) {
		workflow.Go(ctx, func(c workflow.Context) {
			if err := channel.Send(c, 1); err != nil {
				order = append(order, "send1 err")
				return
			}
			order = append(order, "send1 done")
			if err := channel.Send(c, 2); err != nil {
				order = append(order, "send2 err")
				return
			}
			order = append(order, "send2 done")
		})
		// Receive one value, then yield so the blocked sender
		// can proceed before the second receive.
		value, ok, err := channel.Receive(ctx)
		if err != nil || !ok {
			order = append(order, "recv1 err")
			return
		}
		order = append(order, "recv1")
		if value != 1 {
			order = append(order, "recv1 wrong value")
			return
		}
		workflow.Yield(ctx)
		value, ok, err = channel.Receive(ctx)
		if err != nil || !ok {
			order = append(order, "recv2 err")
			return
		}
		order = append(order, "recv2")
		if value != 2 {
			order = append(order, "recv2 wrong value")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	// Blocking invariant: send1 completes immediately (buffer
	// 1); send2 completes only after recv1 frees the slot
	// (recv1 precedes send2). recv2 may observe the moved value
	// before the sender's wake is processed — both orders are
	// valid channel semantics; the capacity block is the point.
	indexOf := func(target string) int {
		for i, entry := range order {
			if entry == target {
				return i
			}
		}
		return -1
	}
	if indexOf("send1 done") != 0 {
		t.Fatalf("order = %v, want send1 first", order)
	}
	if indexOf("recv1") < 0 || indexOf("send2 done") <= indexOf("recv1") {
		t.Fatalf("order = %v, want send2 blocked until after recv1", order)
	}
	if indexOf("recv2") < 0 {
		t.Fatalf("order = %v, want recv2 present", order)
	}
}
