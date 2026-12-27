package rules

import "go/ast"

// countStmts counts statements the way golangci-lint's funlen does: blocks
// are transparent, and closures assigned, deferred or started count inside
// the enclosing function.
func countStmts(list []ast.Stmt) int {
	total := 0
	for _, s := range list {
		total += 1 + nestedStmts(s)
	}
	return total
}

func nestedStmts(s ast.Stmt) int {
	switch st := s.(type) {
	case *ast.BlockStmt:
		return countStmts(st.List) - 1
	case *ast.ForStmt:
		return countStmts(st.Body.List)
	case *ast.RangeStmt:
		return countStmts(st.Body.List)
	case *ast.IfStmt:
		return countStmts(st.Body.List)
	case *ast.SwitchStmt:
		return countStmts(st.Body.List)
	case *ast.TypeSwitchStmt:
		return countStmts(st.Body.List)
	case *ast.SelectStmt:
		return countStmts(st.Body.List)
	case *ast.CaseClause:
		return countStmts(st.Body)
	case *ast.CommClause:
		return 0
	case *ast.AssignStmt:
		return closureStmts(st.Rhs[0])
	case *ast.GoStmt:
		return closureStmts(st.Call.Fun)
	case *ast.DeferStmt:
		return closureStmts(st.Call.Fun)
	}
	return 0
}

func closureStmts(e ast.Expr) int {
	if lit, ok := e.(*ast.FuncLit); ok {
		return countStmts(lit.Body.List)
	}
	return 0
}
