package python

import (
	"context"
	"path"

	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

// checker runs the rules on the files of one project. perFile fills fs and
// byFile, which the other methods read.
type checker struct {
	ctx    context.Context
	cfg    *config.Config
	root   string
	p      *project
	fs     *measured.Index
	byFile map[string]*measured.Facts
}

// perFile runs the rules that judge each file on its own: the helper's
// measures, ruff and complexipy. The ratchet runs these on the base too.
func (c *checker) perFile(files []measured.Source) (*tally, error) {
	t := &tally{dirLines: map[string]int{}}
	c.byFile = map[string]*measured.Facts{}
	c.fs = measured.NewIndex(nil)
	if len(files) == 0 {
		return t, nil
	}
	m, err := measure(c.ctx, c.p, files)
	if err != nil {
		return nil, err
	}
	for i := range m.Files {
		fm := &m.Files[i]
		c.byFile[fm.File] = fm
		t.files++
		t.lines += fm.Lines
		t.dirLines[path.Dir(fm.File)] += fm.Lines
		t.findings = append(t.findings, measuredFindings(&c.cfg.Python, fm)...)
	}
	c.fs = measured.NewIndex(parsed(files, c.byFile))
	rf, err := c.ruffFindings()
	if err != nil {
		return nil, err
	}
	sf, err := c.stringComparisons()
	if err != nil {
		return nil, err
	}
	t.findings = append(t.findings, sf...)
	cf, err := c.cognitiveFindings()
	t.findings = append(append(t.findings, rf...), cf...)
	return t, err
}

// wholeTree runs the rules that compare files with each other or need the
// whole program: duplication and (opt-in) dead code. They have no base.
func (c *checker) wholeTree() ([]model.Finding, error) {
	var out []model.Finding
	if c.cfg.Python.Rules.Dupl.Enabled {
		df, err := c.dupFindings()
		if err != nil {
			return nil, err
		}
		out = append(out, df...)
	}
	if c.cfg.Python.Rules.Deadcode.Enabled {
		dead, err := c.deadFindings()
		if err != nil {
			return nil, err
		}
		out = append(out, dead...)
	}
	return out, nil
}

// applies reports whether rule r runs on the file at rel.
func (c *checker) applies(r *config.Rule, rel string) bool {
	return c.cfg.Python.Applies(r, rel)
}

// inFunc sets a finding's function, and its end line when unset, from the
// function whose span holds its line.
func (c *checker) inFunc(fd model.Finding) model.Finding {
	if fm := c.byFile[fd.File]; fm != nil {
		return measured.InFunc(fm, fd)
	}
	return fd
}

// parsed leaves out files the interpreter rejected: the other tools would
// only repeat the parse finding.
func parsed(files []measured.Source, byFile map[string]*measured.Facts) []measured.Source {
	var out []measured.Source
	for _, f := range files {
		if fm := byFile[f.Rel]; fm != nil && fm.Error == nil {
			out = append(out, f)
		}
	}
	return out
}
