package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// allowNamedResults matches the rule's inline suppression: a line comment
// "codequality: allow namedresults <reason>", the reason not empty; a bare
// directive without a reason does not apply.
var allowNamedResults = regexp.MustCompile(`^codequality:\s*allow\s+namedresults\s+\S.*$`)

// namedResults reports functions that use their named results as local
// variables: an assignment to a name in the body, the address of a name, or
// a naked return. Names that only document the values and are returned
// explicitly are fine, whatever their number. A deferred closure that sets a
// named result (a recover that assigns err, say) is the one allowed use,
// and a line comment "codequality: allow namedresults <reason>" (non-empty
// reason) in the comment group directly above the function suppresses a
// finding.
func namedResults(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	allowed := allowedNamedResults(f)
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		names := resultNames(fn.Type.Results)
		line := f.Line(fn.Pos())
		if len(names) == 0 || allowed[line] {
			continue
		}
		uses := 0
		var why []string
		if n := assignResults(fn.Body, names); n > 0 {
			uses += n
			why = append(why, "assigned in the body")
		}
		if n := addressResults(fn.Body, names); n > 0 {
			uses += n
			why = append(why, "address taken")
		}
		if n := nakedReturns(fn.Body); n > 0 {
			uses += n
			why = append(why, "naked return")
		}
		if len(why) == 0 {
			continue
		}
		msg := fmt.Sprintf("named results (%s) used as local variables: %s; declare locals and return the values explicitly",
			strings.Join(names, ", "), strings.Join(why, ", "))
		out = append(out, withEnd(f, newFinding(f, model.Finding{Rule: model.RuleNamedResults, Line: line,
			Value: uses, Message: msg})))
	}
	return out
}

// allowedNamedResults is the line of every function whose comment group
// directly above it carries the inline suppression with a non-empty reason.
func allowedNamedResults(f *source.File) map[int]bool {
	allowed := map[int]bool{}
	for _, fn := range f.Funcs {
		for _, g := range f.AST.Comments {
			if f.Line(g.End())+1 != fn.Line {
				continue
			}
			for _, c := range g.List {
				if allowNamedResults.MatchString(lineCommentText(f, c)) {
					allowed[fn.Line] = true
				}
			}
		}
	}
	return allowed
}

// lineCommentText is the trimmed text of a // line comment without its
// marker, or "" for a /* */ block comment, which is never a suppression.
func lineCommentText(f *source.File, c *ast.Comment) string {
	off := f.Fset.Position(c.Slash).Offset
	if off+1 >= len(f.Src) || f.Src[off] != '/' || f.Src[off+1] != '/' {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
}

func resultNames(results *ast.FieldList) []string {
	if results == nil {
		return nil
	}
	var out []string
	for _, r := range results.List {
		for _, n := range r.Names {
			out = append(out, n.Name)
		}
	}
	return out
}

// resultVars is the set of named results that are variables: a blank "_"
// names none, so "_" on the left of an assignment in the body is no use of
// a result of a (_ T, err error) signature.
func resultVars(names []string) map[string]bool {
	vars := map[string]bool{}
	for _, n := range names {
		if n != "_" {
			vars[n] = true
		}
	}
	return vars
}

// assignResults counts assignments to a named result in body, any form:
// =, := and op-assign. A := that repeats the name shadows it, and that is
// the local-variable use this rule exists to stop. Assignments inside a
// closure that is deferred do not count: that is the recover/close pattern
// that needs the name.
func assignResults(body *ast.BlockStmt, names []string) int {
	isResult := resultVars(names)
	n := 0
	deferred := map[*ast.FuncLit]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.DeferStmt:
			if lit, ok := x.Call.Fun.(*ast.FuncLit); ok {
				deferred[lit] = true
			}
		case *ast.FuncLit:
			return !deferred[x]
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && isResult[id.Name] {
					n++
				}
			}
		}
		return true
	})
	return n
}

// addressResults counts the address of a named result taken anywhere in
// body, deferred closures included: a pointer into the named variable keeps
// it a local variable.
func addressResults(body *ast.BlockStmt, names []string) int {
	isResult := resultVars(names)
	n := 0
	ast.Inspect(body, func(node ast.Node) bool {
		if u, ok := node.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if id, ok := u.X.(*ast.Ident); ok && isResult[id.Name] {
				n++
			}
		}
		return true
	})
	return n
}

// nakedReturns counts bare returns in the function, closures excluded.
func nakedReturns(body *ast.BlockStmt) int {
	n := 0
	ast.Inspect(body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) == 0 {
				n++
			}
		}
		return true
	})
	return n
}
