package workflow_test

import (
	"fmt"
	"testing"

	"chronos/design/sketches/order"
	"chronos/design/sketches/workflow"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleExecuteActivityAs shows the generic typed facade. The
// sketch package is split by concern (workflow_activity.go,
// workflow_scheduler.go, workflow_future.go; section 18.1); examples
// compile against the promoted impl package surface.
func ExampleExecuteActivityAs() {
	// The facade erases to Future[PaymentResult]; execution
	// itself lands with M3 activities, so the example only
	// proves the typed surface compiles and names the type.
	var ctx workflow.Context
	future := workflow.ExecuteActivityAs[order.PaymentResult](ctx, "charge", "order-1")
	_ = &future
	fmt.Println("typed facade")
	// Output: typed facade
}
