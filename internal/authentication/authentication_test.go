package authentication_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/authentication"
)

// TestKeyAllows pins the role hierarchy and namespace scoping
// (section 7.13, N02) at the pure-function level.
// TeamAName / TeamBName are the scope fixtures shared below.
const (
	TeamAName = "team-a"
	TeamBName = "team-b"
)

func TestKeyAllows(t *testing.T) {
	t.Parallel()
	systemKey := &authentication.Key{Role: authentication.RoleAdmin, Namespaces: []string{authentication.SystemNamespace}}
	unscoped := &authentication.Key{Role: authentication.RoleReader}
	scopedWriter := &authentication.Key{Role: authentication.RoleWriter, Namespaces: []string{TeamAName}}
	worker := &authentication.Key{Role: authentication.RoleWorker, Namespaces: []string{TeamAName}}

	cases := []struct {
		name      string
		key       *authentication.Key
		namespace string
		role      string
		want      bool
	}{
		{"admin any namespace", systemKey, TeamBName, authentication.RoleAdmin, true},
		{"unscoped reader read", unscoped, TeamBName, authentication.RoleReader, true},
		{"reader cannot write", unscoped, TeamBName, authentication.RoleWriter, false},
		{"writer in scope write", scopedWriter, TeamAName, authentication.RoleWriter, true},
		{"writer out of scope", scopedWriter, TeamBName, authentication.RoleWriter, false},
		{"writer read", scopedWriter, TeamAName, authentication.RoleReader, true},
		{"worker worker only", worker, TeamAName, authentication.RoleWorker, true},
		{"worker cannot read", worker, TeamAName, authentication.RoleReader, false},
		{"writer cannot worker", scopedWriter, TeamAName, authentication.RoleWorker, false},
	}
	for _, tc := range cases {
		if got := tc.key.Allows(tc.namespace, tc.role); got != tc.want {
			t.Errorf("%s: Allows(%q,%q) = %v, want %v", tc.name, tc.namespace, tc.role, got, tc.want)
		}
	}
	if !systemKey.HasSystemRole() {
		t.Error("system-scoped key HasSystemRole = false, want true")
	}
	if unscoped.HasSystemRole() {
		t.Error("unscoped key HasSystemRole = true, want false")
	}
	if got := authentication.HashKey(""); len(got) != 64 {
		t.Errorf("HashKey empty len = %d, want 64 hex chars", len(got))
	}
	if authentication.HashKey("a") == authentication.HashKey("b") {
		t.Error("HashKey collision on distinct inputs")
	}
	svc := authentication.New(nil)
	for _, role := range []string{authentication.RoleAdmin, authentication.RoleOperator, authentication.RoleWriter, authentication.RoleReader, authentication.RoleWorker} {
		if err := svc.RequireValidRole(role); err != nil {
			t.Errorf("RequireValidRole(%q) = %v, want nil", role, err)
		}
	}
	if err := svc.RequireValidRole("bogus"); !errors.Is(err, authentication.ErrInvalidRole) {
		t.Errorf("RequireValidRole(bogus) = %v, want ErrInvalidRole", err)
	}
}
