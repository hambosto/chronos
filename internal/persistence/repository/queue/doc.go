// Package queue is the task-queue repository (queue_tasks, timer_tasks,
// outbox_tasks): claims with FOR UPDATE SKIP LOCKED. Task queue claim
// mechanics live in task_queue_claim.go (section 18.1).
package queue
