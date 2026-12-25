package execution

// CatalogStore surface (section 18.2): the visibility-catalog
// port, declared with the Catalog types it carries.

import (
	"context"
	"time"
	"uuid"
)

// CatalogStore is the visibility-catalog surface: lock, insert,
// update, and attribute-definition reads.
type CatalogStore interface {
	// LockCatalog locks one catalog row for update.
	LockCatalog(ctx context.Context, in CatalogKey) (Catalog, error)
	// InsertCatalog inserts one catalog row.
	InsertCatalog(ctx context.Context, in *Catalog) error
	// UpdateCatalog updates one catalog row.
	UpdateCatalog(ctx context.Context, in *Catalog) error
	// ListIndexedAttributeDefs lists one namespace's
	// registered typed attributes (W14 validation).
	ListIndexedAttributeDefs(ctx context.Context, in CatalogKey) ([]IndexedAttributeDef, error)
}

// CatalogKey identifies one catalog row.
type CatalogKey struct {
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// IndexedAttributeDef is one registered typed attribute
// (section 7.11; CRUD lands M7.2).
type IndexedAttributeDef struct {
	Name string
	Type string
}

// Catalog is the catalog projection carried across the port.
type Catalog struct {
	StartTime            time.Time
	RootRunID            *string
	ExecutionTime        *time.Time
	VersioningBehavior   *string
	Build                *string
	ActivityID           *string
	ActivityType         *string
	BatchNamespace       *string
	ReleaseName          *string
	RootWorkflowID       *string
	ParentRunID          *string
	BatchUser            *string
	CloseTime            *time.Time
	HistoryLength        *int64
	HistorySizeBytes     *int64
	StateTransitionCount *int64
	ParentWorkflowID     *string
	Status               string
	WorkflowType         string
	TaskQueue            string
	WorkflowID           string
	Kind                 string
	IndexedAttributes    []byte
	Principal            []byte
	UsedBuilds           []string
	Annotations          []byte
	ExternalPayloadSize  int64
	ExternalPayloadCount int32
	NamespaceID          uuid.UUID
	RunID                uuid.UUID
	Paused               bool
}
