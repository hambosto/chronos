//go:build ignore

// explode rewrites composite literals that pack multiple fields on
// one line into one-field-per-line form (aligned by gofmt). It is
// AST-based, so strings, comments and nested literals are respected;
// nested packed literals explode over successive internal passes
// until stable. Run from the repo root: `make explode` or
// `go run scripts/explode.go [files...]`. With no arguments it
// processes every tracked hand-written .go file.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"sort"
	"strings"
)

type edit struct {
	start, end int
	text       string
}

func main() {
	files := os.Args[1:]
	for i, a := range files {
		if a == "--" {
			files = files[i+1:]
			break
		}
	}
	if len(files) == 0 {
		out, err := exec.Command("git", "ls-files", "--", "*.go").Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if l != "" && keep(l) {
				files = append(files, l)
			}
		}
	}
	total := 0
	for _, file := range files {
		if !keep(file) {
			continue
		}
		n := explodeFile(file)
		if n > 0 {
			fmt.Println("exploded", file, n)
			total += n
		}
	}
	fmt.Fprintf(os.Stderr, "total literals exploded: %d\n", total)
}

func keep(path string) bool {
	sl := strings.ReplaceAll(path, "\\", "/")
	if strings.HasSuffix(sl, ".pb.go") {
		return false
	}
	if strings.Contains(sl, "internal/persistence/query/") {
		return false
	}
	if strings.Contains(sl, "docs/design/sketches/") {
		return false
	}
	if strings.HasPrefix(sl, "api/") {
		return false
	}
	return true
}

// explodeFile rewrites one file until no packed literal remains
// (bounded passes). Returns the number of literals exploded.
func explodeFile(file string) int {
	src, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	total := 0
	for pass := 0; pass < 16; pass++ {
		next, n := onePass(file, src)
		if n == 0 {
			break
		}
		total += n
		src = next
	}
	if total == 0 {
		return 0
	}
	formatted, err := format.Source(src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "format", file, err)
		return 0
	}
	if !bytes.Equal(formatted, mustRead(file)) {
		if err := os.WriteFile(file, formatted, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 0
		}
	}
	return total
}

func mustRead(file string) []byte {
	b, _ := os.ReadFile(file)
	return b
}

func onePass(file string, src []byte) ([]byte, int) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ParseComments)
	if err != nil {
		return src, 0
	}
	tf := fset.File(f.Pos())
	off := func(p token.Pos) int { return tf.Offset(p) }
	var packed []*ast.CompositeLit
	ast.Inspect(f, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok || len(cl.Elts) < 1 {
			return true
		}
		if needsExplode(tf, cl) {
			packed = append(packed, cl)
		}
		return true
	})
	var edits []edit
	for _, cl := range packed {
		if nestedInAny(packed, cl, off) {
			continue
		}
		var b strings.Builder
		if cl.Type != nil {
			b.WriteString(string(src[off(cl.Type.Pos()):off(cl.Type.End())]))
		}
		b.WriteString("{\n")
		for _, el := range cl.Elts {
			b.WriteString(string(src[off(el.Pos()):off(el.End())]) + ",\n")
		}
		b.WriteString("}")
		edits = append(edits, edit{
			off(cl.Pos()),
			off(cl.End()),
			b.String(),
		})
	}
	if len(edits) == 0 {
		return src, 0
	}
	sort.Slice(edits, func(a, b int) bool { return edits[a].start > edits[b].start })
	out := src
	for _, e := range edits {
		next := make([]byte, 0, len(out)-(e.end-e.start)+len(e.text))
		next = append(next, out[:e.start]...)
		next = append(next, e.text...)
		next = append(next, out[e.end:]...)
		out = next
	}
	formatted, err := format.Source(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "format", file, err)
		return src, 0
	}
	return formatted, len(edits)
}

func nestedInAny(packed []*ast.CompositeLit, cl *ast.CompositeLit, off func(token.Pos) int) bool {
	for _, other := range packed {
		if other != cl && off(other.Pos()) < off(cl.Pos()) && off(cl.End()) <= off(other.End()) {
			return true
		}
	}
	return false
}

// needsExplode reports whether the literal packs 2+ elements on one line.
func needsExplode(tf *token.File, cl *ast.CompositeLit) bool {
	if len(cl.Elts) < 2 {
		return false
	}
	seen := map[int]bool{}
	for _, el := range cl.Elts {
		ln := tf.Line(el.Pos())
		if seen[ln] {
			return true
		}
		seen[ln] = true
	}
	return false
}
