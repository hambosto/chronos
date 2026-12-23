//go:build integration

package conformance_test

import (
	"strings"
	"testing"

	"github.com/hambosto/chronos/internal/settings"
)

// TestConformance_L02_limits proves the landed limit surface (M1.5):
// identifier length boundaries with the Appendix A default. Payload,
// history and pending checkers land with workflow start (M1.6) and
// extend this scenario there; dynamic overrides land with D01.
func TestConformance_L02_limits(t *testing.T) {
	lim := settings.Defaults()
	if got := lim.CheckIdentifier(1000); got.Level != settings.LevelOK {
		t.Errorf("1000 chars: level = %v, want ok", got.Level)
	}
	if got := lim.CheckIdentifier(1001); got.Level != settings.LevelError {
		t.Errorf("1001 chars: level = %v, want error", got.Level)
	}
	if got := lim.CheckIdentifier(len(strings.Repeat("x", 1001))); got.Cause != "IdentifierTooLong" {
		t.Errorf("cause = %q, want IdentifierTooLong", got.Cause)
	}
	if lim.MaxIDLength != 1000 {
		t.Errorf("maxIDLength = %d, want 1000 (Appendix A)", lim.MaxIDLength)
	}
	if lim.PayloadErrorBytes != 2<<20 || lim.HistoryCountError != 51200 || lim.MaxPendingBridgeCalls != 30 {
		t.Errorf("defaults drifted from Appendix A: %+v", lim)
	}
	if settings.PayloadsTooLargeCause != "PayloadsTooLarge" {
		t.Errorf("cause = %q", settings.PayloadsTooLargeCause)
	}
}
