package rules

import (
	"fmt"
	"go/ast"
	"go/token"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// earlyReturns reports if/else shapes Go code review asks to flatten: an
// else after a branch that already left (drop the else and outdent), and an
// else that leaves while the if branch carries on (invert the condition and
// return early). Ifs with an init statement are skipped: dropping their else
// would change the scope of the variables they declare.
func earlyReturns(f *source.File, _ *config.Rule) []model.Finding {
	var out []model.Finding
	ast.Inspect(f.AST, func(n ast.Node) bool {
		is, ok := n.(*ast.IfStmt)
		if !ok || is.Init != nil {
			return true
		}
		els, ok := is.Else.(*ast.BlockStmt)
		if !ok {
			return true
		}
		if msg := earlyReturnAdvice(is.Body, els); msg != "" {
			out = append(out, newFinding(f, model.Finding{Rule: model.RuleEarlyReturn, Line: f.Line(is.Pos()),
				Value: 1, Message: msg}))
		}
		return true
	})
	return out
}

func earlyReturnAdvice(body, els *ast.BlockStmt) string {
	if how := leaves(body); how != "" {
		return fmt.Sprintf("the if branch ends in %s; drop the else and outdent its block", how)
	}
	if how := leaves(els); how != "" {
		return fmt.Sprintf("the else branch ends in %s; invert the condition and %s early", how, how)
	}
	return ""
}

// leaves names how a block leaves the surrounding flow, or "" when it falls
// through.
func leaves(b *ast.BlockStmt) string {
	if len(b.List) == 0 {
		return ""
	}
	switch s := b.List[len(b.List)-1].(type) {
	case *ast.ReturnStmt:
		return "return"
	case *ast.BranchStmt:
		if s.Tok != token.FALLTHROUGH {
			return s.Tok.String()
		}
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
				return "panic"
			}
		}
	}
	return ""
}

// flagParams reports bool parameters the function branches on: one function
// doing two things, chosen by the caller.
func flagParams(f *source.File, _ *config.Rule) []model.Finding {
	var out []model.Finding
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		for _, name := range branchedBools(fn) {
			msg := fmt.Sprintf("bool parameter %s selects behaviour; split the function or pass a named option", name)
			out = append(out, withEnd(f, newFinding(f, model.Finding{Rule: model.RuleFlagParam, Line: f.Line(fn.Pos()),
				Value: 1, Message: msg})))
		}
	}
	return out
}

// branchedBools lists the bool parameters used as (part of) the condition
// of an if or a for loop, the tag of a switch, or a case expression.
func branchedBools(fn *ast.FuncDecl) []string {
	bools := map[string]bool{}
	var order []string
	for _, p := range fn.Type.Params.List {
		if id, ok := p.Type.(*ast.Ident); ok && id.Name == "bool" {
			for _, n := range p.Names {
				bools[n.Name] = true
				order = append(order, n.Name)
			}
		}
	}
	used := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		for _, cond := range conditions(n) {
			markOperands(cond, bools, used)
		}
		return true
	})
	var out []string
	for _, name := range order {
		if used[name] {
			out = append(out, name)
		}
	}
	return out
}

// conditions are the expressions of n that choose a branch.
func conditions(n ast.Node) []ast.Expr {
	switch x := n.(type) {
	case *ast.IfStmt:
		return []ast.Expr{x.Cond}
	case *ast.ForStmt:
		return []ast.Expr{x.Cond}
	case *ast.SwitchStmt:
		return []ast.Expr{x.Tag}
	case *ast.CaseClause:
		return x.List
	}
	return nil
}

// markOperands records the flags that appear directly in a condition,
// through !, && and ||.
func markOperands(e ast.Expr, bools, used map[string]bool) {
	switch x := e.(type) {
	case *ast.Ident:
		if bools[x.Name] {
			used[x.Name] = true
		}
	case *ast.ParenExpr:
		markOperands(x.X, bools, used)
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			markOperands(x.X, bools, used)
		}
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			markOperands(x.X, bools, used)
			markOperands(x.Y, bools, used)
		}
	}
}
