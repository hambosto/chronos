// Package order is the hero example from section 9.1, compiled
// against the sketch APIs. Bodies are stubs; signatures are the proof.
package order

import (
	"chronos/design/sketches/approval"
	"chronos/design/sketches/workflow"
	"time"
)

// Order is one purchase request.
type Order struct {
	Items []string
	Total int
}

// PaymentResult is the outcome of charging a card.
type PaymentResult struct {
	ID string
}

// Receipt is the workflow's terminal result.
type Receipt struct {
	PaymentID string
}

// ChargeCard is the payment activity (stub).
func ChargeCard(ctx workflow.Context, o Order) (PaymentResult, error) {
	return PaymentResult{}, nil
}

// RefundCard is the compensation activity (stub).
func RefundCard(ctx workflow.Context, p PaymentResult) error { return nil }

// FulfillItem is one child workflow (stub).
func FulfillItem(ctx workflow.Context, item string) error { return nil }

// OrderWorkflow is the section 9.1 hero workflow. It is deterministic:
// no I/O, no wall-clock reads and no raw goroutines.
func OrderWorkflow(ctx workflow.Context, order Order) (receipt Receipt, err error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy:         &workflow.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: 5},
	})

	plan := workflow.NewCompensationPlan()
	defer plan.RunOnFailure(ctx, &err)

	payment, err := workflow.ExecuteActivityAs[PaymentResult](ctx, ChargeCard, order).Get(ctx)
	if err != nil {
		return Receipt{}, err
	}
	plan.Add(RefundCard, payment)

	decision := approval.Request(ctx, approval.Options{Title: "Approve high-value order", Timeout: 24 * time.Hour})
	if order.Total > 10000 && !decision.Approved() {
		return Receipt{}, workflow.NewApplicationError("rejected", "OrderRejected", workflow.ApplicationErrorOptions{})
	}

	futures := make([]workflow.Future[any], 0, len(order.Items))
	for _, item := range order.Items {
		futures = append(futures, workflow.ExecuteChildWorkflow(ctx, FulfillItem, item))
	}
	for _, f := range futures {
		if _, err = f.Get(ctx); err != nil {
			return Receipt{}, err
		}
	}

	if err = workflow.SetQueryHandler(ctx, "status", func() (string, error) { return "fulfilled", nil }); err != nil {
		return Receipt{}, err
	}
	return Receipt{PaymentID: payment.ID}, nil
}
