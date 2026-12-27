package rules

import (
	"go/ast"
	"go/token"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// complexConditions reports conditions with more than r.MaxOperators && and
// || operators: Clean Code asks to encapsulate them in a well-named function.
func complexConditions(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	ast.Inspect(f.AST, func(n ast.Node) bool {
		for _, cond := range conditions(n) {
			if cond == nil {
				continue
			}
			if ops := boolOperators(cond); ops > r.MaxOperators {
				out = append(out, newFinding(f, model.Finding{Rule: model.RuleCondition, Line: f.Line(cond.Pos()),
					Value: ops, Limit: r.MaxOperators, Message: base.ConditionMessage(ops, r.MaxOperators)}))
			}
		}
		return true
	})
	return out
}

// boolOperators counts the && and || in e, leaving out function literals.
func boolOperators(e ast.Expr) int {
	n := 0
	ast.Inspect(e, func(x ast.Node) bool {
		switch b := x.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			if b.Op == token.LAND || b.Op == token.LOR {
				n++
			}
		}
		return true
	})
	return n
}

// negations reports an if !x with an else (swap the branches) and the
// negation of a negative name (a double negative).
func negations(f *source.File, _ *config.Rule) []model.Finding {
	var out []model.Finding
	add := func(pos token.Pos, msg string) {
		out = append(out, newFinding(f, model.Finding{Rule: model.RuleNegation, Line: f.Line(pos), Value: 1, Message: msg}))
	}
	ast.Inspect(f.AST, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt:
			if _, plain := x.Else.(*ast.BlockStmt); plain && isNot(x.Cond) {
				add(x.Pos(), base.NegatedElseMessage)
			}
		case *ast.UnaryExpr:
			if name := negatedName(x); name != "" {
				add(x.Pos(), base.DoubleNegativeMessage(name))
			}
		}
		return true
	})
	return out
}

func isNot(e ast.Expr) bool {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	u, ok := e.(*ast.UnaryExpr)
	return ok && u.Op == token.NOT
}

// negatedName is the negative name !x negates, or "".
func negatedName(u *ast.UnaryExpr) string {
	if u.Op != token.NOT {
		return ""
	}
	var name string
	switch x := u.X.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	case *ast.CallExpr:
		switch fn := x.Fun.(type) {
		case *ast.Ident:
			name = fn.Name
		case *ast.SelectorExpr:
			name = fn.Sel.Name
		}
	}
	if base.NegativeName(name) {
		return name
	}
	return ""
}
