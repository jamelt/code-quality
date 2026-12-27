package rules

import (
	"go/ast"
	"go/token"
	"strings"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// stepdown reports Go functions and methods defined above the first function
// in the file that calls them. Go does not care about order, so every
// function can move.
func stepdown(f *source.File, _ *config.Rule) []model.Finding {
	units := goUnits(f)
	var out []model.Finding
	for _, m := range base.Stepdown(units) {
		fd := newFinding(f, model.Finding{Rule: model.RuleStepdown, Line: m.Callee.Line, Value: 1, Message: base.StepdownMessage(m)})
		fd.Func = m.Callee.Name
		out = append(out, fd)
	}
	return out
}

// goUnits are the file's functions and methods with the file's functions,
// and the methods of their own receiver type, that each one refers to.
func goUnits(f *source.File) []base.Unit {
	funcs := map[string]bool{}
	methods := map[string]map[string]string{} // receiver type -> method -> unit name
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if recv := receiverType(fn); recv != "" {
			if methods[recv] == nil {
				methods[recv] = map[string]string{}
			}
			methods[recv][fn.Name.Name] = source.FuncName(fn)
		} else {
			funcs[fn.Name.Name] = true
		}
	}
	var units []base.Unit
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		units = append(units, base.Unit{
			Name: source.FuncName(fn), Line: f.Line(fn.Pos()), End: f.Line(fn.End()),
			Calls: goCalls(fn, funcs, methods[receiverType(fn)]),
		})
	}
	return units
}

// goCalls lists the file's functions fn refers to, and the methods of its
// own receiver type it reaches through the receiver.
func goCalls(fn *ast.FuncDecl, funcs map[string]bool, own map[string]string) []string {
	local := localNames(fn)
	recv := receiverName(fn)
	var out []string
	var visit func(ast.Node) bool
	visit = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && recv != "" && id.Name == recv && own[x.Sel.Name] != "" {
				out = append(out, own[x.Sel.Name])
			}
			ast.Inspect(x.X, visit) // the selected name is a field or method, not a function
			return false
		case *ast.KeyValueExpr:
			if _, ok := x.Key.(*ast.Ident); ok { // a struct field name
				ast.Inspect(x.Value, visit)
				return false
			}
		case *ast.Ident:
			if funcs[x.Name] && !local[x.Name] {
				out = append(out, x.Name)
			}
		}
		return true
	}
	ast.Inspect(fn.Body, visit)
	return out
}

// localNames are the names fn declares itself (parameters, results and
// variables), which hide the file's functions of the same name.
func localNames(fn *ast.FuncDecl) map[string]bool {
	out := map[string]bool{}
	addFields(out, fn.Recv, fn.Type.Params, fn.Type.Results)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		for _, id := range declaredBy(n) {
			out[id.Name] = true
		}
		if lit, ok := n.(*ast.FuncLit); ok {
			addFields(out, lit.Type.Params, lit.Type.Results)
		}
		return true
	})
	return out
}

func addFields(out map[string]bool, lists ...*ast.FieldList) {
	for _, fl := range lists {
		if fl == nil {
			continue
		}
		for _, fd := range fl.List {
			for _, n := range fd.Names {
				out[n.Name] = true
			}
		}
	}
}

// declaredBy lists the variables n declares: x := ..., var x, range k, v.
func declaredBy(n ast.Node) []*ast.Ident {
	var exprs []ast.Expr
	switch x := n.(type) {
	case *ast.ValueSpec:
		return x.Names
	case *ast.AssignStmt:
		if x.Tok == token.DEFINE {
			exprs = x.Lhs
		}
	case *ast.RangeStmt:
		if x.Tok == token.DEFINE {
			exprs = []ast.Expr{x.Key, x.Value}
		}
	}
	var out []*ast.Ident
	for _, e := range exprs {
		if id, ok := e.(*ast.Ident); ok {
			out = append(out, id)
		}
	}
	return out
}

// receiverType is the base type name of fn's receiver, or "" for a function.
func receiverType(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	name := source.FuncName(fn)
	name = strings.TrimPrefix(name[1:strings.Index(name, ")")], "*")
	if i := strings.Index(name, "["); i >= 0 {
		name = name[:i]
	}
	return name
}

// receiverName is the name fn gives its receiver, or "".
func receiverName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return ""
	}
	return fn.Recv.List[0].Names[0].Name
}
