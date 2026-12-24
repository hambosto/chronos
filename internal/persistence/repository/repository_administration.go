package repository

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	namespaceRepo "github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/jackc/pgx/v5"
)

// Repositories implements the administration slice's Tx surface
// (section 18a.6): 1:1 delegation to the namespaces repository,
// translating generated rows to administration values at this
// adapter boundary (section 18.2). Method names that would collide
// with struct fields take the slice's request structs.

// InsertNamespace inserts one namespace row.
func (r Repositories) InsertNamespace(ctx context.Context, in administration.InsertNamespace) error {
	ns := in.Namespace
	dataJSON, err := json.Marshal(ns.Data, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("repository: marshal namespace data: %w", err)
	}
	if ns.Data == nil {
		dataJSON = nil
	}
	err = r.Namespaces.Insert(ctx, namespaceRepo.InsertParams{
		ID: ns.ID, Name: ns.Name, RetentionSeconds: ns.RetentionSeconds,
		Description: ns.Description, IsGlobal: ns.IsGlobal,
		ActiveCluster: ns.ActiveCluster, Data: dataJSON, CreatedAt: in.CreatedAt,
	})
	if err != nil {
		if errors.Is(err, namespaceRepo.ErrNameTaken) {
			return administration.ErrNamespaceExists
		}
		return err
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
	return r.Namespace(row), nil
}

// ListNamespaces returns namespaces in name order.
func (r Repositories) ListNamespaces(ctx context.Context, in administration.ListNamespacesQuery) ([]administration.Namespace, error) {
	rows, err := r.Namespaces.List(ctx, in.Prefix, in.Offset, in.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]administration.Namespace, 0, len(rows))
	for _, row := range rows {
		out = append(out, r.Namespace(row))
	}
	return out, nil
}

// UpdateNamespace updates one namespace row.
func (r Repositories) UpdateNamespace(ctx context.Context, in administration.Namespace) error {
	dataJSON, err := json.Marshal(in.Data, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("repository: marshal namespace data: %w", err)
	}
	if in.Data == nil {
		dataJSON = nil
	}
	err = r.Namespaces.Update(ctx, query.UpdateNamespaceParams{
		ID: in.ID, RetentionSeconds: in.RetentionSeconds, Description: &in.Description,
		IsGlobal: in.IsGlobal, ActiveCluster: &in.ActiveCluster,
		Archival: nil, Data: dataJSON, State: in.State,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return administration.ErrNamespaceNotFound
		}
		return err
	}
	return nil
}

// Namespace converts one generated namespace row at the adapter boundary.
func (r Repositories) Namespace(row query.Namespace) administration.Namespace {
	out := administration.Namespace{
		ID: row.ID, Name: row.Name, State: row.State,
		RetentionSeconds: row.RetentionSeconds, IsGlobal: row.IsGlobal,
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
