package settings_test

import (
	"testing"

	"github.com/hambosto/chronos/internal/settings"
)

// TestLimitsCheckers pins the Appendix A threshold boundaries
// (L02): each checker just below/at/above its warn and error
// thresholds.
func TestLimitsCheckers(t *testing.T) {
	t.Parallel()
	limits := settings.Defaults()

	// identifierOver is the one case name also referenced by the
	// warn-flag exception below.
	const identifierOver = "identifier over"

	type limitCase struct {
		name  string
		cause string
		got   settings.Verdict
		want  settings.Level
	}
	cases := []limitCase{
		{"identifier ok", "", limits.CheckIdentifier(1000), settings.LevelOK},
		{identifierOver, "IdentifierTooLong", limits.CheckIdentifier(1001), settings.LevelError},
		{"payload ok", "", limits.CheckPayload(settings.PayloadWarnBytesValue - 1), settings.LevelOK},
		{"payload at warn threshold ok", "", limits.CheckPayload(settings.PayloadWarnBytesValue), settings.LevelOK},
		{"payload warn", settings.PayloadSizeWarnCause, limits.CheckPayload(settings.PayloadWarnBytesValue + 1), settings.LevelWarn},
		{"payload at error threshold warns", settings.PayloadSizeWarnCause, limits.CheckPayload(settings.PayloadErrorBytesValue), settings.LevelWarn},
		{"payload error", settings.PayloadsTooLargeCause, limits.CheckPayload(settings.PayloadErrorBytesValue + 1), settings.LevelError},
		{"count ok", "", limits.CheckHistoryCount(settings.HistoryCountWarnValue - 1), settings.LevelOK},
		{"count warn", "HistoryCountWarnValue", limits.CheckHistoryCount(settings.HistoryCountWarnValue), settings.LevelWarn},
		{"count error", "HistoryCountLimitExceeded", limits.CheckHistoryCount(settings.HistoryCountErrorValue), settings.LevelError},
		{"size ok", "", limits.CheckHistorySize(settings.HistorySizeWarnValue - 1), settings.LevelOK},
		{"size warn", "HistorySizeWarn", limits.CheckHistorySize(settings.HistorySizeWarnValue), settings.LevelWarn},
		{"size error", "HistorySizeLimitExceeded", limits.CheckHistorySize(settings.HistorySizeErrorValue), settings.LevelError},
		{"pending ok", "", limits.CheckPending(2000, limits.MaxPendingActivities, "PendingActivitiesLimitExceeded"), settings.LevelOK},
		{"pending over", "PendingActivitiesLimitExceeded", limits.CheckPending(2001, limits.MaxPendingActivities, "PendingActivitiesLimitExceeded"), settings.LevelError},
		{"inflight ok", "", limits.CheckInFlightUpdates(10), settings.LevelOK},
		{"inflight over", "InFlightUpdatesLimitExceeded", limits.CheckInFlightUpdates(11), settings.LevelError},
		{"transaction ok", "", limits.CheckTransaction(settings.TransactionBytesValue), settings.LevelOK},
		{"transaction over", "TransactionTooLarge", limits.CheckTransaction(settings.TransactionBytesValue + 1), settings.LevelError},
	}
	for _, tc := range cases {
		if tc.got.Level != tc.want || tc.got.Cause != tc.cause {
			t.Errorf("%s: verdict = %+v, want level %v cause %q", tc.name, tc.got, tc.want, tc.cause)
		}
		if tc.want != settings.LevelOK && !tc.got.Warn && tc.name != identifierOver {
			t.Errorf("%s: warn flag = false, want true at/above threshold", tc.name)
		}
	}
	if limits.RolloverSuggested(settings.HistoryCountSuggestValue-1, 0) {
		t.Error("suggest below count threshold, want false")
	}
	if !limits.RolloverSuggested(settings.HistoryCountSuggestValue, 0) {
		t.Error("suggest at count threshold, want true")
	}
	if !limits.RolloverSuggested(0, settings.HistorySizeSuggestValue) {
		t.Error("suggest at size threshold, want true")
	}
	if limits.HistoryErrorCheckpoint(settings.HistoryCountErrorValue-1, 0) {
		t.Error("checkpoint below count threshold, want false")
	}
	if !limits.HistoryErrorCheckpoint(0, settings.HistorySizeErrorValue) {
		t.Error("checkpoint at size threshold, want true")
	}
	if limits.PayloadWarnBytes != settings.PayloadWarnBytesValue || limits.MaxPendingBridgeCalls != 30 {
		t.Error("defaults snapshot drifted from Appendix A constants")
	}
}
