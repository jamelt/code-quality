package rules

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"unicode"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// Kinds of comment group, for commentedCode.
const (
	docComment  = 1
	cgoPreamble = 2
)

// notCode matches comment lines that are never code: compiler, linter and
// IDE directives (GoLand's language=, noinspection), task markers, and
// example-output headers.
var notCode = regexp.MustCompile(`^(go:|nolint|lint:|\+build|#|export |line |language=|noinspection|TODO|FIXME|XXX|NOTE|BUG|HACK|Output:|Unordered output:)`)

// commentLine is one line of a comment with its source line number.
type commentLine struct {
	line int
	text string // trimmed
	raw  string // as written after the comment marker
}

// commentedCode reports comment groups made only of Go code: code left
// behind instead of deleted (git keeps the history). A group that mixes prose
// and code is an explanation with an example, and is skipped, as are the
// indented examples of doc comments and the cgo preamble.
func commentedCode(f *source.File, _ *config.Rule) []model.Finding {
	docs := docGroups(f.AST)
	var out []model.Finding
	for _, cg := range f.AST.Comments {
		if docs[cg] == cgoPreamble || !f.StartsLine(cg.Pos()) {
			continue // C code, or a remark at the end of a code line
		}
		lines := commentLines(f, cg)
		if docs[cg] == docComment {
			lines = withoutExamples(lines)
		}
		runs := codeRuns(lines)
		if codeLines(runs) < meaningfulLines(lines) {
			continue // prose with an example in it, not code left behind
		}
		for _, run := range runs {
			first, last := run[0].line, run[len(run)-1].line
			msg := fmt.Sprintf("%d lines of commented-out code; delete them", len(run))
			fd := newFinding(f, model.Finding{Rule: model.RuleCommentedCode, Line: first,
				Value: len(run), Message: msg})
			fd.EndLine = last
			out = append(out, fd)
		}
	}
	return out
}

// docGroups marks doc comments, and the cgo preamble (C code above import "C").
func docGroups(f *ast.File) map[*ast.CommentGroup]int {
	out := map[*ast.CommentGroup]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.FuncDecl:
			out[d.Doc] = docComment
		case *ast.GenDecl:
			out[d.Doc] = docComment
			if len(d.Specs) > 0 && isImportC(d.Specs[0]) {
				out[d.Doc] = cgoPreamble
			}
		case *ast.TypeSpec:
			out[d.Doc] = docComment
		case *ast.ValueSpec:
			out[d.Doc] = docComment
		case *ast.Field:
			out[d.Doc] = docComment
		}
		return true
	})
	out[f.Doc] = docComment
	delete(out, nil)
	return out
}

func isImportC(s ast.Spec) bool {
	is, ok := s.(*ast.ImportSpec)
	return ok && is.Path.Value == `"C"`
}

// commentLines flattens a comment group to trimmed text lines. A raw copy
// of each line is kept so doc comments can drop their indented examples.
func commentLines(f *source.File, cg *ast.CommentGroup) []commentLine {
	var out []commentLine
	for _, c := range cg.List {
		line := f.Line(c.Pos())
		text := strings.TrimPrefix(c.Text, "//")
		if strings.HasPrefix(c.Text, "/*") {
			text = strings.TrimSuffix(strings.TrimPrefix(c.Text, "/*"), "*/")
		}
		for i, l := range strings.Split(text, "\n") {
			out = append(out, commentLine{line: line + i, text: strings.TrimSpace(l), raw: l})
		}
	}
	return out
}

// withoutExamples blanks the indented lines of a doc comment: godoc code
// blocks are examples, not leftovers.
func withoutExamples(lines []commentLine) []commentLine {
	out := make([]commentLine, len(lines))
	for i, l := range lines {
		if strings.HasPrefix(l.raw, "\t") || strings.HasPrefix(l.raw, "  ") {
			l.text = ""
		}
		out[i] = l
	}
	return out
}

func codeLines(runs [][]commentLine) int {
	n := 0
	for _, r := range runs {
		n += len(r)
	}
	return n
}

// meaningfulLines counts the lines that are neither blank nor markers.
func meaningfulLines(lines []commentLine) int {
	n := 0
	for _, l := range lines {
		if l.text != "" && !notCode.MatchString(l.text) {
			n++
		}
	}
	return n
}

// codeRuns splits lines into blank-separated blocks and keeps the parts that
// parse as code: the whole block if it parses, else the lines that do alone.
func codeRuns(lines []commentLine) [][]commentLine {
	var out [][]commentLine
	for _, block := range blocks(lines) {
		if isCode(joinText(block)) {
			out = append(out, block)
			continue
		}
		var run []commentLine
		for _, l := range block {
			if isCode(l.text) {
				run = append(run, l)
				continue
			}
			if len(run) > 0 {
				out = append(out, run)
			}
			run = nil
		}
		if len(run) > 0 {
			out = append(out, run)
		}
	}
	return out
}

func blocks(lines []commentLine) [][]commentLine {
	var out [][]commentLine
	var cur []commentLine
	for _, l := range lines {
		if l.text == "" || notCode.MatchString(l.text) {
			if len(cur) > 0 {
				out = append(out, cur)
			}
			cur = nil
			continue
		}
		cur = append(cur, l)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func joinText(lines []commentLine) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = l.text
	}
	return strings.Join(parts, "\n")
}

// isCode reports whether text parses as Go statements or declarations that
// do something; prose that happens to parse ("Note: x") does not count.
func isCode(text string) bool {
	fset := token.NewFileSet()
	src := "package p\nfunc _() {\n" + text + "\n}"
	if f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution); err == nil {
		return anyEffect(f.Decls[0].(*ast.FuncDecl).Body.List)
	}
	if !strings.ContainsAny(text, "{=(") {
		return false // "type of thing" parses as a declaration
	}
	f, err := parser.ParseFile(fset, "", "package p\n"+text, parser.SkipObjectResolution)
	return err == nil && len(f.Decls) > 0
}

func anyEffect(stmts []ast.Stmt) bool {
	for _, s := range stmts {
		if hasEffect(s) {
			return true
		}
	}
	return false
}

func hasEffect(s ast.Stmt) bool {
	switch x := s.(type) {
	case *ast.ExprStmt:
		_, isCall := x.X.(*ast.CallExpr)
		return isCall
	case *ast.LabeledStmt:
		// Go labels are rarely capitalised; prose headings ("Example:") are.
		return !unicode.IsUpper(rune(x.Label.Name[0])) && hasEffect(x.Stmt)
	case *ast.ReturnStmt:
		return len(x.Results) > 0
	case *ast.BlockStmt:
		return anyEffect(x.List)
	case *ast.EmptyStmt, *ast.BranchStmt, *ast.BadStmt:
		return false
	}
	return true // assignments, if, for, switch, defer, go, declarations...
}
