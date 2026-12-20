package workflow_test

import (
	"chronos/design/sketches/workflow"
	"fmt"
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// ExampleExecuteActivityAs shows the generic typed facade.
func ExampleExecuteActivityAs() {
	var ctx workflow.Context
	type result struct{ ID string }
	if _, err := workflow.ExecuteActivityAs[result](ctx, "charge", "order-1").Get(ctx); err != nil {
		panic(err)
	}
	fmt.Println("ok")
	// Output: ok
}
