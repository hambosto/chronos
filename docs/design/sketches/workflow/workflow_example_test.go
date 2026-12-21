package workflow_test

import (
	"chronos/design/sketches/order"
	"chronos/design/sketches/workflow"
	"fmt"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleExecuteActivityAs shows the generic typed facade. The
// sketch package is split by concern (workflow_activity.go,
// workflow_activity.go, workflow_runtime.go; section 18.1); examples
// compile against the unchanged package surface.
func ExampleExecuteActivityAs() {
	var ctx workflow.Context
	if _, err := workflow.ExecuteActivityAs[order.PaymentResult](ctx, "charge", "order-1").Get(ctx); err != nil {
		panic(err)
	}
	fmt.Println("ok")
	// Output: ok
}
