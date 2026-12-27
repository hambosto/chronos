-- M0-M6 parity audit: absolute chain expiration for workflow
-- retry/rollover successors (upstream
-- WorkflowExecutionExpirationTime carried across the chain,
-- service/history/workflow/retry.go:306-309). First run stores
-- start_time + execution_timeout; successors inherit it verbatim
-- and arm their execution-timeout timer at the absolute instant.

ALTER TABLE executions
  ADD COLUMN execution_expiration timestamptz;
