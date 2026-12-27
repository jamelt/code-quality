package rules

import (
	"fmt"
	"go/ast"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// testingTypes are the parameter types whose Error/Fatal calls count.
var testingTypes = map[string]bool{"T": true, "B": true, "F": true, "TB": true}

// assertVisitor walks a test file, tracking which identifiers are testing
// handles in the current function scope.
type assertVisitor struct {
	file    *source.File
	pkg     string          // local name of the "testing" import
	methods map[string]bool // methods that count as plain assertions
	handles map[string]bool // identifiers bound to *testing.T and friends
	out     *[]model.Finding
}

// testAssertions reports t.Error/Errorf/Fatal/Fatalf on testing handles;
// tests assert with testify instead. It is syntactic, so a handle passed
// through an unusual alias is missed, never misreported.
func testAssertions(f *source.File, r *config.Rule) []model.Finding {
	if !f.IsTest {
		return nil
	}
	pkg := importName(f.AST, "testing")
	if pkg == "" {
		return nil
	}
	methods := map[string]bool{}
	for _, m := range r.Methods {
		methods[m] = true
	}
	var out []model.Finding
	ast.Walk(&assertVisitor{file: f, pkg: pkg, methods: methods, handles: map[string]bool{}, out: &out}, f.AST)
	return out
}

// assertVisitor

func (v *assertVisitor) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.FuncDecl:
		return v.scope(n.Type)
	case *ast.FuncLit:
		return v.scope(n.Type)
	case *ast.CallExpr:
		v.checkCall(n)
	}
	return v
}

// scope returns a visitor whose handles reflect the function's parameters:
// a testing parameter adds a handle, any other parameter shadows one.
func (v *assertVisitor) scope(ft *ast.FuncType) ast.Visitor {
	handles := make(map[string]bool, len(v.handles))
	for k := range v.handles {
		handles[k] = true
	}
	for _, p := range ft.Params.List {
		isTesting := v.isTestingType(p.Type)
		for _, name := range p.Names {
			if isTesting {
				handles[name.Name] = true
			} else {
				delete(handles, name.Name)
			}
		}
	}
	next := *v
	next.handles = handles
	return &next
}

func (v *assertVisitor) isTestingType(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == v.pkg && testingTypes[sel.Sel.Name]
}

func (v *assertVisitor) checkCall(call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !v.methods[sel.Sel.Name] {
		return
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok || !v.handles[recv.Name] {
		return
	}
	msg := fmt.Sprintf("%s.%s: assert with testify (require only for setup that must stop the test)", recv.Name, sel.Sel.Name)
	*v.out = append(*v.out, newFinding(v.file, model.Finding{Rule: model.RuleTestAssert, Line: v.file.Line(call.Pos()),
		Value: 1, Message: msg}))
}
