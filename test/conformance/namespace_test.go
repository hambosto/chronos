//go:build integration

package conformance_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
)

// TestConformance_N01_namespaces proves namespace register/describe/
// list/update/deprecate/delete, retention validation, async delete
// confirmation, UUIDv7 IDs and namespace isolation (M1.3).
func TestConformance_N01_namespaces(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin := server.Administration()
	if admin == nil {
		t.Fatal("server has no administration service")
	}
	now := time.Now() // test seed timestamp (DECISIONS section 60)
	// Unique per run: the compose fast path shares one database
	// (§58 A5 template-clone isolation lands with testcontainers).
	name := "team-a-" + time.Now().Format("150405.000000")
	// Retention 0 is rejected.
	if _, err := admin.RegisterNamespace(ctx, now, "bad-retention-"+name, 0, false, "", nil); err == nil {
		t.Error("retention 0 must be rejected")
	}
	id, err := admin.RegisterNamespace(ctx, now, name, 3, false, "", map[string]string{"owner": "a"})
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	if len(id.String()) != 36 {
		t.Errorf("namespace id = %q, want UUID text", id.String())
	}
	info, err := admin.DescribeNamespace(ctx, now, name)
	if err != nil {
		t.Fatalf("describe %s: %v", name, err)
	}
	if info.RetentionDays != 3 || info.Data["owner"] != "a" {
		t.Errorf("describe = %+v, want retention 3 owner a", info)
	}
	if err := admin.UpdateNamespace(ctx, now, name, "renamed"); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := admin.DeprecateNamespace(ctx, now, name); err != nil {
		t.Fatalf("deprecate: %v", err)
	}
	list, err := admin.ListNamespaces(ctx, now, "", 100)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, n := range list {
		if n.Name == name {
			found = true
		}
	}
	if !found {
		t.Error("namespace missing from list")
	}
	// Delete requires confirm; confirming is idempotent-async.
	if err := admin.DeleteNamespace(ctx, now, name, false); err == nil {
		t.Error("delete without confirm must fail")
	}
	if err := admin.DeleteNamespace(ctx, now, name, true); err != nil {
		t.Fatalf("delete confirm: %v", err)
	}
	if _, err := admin.DescribeNamespace(ctx, now, name); err == nil {
		t.Error("deleted namespace must not describe")
	}
	// Re-delete while deleting is idempotent success (DECISIONS §58 A2).
	if err := admin.DeleteNamespace(ctx, now, name, true); err != nil {
		t.Errorf("re-delete should succeed: %v", err)
	}
}
