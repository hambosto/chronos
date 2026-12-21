// Package queue is the task-queue repository (queue_tasks):
// claims with FOR UPDATE SKIP LOCKED, completion, failure. The
// sketch ships task_queue.go (type + constructor), task_queue_claim.go
// (claim mechanics) and task_queue_params.go (request-to-generated
// mapping); task_queue_complete.go (completion/failure) lands with the
// implementing task — one concern per file (section 18.1).
package queue
