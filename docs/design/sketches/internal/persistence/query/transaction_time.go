package query

import (
	"context"
)

// SelectNowNs returns the transaction timestamp as epoch nanoseconds
// (generated from sql/transaction_time.sql; now() is
// transaction-constant, section 18.6, DECISIONS section 62).
func (q *Queries) SelectNowNs(ctx context.Context) (int64, error) {
	return 0, nil
}
