package repository

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
)

// Repositories implements the administration slice's Transaction
// surface
// (section 18a.6): 1:1 delegation to the namespaces repository,
// translating generated rows to administration values at this
// adapter boundary (section 18.2). Method names that would collide
// with struct fields take the slice's request structs.

// InsertNamespace inserts one namespace row.
func (r Repositories) InsertNamespace(ctx context.Context, req *administration.InsertNamespace) error {
	record := req.Namespace
	dataJSON, err := json.Marshal(record.Data, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("repository: marshal namespace data: %w", err)
	}
	if record.Data == nil {
		dataJSON = nil
	}
	err = r.Namespaces.Insert(ctx, &namespace.InsertParams{
		ID:               record.ID,
		Name:             record.Name,
		RetentionSeconds: record.RetentionSeconds,
		Description:      record.Description,
		IsGlobal:         record.IsGlobal,
		ActiveCluster:    record.ActiveCluster,
		Data:             dataJSON,
		CreatedAt:        req.CreatedAt,
	})
	if err != nil {
		if errors.Is(err, namespace.ErrNameTaken) {
			return administration.ErrNamespaceExists
		}
		return fmt.Errorf("insert namespace: %w", err)
	}
	return nil
}

// NamespaceByName returns one namespace by name.
func (r Repositories) NamespaceByName(ctx context.Context, name string) (administration.Namespace, error) {
	row, err := r.Namespaces.GetByName(ctx, name)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return administration.Namespace{}, administration.ErrNamespaceNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return administration.Namespace{}, administration.ErrNamespaceNotFound
		}
		return administration.Namespace{}, fmt.Errorf("repository: namespace by name: %w", err)
	}
	return r.Namespace(&row), nil
}

// NamespaceByID returns one namespace by ID.
func (r Repositories) NamespaceByID(ctx context.Context, id uuid.UUID) (administration.Namespace, error) {
	row, err := r.Namespaces.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return administration.Namespace{}, administration.ErrNamespaceNotFound
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return administration.Namespace{}, administration.ErrNamespaceNotFound
		}
		return administration.Namespace{}, fmt.Errorf("repository: namespace by id: %w", err)
	}
	return r.Namespace(&row), nil
}

// ListNamespaces returns namespaces in name order.
func (r Repositories) ListNamespaces(ctx context.Context, listQuery administration.ListNamespacesQuery) ([]administration.Namespace, error) {
	rows, err := r.Namespaces.List(ctx, listQuery.Prefix, listQuery.Offset, listQuery.Limit)
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	out := make([]administration.Namespace, 0, len(rows))
	for i := range rows {
		out = append(out, r.Namespace(&rows[i]))
	}
	if listQuery.NameAfter != "" {
		filtered := out[:0]
		for idx := range out {
			if out[idx].Name > listQuery.NameAfter {
				filtered = append(filtered, out[idx])
			}
		}
		out = filtered
	}
	return out, nil
}

// UpdateNamespace updates one namespace row.
func (r Repositories) UpdateNamespace(ctx context.Context, req *administration.Namespace) error {
	dataJSON, err := json.Marshal(req.Data, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("repository: marshal namespace data: %w", err)
	}
	if req.Data == nil {
		dataJSON = nil
	}
	err = r.Namespaces.Update(ctx, &query.UpdateNamespaceParams{
		ID:                            req.ID,
		RetentionSeconds:              req.RetentionSeconds,
		Description:                   &req.Description,
		IsGlobal:                      req.IsGlobal,
		ActiveCluster:                 &req.ActiveCluster,
		Archival:                      req.Archival,
		Data:                          dataJSON,
		State:                         req.State,
		RestoreRecord:                 req.RestoreRecord,
		CapabilityOverrides:           req.CapabilityOverrides,
		CustomIndexedAttributeAliases: req.CustomIndexedAttributeAliases,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return administration.ErrNamespaceNotFound
		}
		return fmt.Errorf("update namespace: %w", err)
	}
	return nil
}

// Namespace converts one generated namespace row at the adapter boundary.
func (r Repositories) Namespace(row *query.Namespace) administration.Namespace {
	out := administration.Namespace{
		ID:                            row.ID,
		Name:                          row.Name,
		State:                         row.State,
		RetentionSeconds:              row.RetentionSeconds,
		IsGlobal:                      row.IsGlobal,
		Archival:                      row.Archival,
		RestoreRecord:                 row.RestoreRecord,
		CapabilityOverrides:           row.CapabilityOverrides,
		CustomIndexedAttributeAliases: row.CustomIndexedAttributeAliases,
	}
	if row.Description != nil {
		out.Description = *row.Description
	}
	if row.ActiveCluster != nil {
		out.ActiveCluster = *row.ActiveCluster
	}
	if row.Data != nil {
		if err := json.Unmarshal(row.Data, &out.Data); err != nil {
			out.Data = map[string]string{}
		}
	}
	return out
}
