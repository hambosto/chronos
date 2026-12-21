package worker

import "errors"

// ErrClientRequired reports a missing client.
var ErrClientRequired = errors.New("worker: client is required")

// ErrTaskQueueRequired reports a missing task queue.
var ErrTaskQueueRequired = errors.New("worker: task queue is required")

// ErrAutoscalingConflict reports autoscaling combined with fixed poller counts.
var ErrAutoscalingConflict = errors.New("worker: autoscaling pollers conflict with fixed poller counts")

// ErrNegativeSizes reports negative max concurrent sizes.
var ErrNegativeSizes = errors.New("worker: max concurrent sizes must not be negative")

// ErrWorkflowFunctionRequired reports a missing workflow function.
var ErrWorkflowFunctionRequired = errors.New("worker: workflow function is required")

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("worker: activity function is required")

// ErrBridgeHandlerRequired reports a missing bridge handler.
var ErrBridgeHandlerRequired = errors.New("worker: bridge handler is required")

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("worker: context is required")
