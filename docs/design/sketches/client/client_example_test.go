package client_test

import (
	"context"
	"fmt"
	"testing"

	"chronos/design/sketches/client"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleNew constructs a lazy client. The sketch package is split
// by topic (client.go, client_options.go, client_workflow.go,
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

// ExampleClient_ExecuteWorkflow builds a handle for an existing
// execution (no dial: linking against a live server is the
// conformance suite's job, test/conformance/sdk_core_test.go).
func ExampleClient_ExecuteWorkflow() {
	ctx := context.Background()
	c, err := client.New(client.Options{Namespace: "default"})
	if err != nil {
		panic(err)
	}
	handle := c.Workflow(ctx, "order-1")
	fmt.Println(handle.ID())
	// Output: order-1
}
