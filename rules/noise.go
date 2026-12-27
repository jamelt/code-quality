package rules

import (
	"go/ast"
	"strings"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// noiseComments reports the file's noise comments.
func noiseComments(f *source.File, _ *config.Rule) []model.Finding {
	lines := strings.Split(string(f.Src), "\n")
	var out []model.Finding
	for _, cg := range f.AST.Comments {
		for _, c := range cg.List {
			pos := f.Fset.Position(c.Pos())
			code := ""
			if pos.Line <= len(lines) && pos.Column-1 <= len(lines[pos.Line-1]) {
				code = lines[pos.Line-1][:pos.Column-1]
			}
			if why := base.NoiseComment(commentText(c), code); why != "" {
				out = append(out, newFinding(f, model.Finding{Rule: model.RuleNoiseComment, Line: pos.Line, Value: 1, Message: why}))
			}
		}
	}
	return out
}

// commentText is a comment without its // or /* */ markers.
func commentText(c *ast.Comment) string {
	t := strings.TrimPrefix(c.Text, "//")
	t = strings.TrimSuffix(strings.TrimPrefix(t, "/*"), "*/")
	return t
}
