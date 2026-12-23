package order

import (
	"time"

	"chronos/design/sketches/approval"
	"chronos/design/sketches/workflow"
)

// OrderWorkflow is the section 9.1 hero workflow. It is deterministic:
// no I/O, no wall-clock reads and no raw goroutines.
func OrderWorkflow(ctx workflow.Context, order Order) (receipt Receipt, err error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy:         &workflow.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: 5},
	})

	plan := workflow.NewCompensationPlan()
	defer plan.RunOnFailure(ctx, &err)

	paymentFuture := workflow.ExecuteActivityAs[PaymentResult](ctx, ChargeCard, order)
	payment, err := paymentFuture.Get(ctx)
	if err != nil {
		return Receipt{}, err
	}
	plan.Add(RefundCard, payment)

	decision := approval.Request(ctx, approval.Options{Title: "Approve high-value order", Timeout: 24 * time.Hour})
	if order.Total > 10000 && !decision.IsApproved() {
		return Receipt{}, workflow.NewApplicationError("rejected", "OrderRejected", true)
	}

	futures := make([]workflow.Future[any], 0, len(order.Items))
	for _, item := range order.Items {
		futures = append(futures, workflow.ExecuteChildWorkflow(ctx, FulfillItem, item))
	}
	for i := range futures {
		if _, err = futures[i].Get(ctx); err != nil {
			return Receipt{}, err
		}
	}

	if err = workflow.SetQueryHandler(ctx, "status", func(_ string) (string, error) {
		return "fulfilled", nil
	}); err != nil {
		return Receipt{}, err
	}
	return Receipt{PaymentID: payment.ID}, nil
}
