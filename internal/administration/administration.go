// Package administration holds ordinary admin/operator application
// operations used by the API and CLI (section 17.1): namespace
// lifecycle today. Handlers stay thin; state transitions live here
// behind the persistence bundle's single transaction site.
package administration

import (
	"errors"
	"uuid"
)

// Namespace lifecycle states (section 7.13).
const (
	StateRegistered = "registered"
	StateDeleted    = "deleted"
)

// ErrNamespaceNotFound reports an unknown namespace name or id.
var ErrNamespaceNotFound = errors.New("administration: namespace not found")

// Namespace lifecycle states beyond registered/deleted
// (section 7.13/7.30 CHECK values carried through updates).
const (
	StateDeprecated  = "deprecated"
	StateHandover    = "handover"
	StateSoftDeleted = "soft_deleted"
)

// ErrNamespaceExists reports a duplicate namespace name.
var ErrNamespaceExists = errors.New("administration: namespace already exists")

// ErrInvalidRetention reports a retention outside the allowed range.
var ErrInvalidRetention = errors.New("administration: retention must be at least 1h (local) or 24h (global); 0 selects the 72h default")

// ErrDeleteNotConfirmed reports a namespace delete without confirm=true.
var ErrDeleteNotConfirmed = errors.New("administration: namespace delete requires confirm=true")

// ErrNilContext reports a nil context (section 18.3).
var ErrNilContext = errors.New("administration: context must not be nil")

// ErrInvalidName reports an empty or over-long namespace name.
var ErrInvalidName = errors.New("administration: invalid namespace name")

// ErrNamespaceInvalidState reports an operation against a
// namespace in a state that forbids it (upstream
// NamespaceInvalidState, namespace_validator.go:445-465):
// carries the namespace name and current state for the typed
// detail.
var ErrNamespaceInvalidState = errors.New("administration: namespace invalid state")

// NamespaceInvalidStateError carries namespace + state for the
// NamespaceInvalidStateFailure detail.
type NamespaceInvalidStateError struct {
	Namespace string
	State     string
}

// Error returns the sentinel message.
func (e *NamespaceInvalidStateError) Error() string { return ErrNamespaceInvalidState.Error() }

// Unwrap exposes the sentinel for errors.Is.
func (e *NamespaceInvalidStateError) Unwrap() error { return ErrNamespaceInvalidState }

// Retention bounds (Appendix A): default 72h, minimum 1h local / 24h global.
const (
	DefaultRetentionSeconds   = 72 * 60 * 60
	MinRetentionLocalSeconds  = 60 * 60
	MinRetentionGlobalSeconds = 24 * 60 * 60
)

// DefaultListLimit / MaxListLimit bound one namespace list
// page (§8 pagination cap 1,000).
const (
	DefaultListLimit = 100
	MaxListLimit     = 1000
)

// Namespace is the administration view of a namespace row.
//
//nolint:govet // fieldalignment: identity-first field order is the documented view shape; 8 bytes is allocator padding, not a hot-path cost
type Namespace struct {
	Data                          map[string]string
	Archival                      []byte
	CapabilityOverrides           []byte
	RestoreRecord                 []byte
	CustomIndexedAttributeAliases []byte
	Name                          string
	State                         string
	Description                   string
	ActiveCluster                 string
	ID                            uuid.UUID
	RetentionSeconds              int64
	IsGlobal                      bool
}

// UpdateRequest carries one namespace update: optional fields
// (nil = unchanged). ActiveCluster set together with any other
// field is rejected (upstream: active cluster update cannot
// combine with other updates, section 7.13).
type UpdateRequest struct {
	Data             map[string]string
	Description      *string
	ActiveCluster    *string
	RetentionSeconds *int64
	IsGlobal         *bool
	Name             string
}

// RegisterRequest carries one namespace registration. RetentionSeconds
// 0 means the Appendix A default (72h).
type RegisterRequest struct {
	Data             map[string]string
	Name             string
	Description      string
	ActiveCluster    string
	RetentionSeconds int64
	IsGlobal         bool
}

// Service is the namespace administration service (section 17.1). It
// holds no state beyond its persistence port; every operation is one
// transaction stamped by the database (section 18.6).
type Service struct {
	persistence Persistence
}

// New constructs the administration service over its persistence port.
func New(persistence Persistence) *Service {
	return &Service{persistence: persistence}
}
