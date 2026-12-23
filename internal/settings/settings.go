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

// Verdict is one limit evaluation result.
type Verdict struct {
	Level Level
	Warn  bool
	Cause string
}

// PayloadsTooLargeCause is the workflow-task failure cause for
// oversized payloads (Appendix D.2/D.5 #37, Activity task #1).
const PayloadsTooLargeCause = "PayloadsTooLarge"

// Limits holds the Appendix A defaults. Payload/history/pending
// checkers land with workflow start (M1.6), their owning task.
type Limits struct {
	PayloadWarnBytes      int64
	PayloadErrorBytes     int64
	APIMessageBytes       int64
	TransactionBytes      int64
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

// Defaults returns the Appendix A values.
func Defaults() Limits {
	return Limits{
		PayloadWarnBytes:      512 << 10,
		PayloadErrorBytes:     2 << 20,
		APIMessageBytes:       4 << 20,
		TransactionBytes:      4 << 20,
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
}

// CheckIdentifier evaluates an identifier length (limit.maxIDLength).
// Namespace names are identifiers (Appendix A: namespace included).
func (l Limits) CheckIdentifier(length int) Verdict {
	if int64(length) > int64(l.MaxIDLength) {
		return Verdict{Level: LevelError, Cause: "IdentifierTooLong"}
	}
	return Verdict{Level: LevelOK}
}
