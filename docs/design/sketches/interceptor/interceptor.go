// Package interceptor is the interceptor API sketch (section 9.3, T07).
//
// Files (section 18.1): interceptor.go only — the chain func types are the one interceptor concern, kept together under the tiny-cohesive exception (section 18.1(f)).
package interceptor

import (
	"context"

	"chronos/design/sketches/workflow"
)

// Handler is the next step in an interceptor chain.
//
// interceptor.go is the package's only file: the chain func types
// are the one interceptor concern (section 18.1(f) tiny-cohesive).
type Handler func(ctx context.Context, req any) (any, error)

// ClientInterceptor wraps client RPCs.
type ClientInterceptor func(ctx context.Context, method string, req any, next Handler) (any, error)

// WorkflowInterceptor wraps workflow execution inside the sandbox.
type WorkflowInterceptor func(ctx workflow.Context, fn func(workflow.Context) error) error

// ActivityInterceptor wraps activity execution.
type ActivityInterceptor func(ctx context.Context, name string, fn func(context.Context) error) error

// WorkerInterceptor wraps worker task execution.
type WorkerInterceptor func(ctx context.Context, taskKind string, fn func(context.Context) error) error
