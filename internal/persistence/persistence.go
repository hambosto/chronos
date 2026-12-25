// Package persistence holds the shared persistence contracts
// (section 18.7): the boundary sentinels every repository returns,
// and the value types slices carry across the port (Event in
// event.go, claim vocabulary in claim.go). Chronos standardizes on
// ONE backend — PostgreSQL 17 — for both stores (DECISIONS section
// 21/53): the default history/metadata store and the catalog store
// share the one database but are configured and accessed separately.
// Slices declare their own narrow transaction ports (section 18.2);
// this package owns only the shared values and sentinels, never a
// transaction surface.
package persistence

import "errors"

// ErrNilContext reports a nil context passed to a transaction function.
// Every exported entry point rejects a nil context with an error
// (section 18.3), never a panic or silent substitution.
var ErrNilContext = errors.New("persistence: context must not be nil")

// ErrNoRows is the not-found sentinel every repository returns. Adapters
// translate the driver not-found error to this value with errors.Is-
// compatible wrapping, so callers never match driver errors directly
// (section 18.2 boundary translation). It sits at the top of this file
// (section 18.4), the one place driver not-found becomes a port error.
var ErrNoRows = errors.New("persistence: no rows")

// ErrVersionConflict reports a db_version compare-and-swap that found a
// newer version than the caller expected.
var ErrVersionConflict = errors.New("persistence: db_version conflict")
