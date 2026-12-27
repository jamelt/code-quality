package rules

import (
	"fmt"
	"go/ast"
	"sort"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// Passthrough reports struct types that are pass-through layers: most of
// their methods only hand their parameters, unchanged, to the same method
// name on one field (func (s *S) Get(ctx, id) { return s.store.Get(ctx, id) }).
// Callers can use the field's type directly. A lone delegating method such
// as Close() is not a layer.
func Passthrough(files []*source.File, r *config.Rule) []model.Finding {
	if !r.Enabled {
		return nil
	}
	var out []model.Finding
	for _, pkg := range byPackage(files, r) {
		out = append(out, packagePassthrough(pkg)...)
	}
	base.Sort(out)
	return out
}

func packagePassthrough(files []*source.File) []model.Finding {
	types := structTypes(files)
	forwards, total := forwardingMethods(files)
	var out []model.Finding
	for name, methods := range forwards {
		if t := types[name]; t != nil {
			if fd, ok := layerFinding(name, t, typeForwards{methods: methods, total: total[name]}); ok {
				out = append(out, fd)
			}
		}
	}
	return out
}

// forwardingMethods maps type -> forwarding method -> field, and counts
// every method per type.
func forwardingMethods(files []*source.File) (map[string]map[string]string, map[string]int) {
	forwards := map[string]map[string]string{}
	total := map[string]int{}
	for _, f := range files {
		for _, d := range f.AST.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			name := baseType(fn.Recv.List[0].Type)
			total[name]++
			field := forwardedField(fn)
			if field == "" {
				continue
			}
			if forwards[name] == nil {
				forwards[name] = map[string]string{}
			}
			forwards[name][fn.Name.Name] = field
		}
	}
	return forwards, total
}

// typeForwards is a type's forwarding methods (method -> field) and its
// count of all methods.
type typeForwards struct {
	methods map[string]string
	total   int
}

func layerFinding(name string, t *typeInfo, fw typeForwards) (model.Finding, bool) {
	total := fw.total
	field, n := mostForwardedField(fw.methods)
	if n < base.MinForwarders || float64(n) < base.ForwardShare*float64(total) {
		return model.Finding{}, false
	}
	msg := fmt.Sprintf("%d of %s's %d methods only forward to its %s field; use %s directly instead of the layer",
		n, name, total, field, field)
	fd := newFinding(t.file, model.Finding{Rule: model.RulePassthrough, Line: t.line, Value: n, Message: msg})
	fd.Func = name
	return fd, true
}

func mostForwardedField(methods map[string]string) (string, int) {
	counts := map[string]int{}
	for _, field := range methods {
		counts[field]++
	}
	fields := make([]string, 0, len(counts))
	for f := range counts {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	best := ""
	for _, f := range fields {
		if counts[f] > counts[best] {
			best = f
		}
	}
	return best, counts[best]
}

// forwardedField returns the receiver field a method forwards to, or "".
// Forwarding means the whole body is one call recv.field.Same(params...),
// returned or not, with the parameters passed in order.
func forwardedField(fn *ast.FuncDecl) string {
	if len(fn.Body.List) != 1 || len(fn.Recv.List[0].Names) == 0 {
		return ""
	}
	call := singleCall(fn.Body.List[0])
	if call == nil {
		return ""
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn.Name.Name {
		return ""
	}
	inner, ok := sel.X.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	recv, ok := inner.X.(*ast.Ident)
	if !ok || recv.Name != fn.Recv.List[0].Names[0].Name || !sameArgs(call.Args, fn.Type.Params) {
		return ""
	}
	return inner.Sel.Name
}

func singleCall(s ast.Stmt) *ast.CallExpr {
	switch x := s.(type) {
	case *ast.ExprStmt:
		call, _ := x.X.(*ast.CallExpr)
		return call
	case *ast.ReturnStmt:
		if len(x.Results) == 1 {
			call, _ := x.Results[0].(*ast.CallExpr)
			return call
		}
	}
	return nil
}

// sameArgs reports whether args are exactly the parameters, in order.
func sameArgs(args []ast.Expr, params *ast.FieldList) bool {
	var names []string
	for _, p := range params.List {
		for _, n := range p.Names {
			names = append(names, n.Name)
		}
	}
	if len(args) != len(names) {
		return false
	}
	for i, a := range args {
		id, ok := a.(*ast.Ident)
		if !ok || id.Name != names[i] {
			return false
		}
	}
	return true
}
