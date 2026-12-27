package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// swallowedErrors reports error checks that drop the error: an empty
// if err != nil block, one that only continues, and one that returns nil
// from a function that returns an error (golangci-lint's nilerr, by syntax).
func swallowedErrors(f *source.File, _ *config.Rule) []model.Finding {
	w := errWalk{f: f}
	for _, d := range f.AST.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			w.body(fn.Body, errChecks(fn.Type))
		}
	}
	return w.out
}

// errWalk collects one file's swallowed errors.
type errWalk struct {
	f   *source.File
	out []model.Finding
}

// body checks a function body's if err != nil blocks with checks; function
// literals inside it get their own.
func (w *errWalk) body(b *ast.BlockStmt, checks []func(*ast.IfStmt) string) {
	ast.Inspect(b, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			w.body(x.Body, errChecks(x.Type))
			return false
		case *ast.IfStmt:
			for _, check := range checks {
				if how := check(x); how != "" {
					w.out = append(w.out, newFinding(w.f, model.Finding{Rule: model.RuleSwallowed, Line: w.f.Line(x.Pos()),
						Value: 1, Message: how + "; return it wrapped, handle it, or log why it does not matter"}))
					break
				}
			}
		}
		return true
	})
}

// errChecks are the checks for a function of type t: returning nil on an
// error only matters when the function returns an error.
func errChecks(t *ast.FuncType) []func(*ast.IfStmt) string {
	if returnsError(t) {
		return []func(*ast.IfStmt) string{swallows, returnsNil}
	}
	return []func(*ast.IfStmt) string{swallows}
}

// returnsError reports whether a function's last result is an error.
func returnsError(t *ast.FuncType) bool {
	if t.Results == nil || len(t.Results.List) == 0 {
		return false
	}
	id, ok := t.Results.List[len(t.Results.List)-1].Type.(*ast.Ident)
	return ok && id.Name == "error"
}

// swallows says how an if err != nil block drops the error, empty or
// continuing, or "".
func swallows(ifs *ast.IfStmt) string {
	name := errNilCheck(ifs.Cond)
	switch {
	case name == "":
		return ""
	case len(ifs.Body.List) == 0:
		return fmt.Sprintf("the if %s != nil block is empty", name)
	}
	if br, ok := onlyStmt(ifs).(*ast.BranchStmt); ok && br.Tok == token.CONTINUE {
		return fmt.Sprintf("%s is dropped with continue", name)
	}
	return ""
}

// returnsNil says how an if err != nil block in a function that returns an
// error returns nil instead, or "".
func returnsNil(ifs *ast.IfStmt) string {
	name := errNilCheck(ifs.Cond)
	ret, ok := onlyStmt(ifs).(*ast.ReturnStmt)
	if name == "" || !ok || len(ret.Results) == 0 || !isNilIdent(ret.Results[len(ret.Results)-1]) {
		return ""
	}
	return fmt.Sprintf("the function returns nil although %s is set", name)
}

// onlyStmt is the single statement of an if block, or nil.
func onlyStmt(ifs *ast.IfStmt) ast.Stmt {
	if len(ifs.Body.List) != 1 {
		return nil
	}
	return ifs.Body.List[0]
}

// errNilCheck names the error in a condition such as err != nil, or "".
func errNilCheck(cond ast.Expr) string {
	be, ok := cond.(*ast.BinaryExpr)
	if !ok || be.Op != token.NEQ || !isNilIdent(be.Y) {
		return ""
	}
	id, ok := be.X.(*ast.Ident)
	if !ok || !strings.HasSuffix(strings.ToLower(id.Name), "err") {
		return ""
	}
	return id.Name
}

func isNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}
