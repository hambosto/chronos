package delivery_test

import (
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/delivery"
)

// TestNextInterval pins the outbox retry schedule (§92(8)):
// 1s initial, coeff 2.0, 1h cap, no jitter.
func TestNextInterval(t *testing.T) {
	t.Parallel()
	cases := []struct {
		attempt int32
		want    time.Duration
	}{
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{12, 2048 * time.Second},
		{13, time.Hour},
		{100, time.Hour},
	}
	for _, tc := range cases {
		if got := delivery.NextInterval(tc.attempt); got != tc.want {
			t.Errorf("NextInterval(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}
