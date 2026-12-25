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

// ErrNamespaceExists reports a duplicate namespace name.
var ErrNamespaceExists = errors.New("administration: namespace already exists")

// ErrInvalidRetention reports a retention outside the allowed range.
var ErrInvalidRetention = errors.New("administration: retention must be at least 1h (local) or 24h (global), and non-zero")

// ErrDeleteNotConfirmed reports a namespace delete without confirm=true.
var ErrDeleteNotConfirmed = errors.New("administration: namespace delete requires confirm=true")

// ErrNilContext reports a nil context (section 18.3).
var ErrNilContext = errors.New("administration: context must not be nil")

// ErrInvalidName reports an empty or over-long namespace name.
var ErrInvalidName = errors.New("administration: invalid namespace name")

// Retention bounds (Appendix A): default 72h, minimum 1h local / 24h global.
const (
	DefaultRetentionSeconds   = 72 * 60 * 60
	MinRetentionLocalSeconds  = 60 * 60
	MinRetentionGlobalSeconds = 24 * 60 * 60
)

// Namespace is the administration view of a namespace row.
type Namespace struct {
	Data             map[string]string
	Name             string
	State            string
	Description      string
	ActiveCluster    string
	RetentionSeconds int64
	ID               uuid.UUID
	IsGlobal         bool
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
