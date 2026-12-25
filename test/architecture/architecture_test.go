package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	// Persistence layout subpackages (section 17.1): created only by
	// their owning tasks (migrations/pool at M0.4; sql/, query/ and
	// repository/ land with M1.1/M1.2 and extend this list then).
	expected["internal/persistence/migrations"] = true
	expected["internal/persistence/pool"] = true
	expected["internal/persistence/sql"] = true
	expected["internal/persistence/query"] = true
	expected["internal/persistence/repository"] = true
	expected["internal/persistence/repository/apikey"] = true
	expected["internal/persistence/repository/catalog"] = true
	expected["internal/persistence/repository/execution"] = true
	expected["internal/persistence/repository/history"] = true
	expected["internal/persistence/repository/namespace"] = true
	expected["internal/persistence/repository/queue"] = true
	expected["test/testdb"] = true
	banned := map[string]bool{
		"utils": true, "common": true, "helpers": true,
		"types": true, "interfaces": true, "models": true,
	}
	// Internal imports allowed per package (prefix match). Packages not
	// listed may import no internal package; owning tasks extend this.
	internalAllowed := map[string][]string{
		"cmd/chronos": {
			modulePath + "/internal/bootstrap",
		},
		"internal/bootstrap": {modulePath + "/internal"},
		// internal/configuration, internal/observability and
		// internal/persistence import no other internal package.
		// Gateway handlers are adapters: they import core slice types
		// and the shared persistence contracts (Event, sentinels;
		// DECISIONS §66 narrows the section 17.2 gateway row to
		// contracts-only — repositories/query/pool stay banned).
		"internal/gateway": {
			modulePath + "/internal/configuration",
			modulePath + "/internal/administration",
			modulePath + "/internal/authentication",
			modulePath + "/internal/dispatch",
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
			modulePath + "/internal/settings",
		},
		"internal/administration": {
			modulePath + "/internal/settings",
		},
		"internal/authentication": {},
		"internal/persistence/pool": {
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/migrations",
		},
		// The bundle implements each slice's Tx surface (section
		// 18a.6): adapters import core slices, never the reverse.
		"internal/persistence/repository": {
			modulePath + "/internal/administration",
			modulePath + "/internal/authentication",
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
		},
		"internal/persistence/repository/apikey": {
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
		"internal/persistence/repository/catalog": {
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
		"internal/execution": {
			modulePath + "/internal/persistence",
			modulePath + "/internal/settings",
		},
		"internal/dispatch": {
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
		},
		"internal/persistence/repository/execution": {
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
		"internal/persistence/repository/history": {
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
		"internal/persistence/repository/namespace": {
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
		"internal/persistence/repository/queue": {
			modulePath + "/internal/execution",
			modulePath + "/internal/persistence",
			modulePath + "/internal/persistence/query",
		},
	}
	// External module prefixes allowed per package (prefix match).
	externalAllowed := map[string][]string{
		"internal/bootstrap": {
			"golang.org/x/sync", "github.com/prometheus/client_golang", "go.uber.org/zap",
			"connectrpc.com/connect", "github.com/gin-gonic/gin",
			"github.com/ccoveille/go-safecast",
		},
		"internal/configuration": {"github.com/spf13/viper"},
		"internal/gateway": {
			"connectrpc.com/connect", "connectrpc.com/grpchealth", "go.uber.org/zap",
			"github.com/hambosto/chronos/api", "google.golang.org/protobuf",
		},
		"internal/administration":         {"github.com/ccoveille/go-safecast", "uuid"},
		"internal/authentication":         {},
		"internal/observability":          {"github.com/prometheus/client_golang", "go.uber.org/zap"},
		"internal/persistence":            {"github.com/golang-migrate/migrate", "github.com/jackc/pgx"},
		"internal/persistence/migrations": {},
		"internal/persistence/pool": {
			"github.com/golang-migrate/migrate", "github.com/jackc/pgx",
		},
		"internal/persistence/query": {
			"github.com/jackc/pgx", "google.golang.org/protobuf",
		},
		"internal/persistence/repository": {
			"github.com/jackc/pgx",
		},
		"internal/persistence/repository/apikey": {
			"github.com/jackc/pgx",
		},
		"internal/persistence/repository/catalog": {
			"github.com/jackc/pgx",
		},
		"internal/dispatch": {
			"uuid",
		},
		"internal/execution": {
			"github.com/ccoveille/go-safecast",
		},
		"internal/persistence/repository/execution": {
			"github.com/jackc/pgx",
		},
		"internal/persistence/repository/history": {
			"github.com/jackc/pgx",
		},
		"internal/persistence/repository/namespace": {
			"github.com/jackc/pgx",
		},
		"internal/persistence/repository/queue": {
			"github.com/ccoveille/go-safecast", "github.com/jackc/pgx",
		},
		"test/testdb": {
			"github.com/testcontainers/testcontainers-go",
		},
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
			for _, entry := range entries {
				// .sql files count as content: the authored-SQL tree
				// (internal/persistence/sql) holds no Go files but is
				// real implementation, not a placeholder (section 17.2
				// intent). Generated query/ holds .go only.
				if !entry.IsDir() && (strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), ".sql")) {
					files = append(files, filepath.Join(path, entry.Name()))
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

	dirs := slices.Sorted(maps.Keys(packages))

	for _, dir := range dirs {
		if dir == "cmd" || dir == "internal" || dir == "test" ||
			strings.HasSuffix(dir, "/testdata") || strings.Contains(dir, "/testdata/") {
			continue // scan roots and Go testdata corpora are not packages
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
				if strings.HasSuffix(f, ".sql") || !strings.HasSuffix(f, "_test.go") {
					hasImpl = true
				}
			}
			if !hasImpl {
				t.Errorf("%s: no non-test Go files (placeholder package)", dir)
			}
		}
		for _, fileName := range files {
			if !strings.HasSuffix(fileName, ".go") {
				continue // authored SQL: content-counted above, not parsed
			}
			// Private-helper scan (section 18.2, DECISIONS section 43):
			// hand-written product code (and test files, section 46)
			// declares no unexported free functions, no unexported
			// methods on the owning type used as decomposition steps,
			// and no assigned helper closures. Only the package main
			// entry point (func main) is exempt. Inline func literals
			// used directly as arguments stay allowed; assigned `:=`
			// closures do not.
			funcs := token.NewFileSet()
			parsedFile, err := parser.ParseFile(funcs, fileName, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", fileName, err)
			}
			for _, decl := range parsedFile.Decls {
				decl, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				if decl.Recv == nil {
					if decl.Name.Name != "main" && !decl.Name.IsExported() {
						t.Errorf("%s: unexported free function %q (section 18.2: inline, owning-type method, or documented public API)", fileName, decl.Name.Name)
					}
				} else if !decl.Name.IsExported() {
					t.Errorf("%s: unexported method %q (section 18.2: inline or make it exported public API)", fileName, decl.Name.Name)
				}
			}
			ast.Inspect(parsedFile, func(node ast.Node) bool {
				assign, ok := node.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, expr := range assign.Rhs {
					if _, isFunc := expr.(*ast.FuncLit); isFunc {
						t.Errorf("%s: assigned helper closure (section 18.2: inline, owning-type method, or documented public API)", fileName)
					}
				}
				// Blank-assignment scan (section 22, DECISIONS):
				// a statement `_ = x` discarding a plain value
				// to silence the compiler is banned — delete or
				// wire the value instead. Sanctioned shapes
				// (never flagged): discarding a call result
				// (`_ = p.Close()`, `_ = tx.Rollback(...)`, which
				// carries a //nolint:errcheck justification) and
				// the map-presence / multi-return idiom
				// (`_, ok := m[k]`, `_, err := fileName()`) where the
				// blank is one LHS of several.
				if len(assign.Lhs) == 1 {
					if ident, isIdent := assign.Lhs[0].(*ast.Ident); isIdent && ident.Name == "_" {
						if _, isCall := assign.Rhs[0].(*ast.CallExpr); !isCall {
							t.Errorf("%s: blank assignment `_ = ...` discards a value (section 22: delete or wire the value, never silence the compiler)", fileName)
						}
					}
				}
				return true
			})
			if strings.HasSuffix(fileName, "_test.go") {
				continue
			}
			for _, spec := range parsedFile.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatalf("import path %s in %s: %v", spec.Path.Value, fileName, err)
				}
				firstSegment, _, _ := strings.Cut(imp, "/")
				if !strings.Contains(firstSegment, ".") {
					continue // standard library always allowed
				}
				// The api module is a sibling module: its import path
				// shares the root module prefix. At M0.5+ only
				// transport/composition packages may import it
				// (section 17.2: gateway and bootstrap; sdk stays
				// server-free until M2.4).
				if imp == "github.com/hambosto/chronos/api" || strings.HasPrefix(imp, "github.com/hambosto/chronos/api/") {
					allowed := false
					for _, prefix := range externalAllowed[dir] {
						if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
							allowed = true
						}
					}
					if !allowed {
						t.Errorf("%s: api import %s not allowed for this package (section 17.2)", dir, imp)
					}
					continue
				}
				if imp == modulePath || strings.HasPrefix(imp, modulePath+"/") {
					rest := strings.TrimPrefix(imp, modulePath+"/")
					switch {
					case strings.HasPrefix(rest, "internal/"):
						allowed := false
						for _, prefix := range internalAllowed[dir] {
							if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
								allowed = true
							}
						}
						if !allowed {
							t.Errorf("%s: import %s not allowed for this package (section 17.2)", dir, imp)
						}
					case strings.HasPrefix(rest, "sdk/"):
						t.Errorf("%s: root-module packages must not import %s (section 17.2)", dir, imp)
					default:
						t.Errorf("%s: unexpected in-module import %s", dir, imp)
					}
					continue
				}
				allowed := false
				for _, prefix := range externalAllowed[dir] {
					if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
						allowed = true
					}
				}
				if !allowed {
					t.Errorf("%s: external import %s not in the per-package allowlist (section 17.2)", dir, imp)
				}
			}
		}
	}

	// doc.go ban (DECISIONS section 67, section 17.2): the package
	// comment lives in the package's primary file; no hand-written
	// doc.go anywhere in the product, SDK, test or sketch trees.
	for _, tree := range []string{"cmd", "internal", "test", "sdk", filepath.Join("docs", "design", "sketches")} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && entry.Name() == "doc.go" {
				t.Errorf("%s: doc.go is banned (DECISIONS section 67: package comment lives in the primary file)", path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", tree, err)
		}
	}

	// SDK scan (DECISIONS section 66(5)): sdk/ obeys the same
	// section 18.2 helper bans as root product code — no
	// unexported free functions or decomposition methods, no
	// assigned helper closures, no blank discards of plain
	// values — and the module edges: sdk/ never imports root
	// internal/, and only sdk/internal/wire (plus the future
	// sdk/proxy leaf) may import the api module.
	err := filepath.WalkDir(filepath.Join(root, "sdk"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		funcs := token.NewFileSet()
		parsedFile, parseErr := parser.ParseFile(funcs, path, nil, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", path, parseErr)
		}
		for _, decl := range parsedFile.Decls {
			decl, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if decl.Recv == nil {
				if !decl.Name.IsExported() {
					t.Errorf("%s: unexported free function %q (section 18.2: inline, owning-type method, or documented public API)", path, decl.Name.Name)
				}
			} else if !decl.Name.IsExported() {
				t.Errorf("%s: unexported method %q (section 18.2: inline or make it exported public API)", path, decl.Name.Name)
			}
		}
		ast.Inspect(parsedFile, func(node ast.Node) bool {
			assign, ok := node.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, expr := range assign.Rhs {
				if _, isFunc := expr.(*ast.FuncLit); isFunc {
					t.Errorf("%s: assigned helper closure (section 18.2: inline, owning-type method, or documented public API)", path)
				}
			}
			if len(assign.Lhs) == 1 {
				if ident, isIdent := assign.Lhs[0].(*ast.Ident); isIdent && ident.Name == "_" {
					if _, isCall := assign.Rhs[0].(*ast.CallExpr); !isCall {
						t.Errorf("%s: blank assignment `_ = ...` discards a value (section 22: delete or wire the value, never silence the compiler)", path)
					}
				}
			}
			return true
		})
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			t.Fatalf("rel %s: %v", path, relErr)
		}
		rel = filepath.ToSlash(rel)
		for _, spec := range parsedFile.Imports {
			imp, impErr := strconv.Unquote(spec.Path.Value)
			if impErr != nil {
				t.Fatalf("import path %s in %s: %v", spec.Path.Value, path, impErr)
			}
			if strings.HasPrefix(imp, modulePath+"/internal/") {
				t.Errorf("%s: sdk/ must not import %s (section 17.2)", path, imp)
			}
			if imp == modulePath+"/api" || strings.HasPrefix(imp, modulePath+"/api/") {
				if !strings.HasPrefix(rel, "sdk/internal/wire/") && !strings.HasPrefix(rel, "sdk/proxy/") {
					t.Errorf("%s: sdk/ api import %s outside sdk/internal/wire (section 17.2, DECISIONS section 66)", path, imp)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk sdk: %v", err)
	}

	gitignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gitignore), "go.work") {
		t.Error(".gitignore must contain go.work (local-dev only, never committed)")
	}
}
