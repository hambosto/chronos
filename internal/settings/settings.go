// Package settings owns system-limit defaults and evaluation
// (Appendix A, L02): pure values, no I/O, no globals. Dynamic
// overrides land with D01 (M13b.4); this package is the registry the
// reload actor will feed.
package settings

// Level is a limit evaluation verdict.
type Level int

const (
	// LevelOK is below every threshold.
	LevelOK Level = iota
	// LevelWarn meets a warning threshold (log + flag, operation proceeds).
	LevelWarn
	// LevelError meets an error threshold (reject or fail the task).
	LevelError
)

// Verdict is one limit evaluation result. Warn is set at and above the
// warning threshold (including error verdicts, which crossed it first).
type Verdict struct {
	Cause string
	Level Level
	Warn  bool
}

// PayloadsTooLargeCause is the workflow-task failure cause for
// oversized payloads (Appendix D.2/D.5 #37, Activity task #1).
const PayloadsTooLargeCause = "PayloadsTooLarge"

// PayloadSizeWarnCause is the verdict cause at the payload
// warning threshold (Appendix A pipeline step 2).
const PayloadSizeWarnCause = "PayloadSizeWarn"

// Appendix A limit values (single source; Defaults copies them).
const (
	PayloadWarnBytesValue  = 512 << 10
	PayloadErrorBytesValue = 2 << 20
	APIMessageBytesValue   = 4 << 20
	TransactionBytesValue  = 4 << 20
	HistorySizeWarnValue   = 10 << 20
	HistorySizeErrorValue  = 50 << 20
	HistoryCountWarnValue  = 10240
	HistoryCountErrorValue = 51200
	// SuggestRollover thresholds (Appendix A canonical keys
	// limit.history*.suggest*; DECISIONS §93(11)).
	HistoryCountSuggestValue = 4096
	HistorySizeSuggestValue  = 4 << 20
	MaxTotalUpdatesValue     = 2000
	MaxInFlightUpdatesValue  = 10
	// MaxInFlightUpdatePayloadsValue caps total in-flight update
	// payload bytes (upstream history.maxInFlightUpdatePayloads
	// default 20MiB, zero disables;
	// common/dynamicconfig/constants.go:2771-2775).
	MaxInFlightUpdatePayloadsValue = 20 << 20
	MaxPendingActivitiesValue      = 2000
	MaxPendingChildrenValue        = 2000
	MaxPendingSignalsValue         = 2000
	MaxPendingCancelsValue         = 2000
	MaxSignalsPerExecution         = 10000
	MaxPendingBridgeCallsValue     = 30
	MaxIDLengthValue               = 1000
	IndexedValueBytesValue         = 2 << 10
	IndexedStringCharsValue        = 255
	IndexedTotalBytesValue         = 40 << 10
	CatalogPageMaxValue            = 1000
)

// Limits holds the Appendix A defaults. Checkers land with the task
// that calls them (DECISIONS section 61): payload/identifier at
// workflow start, history count/size and transaction bytes at history
// append; the remaining families land with their owning milestones.
type Limits struct {
	PayloadWarnBytes          int64
	PayloadErrorBytes         int64
	APIMessageBytes           int64
	TransactionBytes          int64
	HistorySizeWarn           int64
	HistorySizeError          int64
	HistoryCountWarn          int64
	HistoryCountError         int64
	HistoryCountSuggest       int64
	HistorySizeSuggest        int64
	MaxTotalUpdates           int64
	MaxInFlightUpdates        int64
	MaxInFlightUpdatePayloads int64
	MaxPendingActivities      int64
	MaxPendingChildren        int64
	MaxPendingSignals         int64
	MaxPendingCancels         int64
	MaxSignalsReceived        int64
	MaxPendingBridgeCalls     int64
	MaxIDLength               int
	IndexedValueBytes         int
	IndexedStringChars        int
	IndexedTotalBytes         int
	CatalogPageMax            int
}

// Defaults returns the one Appendix A snapshot.
func Defaults() Limits {
	return Limits{
		PayloadWarnBytes:          PayloadWarnBytesValue,
		PayloadErrorBytes:         PayloadErrorBytesValue,
		APIMessageBytes:           APIMessageBytesValue,
		TransactionBytes:          TransactionBytesValue,
		HistorySizeWarn:           HistorySizeWarnValue,
		HistorySizeError:          HistorySizeErrorValue,
		HistoryCountWarn:          HistoryCountWarnValue,
		HistoryCountError:         HistoryCountErrorValue,
		HistoryCountSuggest:       HistoryCountSuggestValue,
		HistorySizeSuggest:        HistorySizeSuggestValue,
		MaxTotalUpdates:           MaxTotalUpdatesValue,
		MaxInFlightUpdates:        MaxInFlightUpdatesValue,
		MaxInFlightUpdatePayloads: MaxInFlightUpdatePayloadsValue,
		MaxPendingActivities:      MaxPendingActivitiesValue,
		MaxPendingChildren:        MaxPendingChildrenValue,
		MaxPendingSignals:         MaxPendingSignalsValue,
		MaxPendingCancels:         MaxPendingCancelsValue,
		MaxSignalsReceived:        MaxSignalsPerExecution,
		MaxPendingBridgeCalls:     MaxPendingBridgeCallsValue,
		MaxIDLength:               MaxIDLengthValue,
		IndexedValueBytes:         IndexedValueBytesValue,
		IndexedStringChars:        IndexedStringCharsValue,
		IndexedTotalBytes:         IndexedTotalBytesValue,
		CatalogPageMax:            CatalogPageMaxValue,
	}
}

// CheckIdentifier evaluates an identifier length (limit.MaxIDLength).
// Namespace names are identifiers (Appendix A: namespace included).
func (l *Limits) CheckIdentifier(length int) Verdict {
	if int64(length) > int64(l.MaxIDLength) {
		return Verdict{
			Level: LevelError,
			Cause: "IdentifierTooLong",
		}
	}
	return Verdict{Level: LevelOK}
}

// CheckPayload evaluates one payload size against the warn/error
// thresholds (Appendix A pipeline step 2). Upstream uses strict
// greater-than at both thresholds (common/util.go:623-635:
// warn only when size exceeds warn, error only when exceeds
// error), so exactly-at-threshold is OK/warn respectively.
func (l *Limits) CheckPayload(size int64) Verdict {
	if size > l.PayloadErrorBytes {
		return Verdict{
			Level: LevelError,
			Warn:  true,
			Cause: PayloadsTooLargeCause,
		}
	}
	if size > l.PayloadWarnBytes {
		return Verdict{
			Level: LevelWarn,
			Warn:  true,
			Cause: PayloadSizeWarnCause,
		}
	}
	return Verdict{Level: LevelOK}
}

// RolloverSuggested reports whether history crossed the
// suggest-rollover thresholds (section 7.9): count
// 4,096 or size 4 MiB (§93(11)).
func (l *Limits) RolloverSuggested(count, size int64) bool {
	return count >= l.HistoryCountSuggest || size >= l.HistorySizeSuggest
}

// HistoryErrorCheckpoint reports whether history reached the
// error checkpoint (51,200 events / 50 MiB — the run closes
// with ExecutionFailed{retry_state=history_error}, §92).
func (l *Limits) HistoryErrorCheckpoint(count, size int64) bool {
	return count >= l.HistoryCountError || size >= l.HistorySizeError
}

// CheckHistoryCount evaluates accumulated event count.
func (l *Limits) CheckHistoryCount(count int64) Verdict {
	if count >= l.HistoryCountError {
		return Verdict{
			Level: LevelError,
			Warn:  true,
			Cause: "HistoryCountLimitExceeded",
		}
	}
	if count >= l.HistoryCountWarn {
		return Verdict{
			Level: LevelWarn,
			Warn:  true,
			Cause: "HistoryCountWarnValue",
		}
	}
	return Verdict{Level: LevelOK}
}

// CheckHistorySize evaluates accumulated history bytes.
func (l *Limits) CheckHistorySize(size int64) Verdict {
	if size >= l.HistorySizeError {
		return Verdict{
			Level: LevelError,
			Warn:  true,
			Cause: "HistorySizeLimitExceeded",
		}
	}
	if size >= l.HistorySizeWarn {
		return Verdict{
			Level: LevelWarn,
			Warn:  true,
			Cause: "HistorySizeWarn",
		}
	}
	return Verdict{Level: LevelOK}
}

// CheckPending evaluates one pending-work count against its
// Appendix A cap (activities/children/signals/cancels).
func (l *Limits) CheckPending(count, limit int64, cause string) Verdict {
	if count > limit {
		return Verdict{
			Level: LevelError,
			Warn:  true,
			Cause: cause,
		}
	}
	return Verdict{Level: LevelOK}
}

// CheckInFlightUpdates evaluates the in-flight update count
// (history.maxInFlightUpdates = 10, Appendix A).
func (l *Limits) CheckInFlightUpdates(count int64) Verdict {
	return l.CheckPending(count, l.MaxInFlightUpdates, "InFlightUpdatesLimitExceeded")
}

// CheckTransaction evaluates one transaction's write-set size against
// the engine-transaction cap (Appendix A: 4 MiB, independent of the
// transport cap).
func (l *Limits) CheckTransaction(size int64) Verdict {
	if size > l.TransactionBytes {
		return Verdict{
			Level: LevelError,
			Warn:  true,
			Cause: "TransactionTooLarge",
		}
	}
	return Verdict{Level: LevelOK}
}
