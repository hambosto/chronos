package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// CheckSDKBoundaries scans sdk/ for the section 18.2 helper bans
// (DECISIONS section 66(5)) and the module edges: sdk/ never
// imports root internal/, and only sdk/internal/wire (plus the
// future sdk/proxy leaf) may import the api module.
func CheckSDKBoundaries(t *testing.T) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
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
		CheckAssignmentClosures(t, parsedFile, path)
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
			if strings.HasPrefix(imp, ModulePath+"/internal/") {
				t.Errorf("%s: sdk/ must not import %s (section 17.2)", path, imp)
			}
			if imp == ModulePath+"/api" || strings.HasPrefix(imp, ModulePath+"/api/") {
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
}
