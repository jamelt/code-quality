package rules

import (
	"fmt"
	"go/ast"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// signatures reports functions with too many parameters or results (a final
// error is not counted), and a
// context.Context that is not the first parameter. A constructor (a function
// without a receiver that returns a value, named as rules.signature.constructors
// says) may take any number of parameters: that is how dependencies are injected.
func signatures(f *source.File, r *config.Rule) []model.Finding {
	ctxPkg := importName(f.AST, "context")
	var out []model.Finding
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		line := f.Line(fn.Pos())
		add := func(value, limit int, msg string) {
			out = append(out, withEnd(f, newFinding(f, model.Finding{Rule: model.RuleSignature, Line: line,
				Value: value, Limit: limit, Message: msg})))
		}
		if n := fieldCount(fn.Type.Params); r.MaxParams > 0 && n > r.MaxParams && !isConstructor(fn, r) {
			add(n, r.MaxParams, fmt.Sprintf("%d parameters (> %d); make it a method on the type that owns this data, pass a type that already models it, or split the function (a new struct only for a real concept with its own behaviour, not a bag of arguments for one call)", n, r.MaxParams))
		}
		if n := resultCount(fn.Type.Results); r.MaxResults > 0 && n > r.MaxResults {
			add(n, r.MaxResults, fmt.Sprintf("%d results (> %d, a final error not counted); return a type that models the result, make it a method that updates its receiver, or split the function (not a bag of values for one call)", n, r.MaxResults))
		}
		if i := contextIndex(fn.Type.Params, ctxPkg); i > 0 {
			add(1, 0, "context.Context must be the first parameter")
		}
	}
	return out
}

// isConstructor reports whether fn is a constructor: no receiver, at least
// one result, and a name the rule's constructors pattern matches.
func isConstructor(fn *ast.FuncDecl, r *config.Rule) bool {
	return fn.Recv == nil && fieldCount(fn.Type.Results) > 0 && r.IsConstructorName(fn.Name.Name)
}

// fieldCount counts parameters or results, named or not.
func fieldCount(fl *ast.FieldList) int {
	if fl == nil {
		return 0
	}
	n := 0
	for _, f := range fl.List {
		n += max(1, len(f.Names))
	}
	return n
}

// resultCount is the number of results without a final error: in Go a
// trailing error is error handling, not a value the caller has to keep apart.
func resultCount(fl *ast.FieldList) int {
	n := fieldCount(fl)
	if n == 0 {
		return 0
	}
	if id, ok := fl.List[len(fl.List)-1].Type.(*ast.Ident); ok && id.Name == "error" {
		n--
	}
	return n
}

// contextIndex is the position of the first context.Context parameter, or -1.
func contextIndex(params *ast.FieldList, ctxPkg string) int {
	if ctxPkg == "" {
		return -1
	}
	i := 0
	for _, p := range params.List {
		if isSelector(p.Type, ctxPkg, "Context") {
			return i
		}
		i += max(1, len(p.Names))
	}
	return -1
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg && sel.Sel.Name == name
}
