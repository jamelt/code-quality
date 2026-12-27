package rules

import (
	"fmt"
	"go/ast"

	"github.com/fzipp/gocyclo"
	"github.com/nakabonne/nestif"
	"github.com/uudashr/gocognit"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// funcScore is one function's score from a complexity library.
type funcScore struct {
	line, value int
}

// cognitive reports functions over the cognitive-complexity limit, using the
// library golangci-lint's gocognit runs.
func cognitive(f *source.File, r *config.Rule) []model.Finding {
	var scores []funcScore
	for _, s := range gocognit.ComplexityStats(f.AST, f.Fset, nil) {
		scores = append(scores, funcScore{s.Pos.Line, s.Complexity})
	}
	return complexityLimit{model.RuleCognitive, "cognitive", r.MinComplexity}.overLimit(f, scores)
}

// cyclomatic reports functions over the cyclomatic-complexity limit.
func cyclomatic(f *source.File, r *config.Rule) []model.Finding {
	var scores []funcScore
	for _, s := range gocyclo.AnalyzeASTFile(f.AST, f.Fset, nil) {
		scores = append(scores, funcScore{s.Pos.Line, s.Complexity})
	}
	return complexityLimit{model.RuleCyclomatic, "cyclomatic", r.MinComplexity}.overLimit(f, scores)
}

// complexityLimit is a complexity rule, the kind of complexity its message
// names, and its limit.
type complexityLimit struct {
	rule, kind string
	limit      int
}

func (c complexityLimit) overLimit(f *source.File, scores []funcScore) []model.Finding {
	var out []model.Finding
	for _, s := range scores {
		if s.value > c.limit {
			msg := fmt.Sprintf("%s complexity %d (> %d)", c.kind, s.value, c.limit)
			fd := model.Finding{Rule: c.rule, Line: s.line, Value: s.value, Limit: c.limit, Message: msg}
			out = append(out, withEnd(f, newFinding(f, fd)))
		}
	}
	return out
}

// nesting reports if statements whose nested ifs score at least the limit,
// as golangci-lint's nestif does.
func nesting(f *source.File, r *config.Rule) []model.Finding {
	c := &nestif.Checker{MinComplexity: r.MinComplexity}
	var out []model.Finding
	for _, is := range c.Check(f.AST, f.Fset) {
		fd := newFinding(f, model.Finding{Rule: model.RuleNesting, Line: is.Pos.Line, Value: is.Complexity, Limit: r.MinComplexity - 1,
			Message: fmt.Sprintf("nested if complexity %d (>= %d)", is.Complexity, r.MinComplexity)})
		out = append(out, withEnd(f, fd))
	}
	return out
}

// funlen reports functions over the statement or line limit. It counts like
// golangci-lint's funlen: statements first, and lines only when statements pass.
func funlen(f *source.File, r *config.Rule) []model.Finding {
	var out []model.Finding
	c := funlenCheck{file: f, rule: r, cmap: ast.NewCommentMap(f.Fset, f.AST, f.AST.Comments)}
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fd, ok := c.finding(fn); ok {
			out = append(out, withEnd(f, fd))
		}
	}
	return out
}

// funlenCheck is the funlen rule applied to one file, with the file's
// comment map.
type funlenCheck struct {
	file *source.File
	rule *config.Rule
	cmap ast.CommentMap
}

func (c funlenCheck) finding(fn *ast.FuncDecl) (model.Finding, bool) {
	f, r := c.file, c.rule
	line := f.Line(fn.Pos())
	if r.Statements > 0 {
		if n := countStmts(fn.Body.List); n > r.Statements {
			return newFinding(f, model.Finding{Rule: model.RuleFunlen, Line: line, Value: n, Limit: r.Statements,
				Message: fmt.Sprintf("%d statements (> %d)", n, r.Statements)}), true
		}
	}
	if r.Lines > 0 {
		n := bodyLines(f, fn)
		if r.IgnoreComments {
			n -= commentLinesIn(f, fn, c.cmap.Filter(fn))
		}
		if n > r.Lines {
			return newFinding(f, model.Finding{Rule: model.RuleFunlen, Line: line, Value: n, Limit: r.Lines,
				Message: fmt.Sprintf("%d lines (> %d)", n, r.Lines)}), true
		}
	}
	return model.Finding{}, false
}

func bodyLines(f *source.File, fn *ast.FuncDecl) int {
	return f.Line(fn.End()) - f.Line(fn.Pos()) - 1
}

// commentLinesIn counts the comment lines strictly inside the function.
func commentLinesIn(f *source.File, fn *ast.FuncDecl, cmap ast.CommentMap) int {
	first, last := f.Line(fn.Pos()), f.Line(fn.End())
	n := 0
	for _, c := range cmap.Comments() {
		if f.Line(c.Pos()) > first && f.Line(c.End()) < last {
			n += len(c.List)
		}
	}
	return n
}

// withEnd sets EndLine to the end of the function holding the finding.
func withEnd(f *source.File, fd model.Finding) model.Finding {
	for _, fn := range f.Funcs {
		if fd.Line >= fn.Line && fd.Line <= fn.End {
			fd.EndLine = fn.End
		}
	}
	return fd
}
