// Package queue is the task-queue repository (queue_tasks):
// claims with FOR UPDATE SKIP LOCKED, completion, failure. The
// sketch ships task_queue.go (type + constructor) and
// task_queue_claim.go (claim mechanics, params mapping inlined —
// private helpers are banned, section 18.2); task_queue_complete.go
// (completion/failure) lands with the
// implementing task — one concern per file (section 18.1).
package queue
