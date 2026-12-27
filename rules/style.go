package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// imports reports imports the config denies outside their allowed paths.
func imports(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, spec := range f.AST.Imports {
		path := importPath(spec)
		for i := range r.Deny {
			d := &r.Deny[i]
			if d.Forbids(path, f.Rel) {
				msg := fmt.Sprintf("import %s is not allowed here: %s", path, d.Reason)
				out = append(out, newFinding(f, model.Finding{Rule: model.RuleImports, Line: f.Line(spec.Pos()),
					Value: 1, Message: msg}))
			}
		}
	}
	return out
}

// setters reports exported SetXxx methods that store a dependency in a
// receiver field: dependencies belong in the constructor. A parameter is a
// dependency when it is a function or interface literal, or its type name
// matches the rule's dependency-types pattern (FooService, *Client); data
// setters such as SetName(string) are fine.
func setters(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if ok && isSetterInjection(fn, r.IsDependencyType) {
			msg := fmt.Sprintf("setter %s injects a dependency; pass it to the constructor", fn.Name.Name)
			out = append(out, newFinding(f, model.Finding{Rule: model.RuleSetter, Line: f.Line(fn.Pos()),
				Value: 1, Message: msg}))
		}
	}
	return out
}

func isSetterInjection(fn *ast.FuncDecl, isDependency func(string) bool) bool {
	if fn.Recv == nil || fn.Body == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return false
	}
	if !strings.HasPrefix(fn.Name.Name, "Set") || !ast.IsExported(fn.Name.Name) {
		return false
	}
	recv := fn.Recv.List[0].Names[0].Name
	params := map[string]bool{}
	for _, p := range fn.Type.Params.List {
		if !dependencyParam(p.Type, isDependency) {
			continue
		}
		for _, n := range p.Names {
			params[n.Name] = true
		}
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok && storesParam(as, recv, params) {
			found = true
		}
		return !found
	})
	return found
}

// dependencyParam reports whether a parameter type looks like a dependency.
func dependencyParam(e ast.Expr, isDependency func(string) bool) bool {
	switch t := e.(type) {
	case *ast.StarExpr:
		return dependencyParam(t.X, isDependency)
	case *ast.FuncType, *ast.InterfaceType:
		return true
	case *ast.Ident:
		return isDependency(t.Name)
	case *ast.SelectorExpr:
		return isDependency(t.Sel.Name)
	}
	return false
}

// storesParam reports whether the assignment is recv.field = param.
func storesParam(as *ast.AssignStmt, recv string, params map[string]bool) bool {
	for i, lhs := range as.Lhs {
		sel, ok := lhs.(*ast.SelectorExpr)
		if !ok || i >= len(as.Rhs) {
			continue
		}
		x, ok := sel.X.(*ast.Ident)
		rhs, isIdent := as.Rhs[i].(*ast.Ident)
		if ok && isIdent && x.Name == recv && params[rhs.Name] {
			return true
		}
	}
	return false
}

// funcFields reports function-typed fields in structs named with the
// configured suffix: hand-wired seams a small interface replaces.
func funcFields(f *source.File, r *config.Rule) []model.Finding {
	if r.StructSuffix == "" {
		return nil
	}
	var out []model.Finding
	ast.Inspect(f.AST, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || !strings.HasSuffix(ts.Name.Name, r.StructSuffix) {
			return true
		}
		if st, ok := ts.Type.(*ast.StructType); ok {
			out = append(out, structFuncFields(f, ts.Name.Name, st)...)
		}
		return false
	})
	return out
}

func structFuncFields(f *source.File, typeName string, st *ast.StructType) []model.Finding {
	var out []model.Finding
	for _, field := range st.Fields.List {
		if _, isFunc := field.Type.(*ast.FuncType); !isFunc {
			continue
		}
		for _, n := range field.Names {
			msg := fmt.Sprintf("%s.%s is a function field; use a small interface and constructor injection", typeName, n.Name)
			fd := newFinding(f, model.Finding{Rule: model.RuleFuncFields, Line: f.Line(n.Pos()),
				Value: 1, Message: msg})
			fd.Func = typeName
			out = append(out, fd)
		}
	}
	return out
}
