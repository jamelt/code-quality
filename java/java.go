package java

import (
	"context"
	"path"
	"time"

	"codequality/config"
	"codequality/llm"
	"codequality/measured"
	"codequality/model"
	"codequality/score"
)

// Options say what to check and how to ratchet.
type Options struct {
	Root     string
	Paths    []string // files or directories in scope; default: the root
	DiffRef  string
	Baseline string
	// LLM, when set, asks a model about the target functions (--llm).
	LLM   *llm.Runner
	Notes []string
}

// tally is what the tools found and how much code they read.
type tally struct {
	findings []model.Finding
	files    int
	lines    int
	dirLines map[string]int
}

// Run checks the repository's Java files.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	rs := &cfg.Java.Rules
	res := &model.Result{Root: opts.Root, Rules: model.JavaRules, ReportOnly: reportOnly(rs), Notes: opts.Notes}
	files, err := inScope(cfg, opts)
	if err != nil {
		return nil, err
	}
	c := &checker{ctx: ctx, cfg: cfg, root: opts.Root}
	all, err := c.check(files)
	if err != nil {
		return nil, err
	}
	res.Files, res.Lines, res.Findings = all.files, all.lines, all.findings
	if err := c.applyRatchet(opts, files, res); err != nil {
		return nil, err
	}
	if err := c.slowPath(ctx, opts.LLM, res); err != nil {
		return nil, err
	}
	score.Scale{Rules: rs, Grades: cfg.Score.Grades}.Fill(res, all.dirLines)
	res.Elapsed = time.Since(start)
	return res, nil
}

// inScope are the Java files under the PATH arguments.
func inScope(cfg *config.Config, opts Options) ([]measured.Source, error) {
	files, err := Find(cfg, opts.Root)
	if err != nil {
		return nil, err
	}
	var out []measured.Source
	for _, f := range files {
		if measured.UnderAny(opts.Root, opts.Paths, f.Rel) {
			out = append(out, f)
		}
	}
	return out, nil
}

func reportOnly(rs *config.JavaRules) map[string]bool {
	out := map[string]bool{}
	for _, ri := range model.JavaRules {
		if !rs.Gates(ri.Name) {
			out[ri.Name] = true
		}
	}
	return out
}

// add counts a measured file.
func (t *tally) add(fm *FileMeasure) {
	t.files++
	t.lines += fm.Lines
	t.dirLines[path.Dir(fm.File)] += fm.Lines
}
