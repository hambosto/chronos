// Package execution is the execution-row repository:
// current_executions/executions state transitions at the expected
// db_version, built by the bundle's single transaction. Files:
// execution.go (type + constructor), execution_state.go (state
// reads/writes), execution_close.go (close transitions).
package execution
