package converter_test

import (
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/converter"
)

// TestPayloadDurationRoundTrip pins the json/v2 Duration
// registration: user payloads carrying time.Duration fields
// keep the v1 wire form (nanoseconds as a JSON number).
func TestPayloadDurationRoundTrip(t *testing.T) {
	t.Parallel()
	type job struct {
		Name string        `json:"name"`
		Wait time.Duration `json:"wait_ns"`
	}
	c := converter.NewJSONConverter()
	p, err := c.ToPayload(job{Wait: 1500 * time.Millisecond, Name: "x"})
	if err != nil {
		t.Fatalf("ToPayload: %v", err)
	}
	if got, want := string(p.Data), `{"name":"x","wait_ns":1500000000}`; got != want {
		t.Fatalf("payload = %s, want %s", got, want)
	}
	var out job
	if err := c.FromPayload(p, &out); err != nil {
		t.Fatalf("FromPayload: %v", err)
	}
	if out.Wait != 1500*time.Millisecond || out.Name != "x" {
		t.Fatalf("round trip = %+v, want wait 1.5s name x", out)
	}
}
