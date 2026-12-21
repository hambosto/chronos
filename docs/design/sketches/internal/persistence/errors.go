package persistence

// ErrNoRows is the not-found sentinel every repository returns.
// Adapters translate the driver not-found error (pgx.ErrNoRows) to
// this value with errors.Is-compatible wrapping, so callers never
// match driver errors directly.
var ErrNoRows = noRowsError{}

type noRowsError struct{}

func (noRowsError) Error() string { return "persistence: no rows" }
