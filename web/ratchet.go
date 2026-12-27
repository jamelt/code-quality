package web

import (
	"os"
	"path/filepath"

	"github.com/pkg/errors"

	"codequality/gitdiff"
	"codequality/model"
	"codequality/ratchet"
)

// pathspecs are the front-end files a diff looks at.
var pathspecs = []string{"*.vue", "*.ts", "*.mts", "*.js", "*.mjs", "*.tsx", "*.jsx"}

// applyRatchet fills res.New; it returns the diff in --diff mode.
func (c *checker) applyRatchet(files []*File, res *model.Result) (*gitdiff.Diff, error) {
	opts := c.opts
	switch {
	case opts.DiffRef != "":
		d, err := gitdiff.Open(opts.Root, opts.DiffRef, pathspecs...)
		if err != nil {
			return nil, err
		}
		res.New, err = c.againstDiff(d, files, res.Findings)
		res.Ratchet = "changes since " + opts.DiffRef + " (merge base " + d.Base[:min(10, len(d.Base))] + ")"
		return d, err
	case opts.Baseline != "":
		base, err := ratchet.Load(opts.Baseline)
		if err != nil {
			return nil, err
		}
		res.New = ratchet.Worse(res.Findings, base, nil)
		res.Ratchet = "baseline " + opts.Baseline
	}
	return nil, nil
}

// againstDiff keeps findings on added lines whose group is new or worse than
// in the same file at the merge base. Duplication, repeated markup and dead
// code have no base, so any of their findings on added lines count as new.
func (c *checker) againstDiff(d *gitdiff.Diff, files []*File, head []model.Finding) ([]model.Finding, error) {
	base, err := c.baseFindings(d, files)
	if err != nil {
		return nil, err
	}
	touched := func(f model.Finding) bool {
		from, to := f.Span()
		return d.Touches(f.File, from, to)
	}
	return ratchet.Worse(head, ratchet.Groups(base), touched), nil
}

// baseFindings runs the per-file checks on the base version of each changed
// file in scope, written to a temporary tree under the same relative paths.
func (c *checker) baseFindings(d *gitdiff.Diff, files []*File) ([]model.Finding, error) {
	tmp, err := os.MkdirTemp("", "codequality-base-")
	if err != nil {
		return nil, errors.Wrap(err, "base tree")
	}
	defer os.RemoveAll(tmp)
	base, err := c.writeBase(d, tmp, files)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, project := range projects(base) {
		ch, err := c.checkFiles(project, tmp, inProject(base, project))
		if err != nil {
			return nil, err
		}
		out = append(out, ch.findings...)
	}
	return out, nil
}

func (c *checker) writeBase(d *gitdiff.Diff, tmp string, files []*File) ([]*File, error) {
	inScope := map[string]*File{}
	for _, f := range files {
		inScope[f.Rel] = f
	}
	var out []*File
	for _, rel := range d.Files() {
		head := inScope[rel]
		if head == nil {
			continue
		}
		data, err := d.BaseContent(rel)
		if err != nil {
			return nil, err
		}
		abs := filepath.Join(tmp, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, errors.Wrap(err, "base tree")
		}
		if err := os.WriteFile(abs, data, 0o644); err != nil {
			return nil, errors.Wrap(err, "base tree")
		}
		out = append(out, newFile(File{Abs: abs, Rel: rel, Project: head.Project, Src: data}, c.cfg))
	}
	return out, nil
}
