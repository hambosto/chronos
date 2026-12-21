// Package execution is the execution-row repository:
// current_executions/executions state transitions at the expected
// db_version, built by the bundle's single transaction. Files:
// The sketch ships execution.go (type + constructor) only;
// execution_state.go (state reads/writes) and execution_close.go
// (close transitions) land with the implementing task (section 18.1).
package execution
