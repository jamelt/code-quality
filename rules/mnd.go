package rules

import (
	"fmt"
	"go/ast"
	"regexp"

	"codequality/base"

	mnd "github.com/tommy-muehle/go-mnd/v2"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// mndMessage is go-mnd's report: the number and the check that found it.
var mndMessage = regexp.MustCompile(`^Magic number: (.+), in <(\w+)> detected$`)

// magicNumbers runs go-mnd, golangci-lint's mnd, on one file with its default
// settings (0 and 1 are fine; time.Date and strconv arguments too).
func magicNumbers(f *source.File, _ *config.Rule) []model.Finding {
	var out []model.Finding
	files := []*ast.File{f.AST}
	pass := &analysis.Pass{
		Analyzer: mnd.Analyzer, Fset: f.Fset, Files: files,
		ResultOf: map[*analysis.Analyzer]any{inspect.Analyzer: inspector.New(files)},
		Report: func(d analysis.Diagnostic) {
			out = append(out, newFinding(f, model.Finding{Rule: model.RuleMnd, Line: f.Line(d.Pos), Value: 1,
				Message: mndText(d.Message)}))
		},
	}
	if _, err := mnd.Analyzer.Run(pass); err != nil {
		panic(fmt.Sprintf("mnd on %s: %v", f.Rel, err)) // go-mnd returns no errors
	}
	return out
}

func mndText(msg string) string {
	m := mndMessage.FindStringSubmatch(msg)
	if m == nil {
		return msg
	}
	return base.MagicNumberMessage(m[1], m[2])
}
