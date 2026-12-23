package order

import (
	"context"

	"chronos/design/sketches/workflow"
)

// ChargeCard is the payment activity (stub).
func ChargeCard(ctx context.Context, o Order) (PaymentResult, error) {
	return PaymentResult{}, nil
}

// RefundCard is the compensation activity (stub).
func RefundCard(ctx context.Context, p PaymentResult) error { return nil }

// FulfillItem is one child workflow (stub).
func FulfillItem(ctx workflow.Context, item string) error { return nil }
