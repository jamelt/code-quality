package measured

import (
	"os"
	"path/filepath"

	"github.com/pkg/errors"

	"codequality/gitdiff"
	"codequality/model"
	"codequality/ratchet"
)

// Ratchet says what a run is compared with.
type Ratchet struct {
	Root, DiffRef, Baseline string
	Pathspec                string // the language's files, such as *.py
	TmpPrefix               string // names the base tree's temporary directory
}

// BaseTree is where the merge-base versions of a diff's files are written.
type BaseTree struct {
	Diff *gitdiff.Diff
	Dir  string
}

// Apply fills res.New in --diff or --baseline mode. base checks the
// merge-base versions, written into the tree it is given.
func (r Ratchet) Apply(res *model.Result, base func(BaseTree) ([]model.Finding, error)) error {
	switch {
	case r.DiffRef != "":
		d, err := gitdiff.Open(r.Root, r.DiffRef, r.Pathspec)
		if err != nil {
			return err
		}
		was, err := r.checkBase(d, base)
		if err != nil {
			return err
		}
		touched := func(f model.Finding) bool {
			from, to := f.Span()
			return d.Touches(f.File, from, to)
		}
		res.New = ratchet.Worse(res.Findings, ratchet.Groups(was), touched)
		res.Ratchet = "changes since " + r.DiffRef + " (merge base " + d.Base[:min(10, len(d.Base))] + ")"
	case r.Baseline != "":
		was, err := ratchet.Load(r.Baseline)
		if err != nil {
			return err
		}
		res.New = ratchet.Worse(res.Findings, was, nil)
		res.Ratchet = "baseline " + r.Baseline
	}
	return nil
}

func (r Ratchet) checkBase(d *gitdiff.Diff, base func(BaseTree) ([]model.Finding, error)) ([]model.Finding, error) {
	tmp, err := os.MkdirTemp("", r.TmpPrefix)
	if err != nil {
		return nil, errors.Wrap(err, "base tree")
	}
	defer os.RemoveAll(tmp)
	return base(BaseTree{Diff: d, Dir: tmp})
}

// Write writes the base version of each file in files that changed lists, at
// its current path, and returns those copies.
func (t BaseTree) Write(files []Source, changed []string) ([]Source, error) {
	d, dir := t.Diff, t.Dir
	want := map[string]bool{}
	for _, rel := range changed {
		want[rel] = true
	}
	var out []Source
	for _, f := range files {
		if !want[f.Rel] {
			continue
		}
		data, err := d.BaseContent(d.BaseRel(f.Rel))
		if err != nil {
			return nil, err
		}
		abs := filepath.Join(dir, filepath.FromSlash(f.Rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, errors.Wrap(err, "base tree")
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			return nil, errors.Wrap(err, "base tree")
		}
		out = append(out, Source{Rel: f.Rel, Abs: abs, Mod: f.Mod, Test: f.Test})
	}
	return out, nil
}
