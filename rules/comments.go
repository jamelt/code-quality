package rules

import (
	"fmt"
	"go/ast"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// restatedDocs reports doc comments that only restate the name they document
// ("GetName gets the name."): noise a reader skips. A heuristic, so it is
// report-only by default.
func restatedDocs(f *source.File, _ *config.Rule) []model.Finding {
	var out []model.Finding
	check := func(name string, doc *ast.CommentGroup) {
		if doc != nil && base.Restates(name, doc.Text()) {
			msg := fmt.Sprintf("the doc comment only restates %q; say why or what is not obvious, or delete it", name)
			fd := newFinding(f, model.Finding{Rule: model.RuleRestateDoc, Line: f.Line(doc.Pos()),
				Value: 1, Message: msg})
			fd.Func = name
			out = append(out, fd)
		}
	}
	for _, d := range f.AST.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			check(source.FuncName(d), d.Doc)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if ts, ok := s.(*ast.TypeSpec); ok {
					check(ts.Name.Name, firstDoc(ts.Doc, d.Doc))
				}
			}
		}
	}
	return out
}

func firstDoc(docs ...*ast.CommentGroup) *ast.CommentGroup {
	for _, d := range docs {
		if d != nil {
			return d
		}
	}
	return nil
}

// commentDensity reports functions with many comment lines inside the body:
// code that needs narration usually wants better names or smaller functions.
func commentDensity(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		n := bodyCommentLines(f, fn.Body)
		if n > r.MaxComments {
			msg := fmt.Sprintf("%d comment lines inside the body (> %d); let names and small functions explain the code", n, r.MaxComments)
			out = append(out, withEnd(f, newFinding(f, model.Finding{Rule: model.RuleCommentDensity, Line: f.Line(fn.Pos()),
				Value: n, Limit: r.MaxComments, Message: msg})))
		}
	}
	return out
}

func bodyCommentLines(f *source.File, body *ast.BlockStmt) int {
	n := 0
	for _, cg := range f.AST.Comments {
		if cg.Pos() > body.Lbrace && cg.End() < body.Rbrace {
			n += f.Line(cg.End()) - f.Line(cg.Pos()) + 1
		}
	}
	return n
}
