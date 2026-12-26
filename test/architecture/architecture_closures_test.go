package architecture_test

import (
	"go/ast"
	"testing"
)

// CheckAssignmentClosures scans one parsed file for assigned helper
// closures (section 18.2: inline, owning-type method, or documented
// public API) and blank assignments discarding a plain value
// (section 22, DECISIONS: delete or wire the value, never silence
// the compiler). Sanctioned blank shapes (never flagged):
// discarding a call result (`_ = p.Close()`, `_ = tx.Rollback(...)`,
// which carries a //nolint:errcheck justification) and the
// map-presence / multi-return idiom (`_, ok := m[k]`,
// `_, err := fileName()`) where the blank is one LHS of several.
func CheckAssignmentClosures(t *testing.T, parsedFile *ast.File, fileName string) {
	t.Helper()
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
		if len(assign.Lhs) == 1 {
			if ident, isIdent := assign.Lhs[0].(*ast.Ident); isIdent && ident.Name == "_" {
				if _, isCall := assign.Rhs[0].(*ast.CallExpr); !isCall {
					t.Errorf("%s: blank assignment `_ = ...` discards a value (section 22: delete or wire the value, never silence the compiler)", fileName)
				}
			}
		}
		return true
	})
}
