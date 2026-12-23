package workflow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// TestRendezvousReceiverFirst proves a cap-0 channel pairs a
// sender arriving after the receiver parked (pre-fix deadlock).
func TestRendezvousReceiverFirst(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "rv"}, time.Unix(0, 0))
	ch := workflow.NewChannel[int](0)
	ch.SetWake(sched.Wake)
	got := -1
	sched.Spawn(func(ctx workflow.Context) {
		workflow.Go(ctx, func(c workflow.Context) {
			v, ok, err := ch.Receive(c)
			if err == nil && ok {
				got = v
			}
		})
		workflow.Yield(ctx)
		workflow.Yield(ctx)
		if err := ch.Send(ctx, 7); err != nil {
			got = -2
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("run (rendezvous deadlock?): %v; got=%d", err, got)
	}
	if got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}

// TestCloseDiscardsParkedSend proves a sender parked at Close
// observes ErrChannelClosed rather than a false success.
func TestCloseDiscardsParkedSend(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "cls"}, time.Unix(0, 0))
	ch := workflow.NewChannel[int](1)
	ch.SetWake(sched.Wake)
	sendErr := error(nil)
	sched.Spawn(func(ctx workflow.Context) {
		// Fill the buffer, then park on the second send.
		if err := ch.Send(ctx, 1); err != nil {
			sendErr = err
			return
		}
		workflow.Go(ctx, func(c workflow.Context) {
			sendErr = ch.Send(c, 2)
		})
		workflow.Yield(ctx)
		workflow.Yield(ctx)
		ch.Close()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !errors.Is(sendErr, workflow.ErrChannelClosed) {
		t.Fatalf("parked send err = %v, want ErrChannelClosed", sendErr)
	}
}
