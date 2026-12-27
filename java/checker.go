package java

import (
	"context"
	"os"

	"github.com/pkg/errors"

	"codequality/base"
	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

// checker runs the rules on a repository's Java files with one JDK. check
// fills byFile and files, which the slow path reads.
type checker struct {
	ctx    context.Context
	cfg    *config.Config
	root   string
	jdk    JDK
	byFile map[string]*FileMeasure
	files  *measured.Index
}

// findJDK finds the JDK once a run has a file to read.
func (c *checker) findJDK() error {
	if c.jdk.Java != "" {
		return nil
	}
	jdk, err := FindJDK(c.ctx)
	c.jdk = jdk
	return err
}

// toolFindings are what PMD finds in the files the helper could read.
func (c *checker) toolFindings(files []measured.Source) ([]model.Finding, error) {
	var parsed []measured.Source
	for _, f := range files {
		if fm := c.byFile[f.Rel]; fm != nil && fm.Error == nil {
			parsed = append(parsed, f)
		}
	}
	rs := &c.cfg.Java.Rules
	if len(parsed) == 0 || !rs.Gocognit.Enabled && !rs.Deadcode.Enabled && !rs.Dupl.Enabled {
		return nil, nil
	}
	bin, err := FindPMD(c.ctx)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "codequality-java-")
	if err != nil {
		return nil, errors.Wrap(err, "temp dir for PMD")
	}
	defer os.RemoveAll(dir)
	copies, err := writeCopies(dir, parsed, c.byFile)
	if err != nil {
		return nil, err
	}
	run := &toolRun{checker: c, bin: bin, dir: dir, copies: copies}
	out, err := run.ruleFindings()
	if err != nil {
		return nil, err
	}
	clones, err := run.dupFindings()
	return append(out, clones...), err
}

// check measures files and applies the rules; generated files are left out
// when the settings say so.
func (c *checker) check(files []measured.Source) (*tally, error) {
	t := &tally{dirLines: map[string]int{}}
	c.byFile = map[string]*FileMeasure{}
	c.files = measured.NewIndex(files)
	if len(files) == 0 {
		return t, nil
	}
	if err := c.findJDK(); err != nil {
		return nil, err
	}
	measures, err := c.jdk.Measure(c.ctx, c.cfg.Java.Release, files)
	if err != nil {
		return nil, err
	}
	for i := range measures {
		fm := &measures[i]
		if fm.Generated && c.cfg.SkipGenerated {
			continue
		}
		c.byFile[fm.File] = fm
		t.add(fm)
		t.findings = append(t.findings, c.fileFindings(fm)...)
	}
	tools, err := c.toolFindings(files)
	if err != nil {
		return nil, err
	}
	t.findings = append(t.findings, tools...)
	model.MarkReportOnly(t.findings, func(f model.Finding) bool {
		r := c.cfg.Java.Rules.Get(f.Rule)
		return r != nil && r.ReportOnlyTests && c.cfg.Java.IsTest(f.File)
	})
	base.Sort(t.findings)
	return t, nil
}
