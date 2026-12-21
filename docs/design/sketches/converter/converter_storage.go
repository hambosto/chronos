package converter

import (
	"context"
)

// StoreRequest carries one offload store operation. It never carries a
// context.Context; the context is the method's first parameter.
type StoreRequest struct {
	WorkflowID string
	Namespace  string
	Payload    Payload
}

// RetrieveRequest carries one offload retrieve operation.
type RetrieveRequest struct {
	Claim string
}

// SelectRequest carries one driver-selection operation.
type SelectRequest struct {
	Namespace string
	Size      int
}

// StorageDriver stores oversized payloads behind claims.
type StorageDriver interface {
	// Store persists the payload and returns its claim via req.
	Store(ctx context.Context, req StoreRequest) error
	// Retrieve loads the payload stored under claim.
	Retrieve(ctx context.Context, req RetrieveRequest) ([]byte, error)
	// Delete releases the claim.
	Delete(ctx context.Context, claim string) error
}

// StorageDriverSelector chooses the driver for one namespace/size.
type StorageDriverSelector interface {
	// Select returns the driver to use for this namespace and size.
	Select(ctx context.Context, req SelectRequest) (StorageDriver, error)
}

// ExternalStorage configures payload offload.
type ExternalStorage struct {
	Drivers              []StorageDriver
	DriverSelector       StorageDriverSelector
	Concurrency          int // 0 means the documented default
	PayloadSizeThreshold int // 0 means the default threshold; 1 offloads all
}
