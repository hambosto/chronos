// Package execution is the engine: the pure workflow state machine core
// (section 4/17.1) plus the start/describe/history application
// operations. Transition logic is pure values in, events/commands out;
// persistence happens only through the bundle's single transaction
// site (section 18a.6). Core slices import no pgx/transport types.
package execution
