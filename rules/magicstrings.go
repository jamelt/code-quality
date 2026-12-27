package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"

	"codequality/base"

	"github.com/jgautheron/goconst"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

func magicStrings(f *source.File, r *config.Rule) []model.Finding {
	minimum := max(2, r.MinOccurrences)
	ignore := []string{`^[\s\pZ]*.?[\s\pZ]*$`}
	for _, text := range r.Allow {
		ignore = append(ignore, "^"+regexp.QuoteMeta(text)+"$")
	}

	issues, err := goconst.Run([]*ast.File{f.AST}, f.Fset, nil, &goconst.Config{
		IgnoreStrings: ignore, MinStringLength: base.MinStringLength, MinOccurrences: minimum,
		MatchWithConstants: true,
	})
	if err != nil {
		panic(fmt.Sprintf("goconst on %s: %v", f.Rel, err)) // goconst.Run returns no errors
	}

	out, last := goStringChoices(f, r)
	file := f.Fset.File(f.AST.Pos())
	for _, issue := range issues {
		line := file.Line(file.Pos(issue.Pos.Offset))
		fd := base.RepeatedString(issue.Str, "use a named constant or enum member", model.Finding{
			File: f.Rel, Package: f.Dir, Line: line, EndLine: last[issue.Str],
			Value: issue.OccurrencesCount, Limit: minimum - 1,
		})
		if issue.MatchingConst != "" {
			fd.Message += fmt.Sprintf(" (found matching constant %s)", issue.MatchingConst)
		}
		out = append(out, fd)
	}
	return out
}

func goStringChoices(f *source.File, r *config.Rule) ([]model.Finding, map[string]int) {
	var out []model.Finding
	last := map[string]int{}
	for node := range ast.Preorder(f.AST) {
		switch n := node.(type) {
		case *ast.BasicLit:
			if lit, ok := goString(n, f); ok {
				last[lit.Text] = max(last[lit.Text], physicalLine(f, n.End()))
			}
		case *ast.SwitchStmt:
			if n.Tag == nil {
				continue
			}
			literals := goSwitchLiterals(n, f)
			if fd, ok := base.StringAlternatives(literals, r, "consider a named type with constants"); ok {
				out = append(out, newFinding(f, fd))
			}
		}
	}
	return out, last
}

func goSwitchLiterals(s *ast.SwitchStmt, f *source.File) []base.StringLiteral {
	var out []base.StringLiteral
	for _, clause := range s.Body.List {
		for _, expr := range clause.(*ast.CaseClause).List {
			if lit, ok := goString(ast.Unparen(expr), f); ok {
				out = append(out, lit)
			}
		}
	}
	return out
}

func goString(expr ast.Node, f *source.File) (base.StringLiteral, bool) {
	n, ok := expr.(*ast.BasicLit)
	if !ok || n.Kind != token.STRING {
		return base.StringLiteral{}, false
	}
	text, err := strconv.Unquote(n.Value)
	return base.StringLiteral{Text: text, Line: physicalLine(f, n.Pos())}, err == nil
}

func physicalLine(f *source.File, pos token.Pos) int {
	return f.Fset.PositionFor(pos, false).Line
}
