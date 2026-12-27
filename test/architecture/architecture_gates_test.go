package architecture_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestFileSizeAndSentinelGates enforces §18.1 (hand-written files
// ≤500 lines) and §18.4 (sentinel errors at topic-file tops, before
// types/functions) over cmd/internal/sdk/test hand-written files.
// Generated trees (api/, persistence/query/, sketches) are exempt.
func TestFileSizeAndSentinelGates(t *testing.T) {
	t.Parallel()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	const maxLines = 500
	for _, tree := range []string{
		CmdTree,
		InternalTree,
		SDKTree,
		TestTree,
	} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				return nil
			}
			rel := filepath.ToSlash(path)
			if strings.Contains(rel, "/query/") || strings.Contains(rel, "/sketches/") {
				return nil
			}
			raw, readErr := os.ReadFile(path) //nolint:gosec // gate walks the repo tree by construction
			if readErr != nil {
				return fmt.Errorf("read %s: %w", path, readErr)
			}
			lineCount := strings.Count(string(raw), "\n") + 1
			if lineCount > maxLines {
				t.Errorf("%s: %d lines exceeds the %d-line hand-written cap (section 18.1)", path, lineCount, maxLines)
			}
			// Sentinel-at-top (§18.4): sentinel vars sit before
			// the first type or func declaration (const blocks
			// above them are the house order and allowed).
			funcs := token.NewFileSet()
			parsedFile, parseErr := parser.ParseFile(funcs, path, nil, parser.SkipObjectResolution)
			if parseErr != nil {
				return fmt.Errorf("parse %s: %w", path, parseErr)
			}
			firstTypeOrFunc := -1
			for _, decl := range parsedFile.Decls {
				switch declKind := decl.(type) {
				case *ast.FuncDecl:
					if firstTypeOrFunc < 0 {
						firstTypeOrFunc = funcs.Position(decl.Pos()).Line
					}
				case *ast.GenDecl:
					if declKind.Tok == token.TYPE {
						if firstTypeOrFunc < 0 {
							firstTypeOrFunc = funcs.Position(decl.Pos()).Line
						}
					}
				}
			}
			if firstTypeOrFunc < 0 {
				return nil
			}
			for _, decl := range parsedFile.Decls {
				gen, isGen := decl.(*ast.GenDecl)
				if !isGen || gen.Tok != token.VAR {
					continue
				}
				for _, spec := range gen.Specs {
					if vs, isVS := spec.(*ast.ValueSpec); isVS {
						for _, name := range vs.Names {
							if strings.HasPrefix(name.Name, "Err") && funcs.Position(decl.Pos()).Line > firstTypeOrFunc {
								t.Errorf("%s: sentinel %q below first type/func (section 18.4: sentinels at topic-file tops)", path, name.Name)
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", tree, err)
		}
	}
}
