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

// ExampleNew constructs a lazy client.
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
