// Package order is the hero example from section 9.1, compiled
// against the sketch APIs. Bodies are stubs; signatures are the proof.
//
// Files (section 18.1): order.go (Order, PaymentResult, Receipt types; ChargeCard, RefundCard, FulfillItem activities), order_workflow.go (OrderWorkflow).
package order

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
