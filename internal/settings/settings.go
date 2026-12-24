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

// Limits holds the Appendix A defaults. Checkers land with the task
// that calls them (DECISIONS section 61): payload/identifier at
// workflow start, history count/size and transaction bytes at history
// append; the remaining families land with their owning milestones.
type Limits struct {
	PayloadWarnBytes      int64
	PayloadErrorBytes     int64
	APIMessageBytes       int64
	TransactionBytes      int64
	HistorySizeWarn       int64
	HistorySizeError      int64
	HistoryCountWarn      int64
	HistoryCountError     int64
	MaxPendingActivities  int64
	MaxPendingBridgeCalls int64
	MaxIDLength           int
	IndexedValueBytes     int
	IndexedStringChars    int
	IndexedTotalBytes     int
	CatalogPageMax        int
}

// defaultLimits is the one Appendix A snapshot; Defaults
// copies it by value (cheap, no per-call construction).
var defaultLimits = Limits{
	PayloadWarnBytes:      512 << 10,
	PayloadErrorBytes:     2 << 20,
	APIMessageBytes:       4 << 20,
	TransactionBytes:      4 << 20,
	HistorySizeWarn:       10 << 20,
	HistorySizeError:      50 << 20,
	HistoryCountWarn:      10240,
	HistoryCountError:     51200,
	MaxPendingActivities:  2000,
	MaxPendingBridgeCalls: 30,
	MaxIDLength:           1000,
	IndexedValueBytes:     2 << 10,
	IndexedStringChars:    255,
	IndexedTotalBytes:     40 << 10,
	CatalogPageMax:        1000,
}

// Defaults returns the Appendix A values.
func Defaults() Limits {
	return defaultLimits
}

// CheckIdentifier evaluates an identifier length (limit.maxIDLength).
// Namespace names are identifiers (Appendix A: namespace included).
func (l Limits) CheckIdentifier(length int) Verdict {
	if int64(length) > int64(l.MaxIDLength) {
		return Verdict{Level: LevelError, Cause: "IdentifierTooLong"}
	}
	return Verdict{Level: LevelOK}
}

// CheckPayload evaluates one payload size against the warn/error
// thresholds (Appendix A pipeline step 2).
func (l Limits) CheckPayload(size int64) Verdict {
	if size >= l.PayloadErrorBytes {
		return Verdict{Level: LevelError, Warn: true, Cause: PayloadsTooLargeCause}
	}
	if size >= l.PayloadWarnBytes {
		return Verdict{Level: LevelWarn, Warn: true, Cause: "PayloadSizeWarn"}
	}
	return Verdict{Level: LevelOK}
}

// CheckHistoryCount evaluates accumulated event count.
func (l Limits) CheckHistoryCount(count int64) Verdict {
	if count >= l.HistoryCountError {
		return Verdict{Level: LevelError, Warn: true, Cause: "HistoryCountLimitExceeded"}
	}
	if count >= l.HistoryCountWarn {
		return Verdict{Level: LevelWarn, Warn: true, Cause: "HistoryCountWarn"}
	}
	return Verdict{Level: LevelOK}
}

// CheckHistorySize evaluates accumulated history bytes.
func (l Limits) CheckHistorySize(size int64) Verdict {
	if size >= l.HistorySizeError {
		return Verdict{Level: LevelError, Warn: true, Cause: "HistorySizeLimitExceeded"}
	}
	if size >= l.HistorySizeWarn {
		return Verdict{Level: LevelWarn, Warn: true, Cause: "HistorySizeWarn"}
	}
	return Verdict{Level: LevelOK}
}

// CheckTransaction evaluates one transaction's write-set size against
// the engine-transaction cap (Appendix A: 4 MiB, independent of the
// transport cap).
func (l Limits) CheckTransaction(size int64) Verdict {
	if size > l.TransactionBytes {
		return Verdict{Level: LevelError, Warn: true, Cause: "TransactionTooLarge"}
	}
	return Verdict{Level: LevelOK}
}
