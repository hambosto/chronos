package architecture_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CheckGitignore verifies go.work stays gitignored (local-dev
// only, never committed).
func CheckGitignore(t *testing.T, root string) {
	t.Helper()
	gitignore, err := os.ReadFile(filepath.Join(root, ".gitignore")) //nolint:gosec // root is the repo root by construction (runtime.Caller)
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "go.work") {
		t.Error(".gitignore must contain go.work (local-dev only, never committed)")
	}
}
