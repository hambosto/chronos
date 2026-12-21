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
