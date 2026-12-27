//go:build integration

package conformance_test

import (
	"strings"
	"testing"

	"github.com/hambosto/chronos/internal/settings"
)

// TestConformance_L02_limits proves the landed limit surface (M1.5):
// boundary evaluation for identifier, payload, history count/size and
// transaction bytes with warning flags and typed causes. Dynamic
// overrides land with D01; remaining families land with their owning
// milestones (DECISIONS section 61).
func TestConformance_L02_limits(t *testing.T) {
	t.Parallel()
	lim := settings.Defaults()
	cases := []struct {
		name  string
		check func() settings.Verdict
		want  settings.Level
	}{
		{
			"payload below warn",
			func() settings.Verdict {
				return lim.CheckPayload(100)
			},
			settings.LevelOK,
		},
		{
			// Upstream CheckEventBlobSizeLimit uses strict
			// greater-than at both thresholds
			// (common/util.go:623-635).
			"payload at warn threshold ok",
			func() settings.Verdict {
				return lim.CheckPayload(lim.PayloadWarnBytes)
			},
			settings.LevelOK,
		},
		{
			"payload over warn",
			func() settings.Verdict {
				return lim.CheckPayload(lim.PayloadWarnBytes + 1)
			},
			settings.LevelWarn,
		},
		{
			"payload at error threshold warns",
			func() settings.Verdict {
				return lim.CheckPayload(lim.PayloadErrorBytes)
			},
			settings.LevelWarn,
		},
		{
			"payload over error",
			func() settings.Verdict {
				return lim.CheckPayload(lim.PayloadErrorBytes + 1)
			},
			settings.LevelError,
		},
		{
			"history count warn",
			func() settings.Verdict {
				return lim.CheckHistoryCount(10240)
			},
			settings.LevelWarn,
		},
		{
			"history count error",
			func() settings.Verdict {
				return lim.CheckHistoryCount(51200)
			},
			settings.LevelError,
		},
		{
			"history size warn",
			func() settings.Verdict {
				return lim.CheckHistorySize(10 << 20)
			},
			settings.LevelWarn,
		},
		{
			"history size error",
			func() settings.Verdict {
				return lim.CheckHistorySize(50 << 20)
			},
			settings.LevelError,
		},
		{
			"transaction at cap",
			func() settings.Verdict {
				return lim.CheckTransaction(4 << 20)
			},
			settings.LevelOK,
		},
		{
			"transaction over cap",
			func() settings.Verdict {
				return lim.CheckTransaction((4 << 20) + 1)
			},
			settings.LevelError,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.check()
			if got.Level != tc.want {
				t.Errorf("%s: level = %v, want %v (cause %q)", tc.name, got.Level, tc.want, got.Cause)
			}
			if tc.want == settings.LevelError && got.Cause == "" {
				t.Errorf("%s: error verdict must carry a cause", tc.name)
			}
			if tc.want != settings.LevelOK && !got.Warn {
				t.Errorf("%s: warn-or-error verdict must set Warn", tc.name)
			}
		})
	}
	// Identifier boundaries (Appendix A MaxIDLength = 1000).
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
		t.Errorf("MaxIDLength = %d, want 1000 (Appendix A)", lim.MaxIDLength)
	}
	// Defaults match Appendix A.
	if lim.PayloadWarnBytes != 512<<10 || lim.PayloadErrorBytes != 2<<20 {
		t.Errorf("payload defaults drifted: %+v", lim)
	}
	if lim.HistoryCountWarn != 10240 || lim.HistoryCountError != 51200 {
		t.Errorf("history count defaults drifted: %+v", lim)
	}
	if lim.HistorySizeWarn != 10<<20 || lim.HistorySizeError != 50<<20 {
		t.Errorf("history size defaults drifted: %+v", lim)
	}
	if lim.TransactionBytes != 4<<20 || lim.MaxPendingBridgeCalls != 30 {
		t.Errorf("transaction/bridge defaults drifted: %+v", lim)
	}
	if settings.PayloadsTooLargeCause != "PayloadsTooLarge" {
		t.Errorf("cause = %q", settings.PayloadsTooLargeCause)
	}
	if got := lim.CheckPayload(lim.PayloadErrorBytes + 1); got.Cause != settings.PayloadsTooLargeCause {
		t.Errorf("payload error cause = %q, want PayloadsTooLarge", got.Cause)
	}
}
