//go:build integration

package conformance_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/test/testdb"
)

// TestConformance_N01_namespaces proves namespace register/describe/
// list/update/deprecate/delete, retention default and hour floors,
// async delete confirmation, UUIDv7 IDs and namespace isolation
// (M1.3).
func TestConformance_N01_namespaces(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	// The unfiltered-list assertion below is only deterministic on
	// an EMPTY database: the suite shares one DB (isolated by
	// unique names), and ListNamespaces' name-ordered first page
	// (limit 100) drops this test's namespace once >100 namespaces
	// accumulate ahead of it. Boot against a fresh per-test
	// database instead (dropped at cleanup, after server close).
	dsn = testdb.FreshDatabase(t, dsn, "chronos_n01")
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()
	admin := server.Administration()
	if admin == nil {
		t.Fatal("server has no administration service")
	}
	// Unique per run: the compose fast path shares one database
	// (testcontainers template-clone isolation lands in the harness).
	name := "team-a-" + time.Now().Format("150405.000000")
	// Retention below the local floor (1h) is rejected; global floor 24h.
	if _, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             "bad-local-" + name,
		RetentionSeconds: 3599,
	}); !errors.Is(err, administration.ErrInvalidRetention) {
		t.Errorf("local 3599s err = %v, want ErrInvalidRetention", err)
	}
	if _, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             "bad-global-" + name,
		RetentionSeconds: 86399,
		IsGlobal:         true,
	}); !errors.Is(err, administration.ErrInvalidRetention) {
		t.Errorf("global 86399s err = %v, want ErrInvalidRetention", err)
	}
	if _, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             "neg-" + name,
		RetentionSeconds: -1,
	}); !errors.Is(err, administration.ErrInvalidRetention) {
		t.Errorf("negative retention err = %v, want ErrInvalidRetention", err)
	}
	// Retention 0 selects the 72h default.
	id, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name: name,
		Data: map[string]string{"owner": "a"},
	})
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	if got := id.String(); len(got) != 36 || got[14] != '7' {
		t.Errorf("namespace id = %q, want UUIDv7 text", got)
	}
	info, err := admin.DescribeNamespace(ctx, name)
	if err != nil {
		t.Fatalf("describe %s: %v", name, err)
	}
	if info.RetentionSeconds != 259200 || info.Data["owner"] != "a" || info.State != "registered" {
		t.Errorf("describe = %+v, want retention 259200 owner a registered", info)
	}
	// Duplicate name rejected with the exists sentinel.
	if _, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{Name: name}); !errors.Is(err, administration.ErrNamespaceExists) {
		t.Errorf("duplicate register err = %v, want ErrNamespaceExists", err)
	}
	if err := admin.UpdateNamespace(ctx, name, "renamed"); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, err := admin.DescribeNamespace(ctx, name); err != nil || got.Description != "renamed" {
		t.Errorf("after update describe = %+v err=%v, want description renamed", got, err)
	}
	if err := admin.DeprecateNamespace(ctx, name); err != nil {
		t.Fatalf("deprecate: %v", err)
	}
	if got, err := admin.DescribeNamespace(ctx, name); err != nil || got.State != "deprecated" {
		t.Errorf("after deprecate describe = %+v err=%v, want deprecated", got, err)
	}
	list, err := admin.ListNamespaces(ctx, "", 100)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := slices.ContainsFunc(list, func(n administration.Namespace) bool { return n.Name == name })
	if !found {
		t.Error("namespace missing from list")
	}
	// Namespace isolation: a workflow started in team-a's namespace is
	// invisible from a second namespace.
	otherName := "team-b-" + time.Now().Format("150405.000000")
	otherID, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             otherName,
		RetentionSeconds: 3600,
	})
	if err != nil {
		t.Fatalf("register other: %v", err)
	}
	engine := server.Engine()
	runID := uuid.NewV7()
	if _, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  id,
		Namespace:    name,
		WorkflowID:   strings.Repeat("w", 1),
		WorkflowType: "T",
		TaskQueue:    "q",
		RunID:        runID,
		Input:        []byte("{}"),
	}); err != nil {
		t.Fatalf("start in team-a: %v", err)
	}
	if _, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: otherID,
		WorkflowID:  "w",
		RunID:       runID,
	}); !errors.Is(err, execution.ErrExecutionNotFound) {
		t.Errorf("cross-namespace describe err = %v, want ErrExecutionNotFound", err)
	}
	// Delete requires confirm; confirming is idempotent-async.
	if err := admin.DeleteNamespace(ctx, name, false); !errors.Is(err, administration.ErrDeleteNotConfirmed) {
		t.Errorf("delete without confirm err = %v, want ErrDeleteNotConfirmed", err)
	}
	if err := admin.DeleteNamespace(ctx, name, true); err != nil {
		t.Fatalf("delete confirm: %v", err)
	}
	// Upstream: DescribeNamespace is allowed on DELETED (the
	// DELETED-forbidden set excludes describe); the row
	// describes with state=deleted until purge.
	deletedRow, derr := admin.DescribeNamespace(ctx, name)
	if derr != nil || deletedRow.State != administration.StateDeleted {
		t.Errorf("deleted describe = %+v err=%v, want state=deleted", deletedRow, derr)
	}
	if err := admin.UpdateNamespace(ctx, name, "zombie"); !errors.Is(err, administration.ErrNamespaceNotFound) {
		t.Errorf("update deleted err = %v, want ErrNamespaceNotFound", err)
	}
	// Re-delete while deleting is idempotent success (DECISIONS §58 A2).
	if err := admin.DeleteNamespace(ctx, name, true); err != nil {
		t.Errorf("re-delete should succeed: %v", err)
	}
}
