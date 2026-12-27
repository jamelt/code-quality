package rules

import (
	"fmt"

	"github.com/golangci/dupl/lib"
	"github.com/pkg/errors"

	"codequality/base"
	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// clone is one copy in a dupl issue.
type clone interface {
	LineStart() int
	LineEnd() int
}

// Duplicates finds token-level clones across the files the rule applies to,
// with the library golangci-lint's dupl runs. Each clone is reported once,
// pointing at the next copy.
func Duplicates(files []*source.File, r *config.Rule) ([]model.Finding, error) {
	if !r.Enabled {
		return nil, nil
	}
	byAbs := map[string]*source.File{}
	var paths []string
	for _, f := range files {
		if r.Applies(f.Rel) {
			byAbs[f.Abs] = f
			paths = append(paths, f.Abs)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	issues, err := lib.Run(paths, r.Threshold)
	if err != nil {
		return nil, errors.Wrap(err, "dupl")
	}
	var out []model.Finding
	for _, is := range issues {
		f, other := byAbs[is.From.Filename()], byAbs[is.To.Filename()]
		if f == nil || other == nil {
			continue
		}
		out = append(out, cloneSite{file: f, other: other, from: is.From, to: is.To}.finding())
	}
	base.Sort(out)
	return out, nil
}

// cloneSite is one dupl issue in the checked files: the clone at from in file
// duplicates the one at to in other.
type cloneSite struct {
	file, other *source.File
	from, to    clone
}

func (c cloneSite) finding() model.Finding {
	f, other, from, to := c.file, c.other, c.from, c.to
	lines := from.LineEnd() - from.LineStart() + 1
	msg := fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", from.LineStart(), from.LineEnd(),
		other.Rel, to.LineStart(), to.LineEnd())
	fd := newFinding(f, model.Finding{Rule: model.RuleDuplicate, Line: from.LineStart(), Value: lines, Message: msg})
	fd.EndLine = from.LineEnd()
	fd.Func = f.FuncIn(fd.Line, fd.EndLine) // a clone can start above its function
	return fd
}
