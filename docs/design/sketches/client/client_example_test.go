package client_test

import (
	"chronos/design/sketches/client"
	"context"
	"fmt"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleNew constructs a lazy client. The sketch package is split
// by concern (client_options.go, client_errors.go, client_workflow.go,
// workflow_handle.go; section 18.1); examples compile against the
// unchanged package surface.
func ExampleNew() {
	c, err := client.New(client.Options{Namespace: "default"})
	if err != nil {
		panic(err)
	}
	fmt.Println(c != nil)
	// Output: true
}

// ExampleClient_ExecuteWorkflow starts a workflow and waits for it.
func ExampleClient_ExecuteWorkflow() {
	ctx := context.Background()
	c, err := client.New(client.Options{Namespace: "default"})
	if err != nil {
		panic(err)
	}
	handle := c.ExecuteWorkflow(ctx, client.WorkflowOptions{ID: "order-1", TaskQueue: "orders"})
	if _, err := handle.Get(ctx); err != nil {
		panic(err)
	}
	fmt.Println(handle.ID())
	// Output: order-1
}
