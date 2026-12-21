// Package queue is the task-queue repository (queue_tasks):
// claims with FOR UPDATE SKIP LOCKED, completion, failure. Files:
// task_queue.go (type + constructor), task_queue_claim.go
// (claim mechanics), task_queue_complete.go (completion/failure) — one
// concern per file (section 18.1).
package queue
