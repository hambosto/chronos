package worker_test

import (
	"chronos/design/sketches/client"
	"chronos/design/sketches/order"
	"chronos/design/sketches/worker"
	"fmt"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleNew wires a worker for the hero workflow. The sketch
// package is split by concern (worker_options.go, worker_register.go,
// worker_run.go; section 18.1); examples compile against the unchanged
// package surface.
func ExampleNew() {
	c, err := client.New(client.Options{Namespace: "default"})
	if err != nil {
		panic(err)
	}
	w, err := worker.New(c, "orders", worker.Options{Identity: "orders-1"})
	if err != nil {
		panic(err)
	}
	if err := w.RegisterWorkflow(order.OrderWorkflow); err != nil {
		panic(err)
	}
	if err := w.RegisterActivity(order.ChargeCard); err != nil {
		panic(err)
	}
	fmt.Println(w != nil)
	// Output: true
}
