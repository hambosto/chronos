package execution

// RowStore surface (section 18.2): the execution-row port,
// declared with the Execution types it carries.

import (
	"context"
	"time"
	"uuid"
)

// RowStore is the execution-row surface: lock, read,
// insert, and CAS-update one execution row.
type RowStore interface {
	// LockExecution locks one execution row for update.
	LockExecution(ctx context.Context, in Key) (Execution, error)
	// LockClosedExecutions locks retained closed executions, newest first.
	LockClosedExecutions(ctx context.Context, in WorkflowKey) ([]Execution, error)
	// ExecutionByRequestID returns the execution a transport request_id started.
	ExecutionByRequestID(ctx context.Context, in RequestIDKey) (Execution, error)
	// ExecutionSnapshot reads one execution row without locking.
	ExecutionSnapshot(ctx context.Context, in Key) (Execution, error)
	// InsertExecution inserts one execution row.
	InsertExecution(ctx context.Context, in *Execution) error
	// UpdateExecution applies one CAS execution-state update.
	UpdateExecution(ctx context.Context, in *Write) error
}

// WorkflowKey identifies one workflow ID inside a namespace.
type WorkflowKey struct {
	WorkflowID  string
	NamespaceID uuid.UUID
}

// Key identifies one execution row.
type Key struct {
	WorkflowID  string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// RequestIDKey identifies a transport-level start retry.
type RequestIDKey struct {
	WorkflowID  string
	RequestID   string
	NamespaceID uuid.UUID
}

// Execution is the execution state carried across the port.
type Execution struct {
	StartTime           time.Time
	StartDelayS         *int32
	ActivityID          *string
	ResetFromRunID      *uuid.UUID
	AffinityQueue       *string
	ReleaseName         *string
	Behavior            *string
	PinnedBuild         *string
	RolledFromRunID     *uuid.UUID
	CloseTime           *time.Time
	ExecutionExpiration *time.Time
	ActivityType        *string
	AffinityWorker      *string
	ExecutionTimeoutS   *int32
	RunTimeoutS         *int32
	WorkflowType        string
	WorkflowID          string
	Status              string
	State               string
	TaskQueue           string
	Kind                string
	SessionBinding      []byte
	RetryPolicy         []byte
	Annotations         []byte
	IndexedAttributes   []byte
	UserMetadata        []byte
	Parent              []byte
	ClosedByPrincipal   []byte
	SpeculativeTask     []byte
	BuildOverride       []byte
	LastWorkerPrincipal []byte
	StartedByPrincipal  []byte
	MutableState        []byte
	PauseInfo           []byte
	VirtualTime         []byte
	HistoryBytes        int64
	NextEventID         int64
	HistoryLength       int64
	Version             int64
	DBVersion           int64
	TaskTimeoutS        int32
	Attempt             int32
	PriorityKey         int16
	NamespaceID         uuid.UUID
	FirstRunID          uuid.UUID
	RunID               uuid.UUID
	Paused              bool
}

// Write is one CAS execution-state update.
type Write struct {
	Row               *Execution
	ExpectedDBVersion int64
}
