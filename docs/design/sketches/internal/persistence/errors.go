package persistence

// ErrNoRows is the not-found sentinel every repository returns.
// Adapters translate the driver not-found error (pgx.ErrNoRows) to
// this value with errors.Is-compatible wrapping, so callers never
// match driver errors directly.
//
// errors.go owns only the not-found sentinel: the one place driver
// not-found becomes a port error (section 18.2 boundary translation).
var ErrNoRows = noRowsError{}

type noRowsError struct{}

func (noRowsError) Error() string { return "persistence: no rows" }
