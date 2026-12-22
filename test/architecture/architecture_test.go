package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/hambosto/chronos"

// TestArchitectureBoundaries enforces the section 17.2 dependency rules for
// the packages that exist today and holds the full section 17.1 tree as
// expected-package data: no path outside the list may exist yet, and a
// package joins the import allowlists only when its owning task lands it.
func TestArchitectureBoundaries(t *testing.T) {
	t.Parallel()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))

	expected := map[string]bool{"cmd/chronos": true}
	for _, name := range []string{
		"bootstrap", "configuration", "observability", "authentication",
		"authorization", "attribution", "execution", "dispatch", "scheduling",
		"deadline", "delivery", "catalog", "settings", "registry", "control",
		"release", "bridge", "session", "completion", "rules", "virtual",
		"jobs", "concurrency", "approval", "declarative", "archiving", "quota",
		"alerting", "offload", "provisioning", "restore", "stream",
		"administration", "diagnostics", "persistence", "gateway", "command",
		"wire",
	} {
		expected["internal/"+name] = true
	}
	banned := map[string]bool{
		"utils": true, "common": true, "helpers": true,
		"types": true, "interfaces": true, "models": true,
	}
	// Internal imports allowed per package (prefix match). Packages not
	// listed may import no internal package; owning tasks extend this.
	internalAllowed := map[string][]string{
		"cmd/chronos": {
			modulePath + "/internal/bootstrap",
			modulePath + "/internal/configuration",
		},
		"internal/bootstrap":     {modulePath + "/internal/"},
		"internal/configuration": {},
	}
	// External module prefixes allowed per package (prefix match).
	externalAllowed := map[string][]string{
		"internal/bootstrap":     {"golang.org/x/sync"},
		"internal/configuration": {"github.com/spf13/viper"},
	}

	packages := map[string][]string{}
	for _, tree := range []string{"cmd", "internal", "test"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			if rel == "." {
				return nil
			}
			entries, readErr := os.ReadDir(path)
			if readErr != nil {
				return readErr
			}
			var files []string
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
					files = append(files, filepath.Join(path, e.Name()))
				}
			}
			packages[rel] = files
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", tree, err)
		}
	}
	if len(packages) == 0 {
		t.Fatal("no packages found under cmd/, internal/, test/")
	}

	dirs := make([]string, 0, len(packages))
	for dir := range packages {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	parseImports := func(path string) []string {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		var imports []string
		for _, spec := range parsed.Imports {
			unquoted, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("import path %s in %s: %v", spec.Path.Value, path, err)
			}
			imports = append(imports, unquoted)
		}
		return imports
	}
	matchesAny := func(importPath string, prefixes []string) bool {
		for _, prefix := range prefixes {
			if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") {
				return true
			}
		}
		return false
	}

	for _, dir := range dirs {
		if dir == "cmd" || dir == "internal" || dir == "test" {
			continue // scan roots themselves are not packages
		}
		files := packages[dir]
		name := filepath.Base(dir)
		if banned[name] {
			t.Errorf("%s: banned dumping-ground package name %q (section 17.2)", dir, name)
		}
		if len(files) == 0 {
			t.Errorf("%s: empty directory (placeholder ban, section 17.2)", dir)
			continue
		}
		inProductTree := strings.HasPrefix(dir, "cmd/") || strings.HasPrefix(dir, "internal/")
		if inProductTree && dir != "cmd" && dir != "internal" {
			if !expected[dir] {
				t.Errorf("%s: package not in the expected section 17.1 list", dir)
			}
			hasImpl := false
			for _, f := range files {
				if !strings.HasSuffix(f, "_test.go") {
					hasImpl = true
				}
			}
			if !hasImpl {
				t.Errorf("%s: no non-test Go files (placeholder package)", dir)
			}
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			for _, imp := range parseImports(f) {
				firstSegment, _, _ := strings.Cut(imp, "/")
				if !strings.Contains(firstSegment, ".") {
					continue // standard library always allowed
				}
				if imp == modulePath || strings.HasPrefix(imp, modulePath+"/") {
					rest := strings.TrimPrefix(imp, modulePath+"/")
					switch {
					case strings.HasPrefix(rest, "internal/"):
						if !matchesAny(imp, internalAllowed[dir]) {
							t.Errorf("%s: import %s not allowed for this package (section 17.2)", dir, imp)
						}
					case strings.HasPrefix(rest, "sdk/"), strings.HasPrefix(rest, "api/"):
						t.Errorf("%s: root-module packages must not import %s at M0.1", dir, imp)
					default:
						t.Errorf("%s: unexpected in-module import %s", dir, imp)
					}
					continue
				}
				if !matchesAny(imp, externalAllowed[dir]) {
					t.Errorf("%s: external import %s not in the per-package allowlist (section 17.2)", dir, imp)
				}
			}
		}
	}

	gitignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "go.work") {
		t.Error(".gitignore must contain go.work (local-dev only, never committed)")
	}
}
