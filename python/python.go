// Package python checks Python code on the same debt scale as Go: the
// project's own interpreter runs an embedded stdlib helper for the metrics
// no maintained tool computes with Go's semantics, and the project's ruff,
// complexipy, jscpd and (opt-in) vulture cover the rest. Every tool comes
// from the project's uv environment, so the versions are the ones uv.lock pins.
package python

import (
	"context"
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
	Paths    []string // files or directories in scope; default: the projects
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

// scope is one project's checker, the files it checked and what it found.
type scope struct {
	c     *checker
	files []measured.Source
	found *tally
}

// session is one run's context, settings and options.
type session struct {
	ctx  context.Context
	cfg  *config.Config
	opts Options
}

// Run checks the Python projects in the config.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	rs := &cfg.Python.Rules
	res := &model.Result{Root: opts.Root, Rules: model.PythonRules, ReportOnly: reportOnly(rs), Notes: opts.Notes}
	all := &tally{dirLines: map[string]int{}}
	s := &session{ctx: ctx, cfg: cfg, opts: opts}
	var scopes []scope
	for _, rel := range cfg.Python.Projects {
		sc, err := s.checkProject(rel)
		if err != nil {
			return nil, err
		}
		all.add(sc.found)
		scopes = append(scopes, *sc)
	}
	res.Files, res.Lines, res.Findings = all.files, all.lines, all.findings
	if err := applyRatchet(opts, scopes, res); err != nil {
		return nil, err
	}
	if err := s.slowPath(scopes, res); err != nil {
		return nil, err
	}
	score.Scale{Rules: rs, Grades: cfg.Score.Grades}.Fill(res, all.dirLines)
	res.Elapsed = time.Since(start)
	return res, nil
}

// checkProject runs every rule on one project's files in scope.
func (s *session) checkProject(rel string) (*scope, error) {
	p, err := openProject(s.opts.Root, rel)
	if err != nil {
		return nil, err
	}
	if err := p.requireTools(neededTools(s.cfg, s.opts.Root)); err != nil {
		return nil, err
	}
	files, err := findFiles(s.cfg, s.opts.Root, p)
	if err != nil {
		return nil, err
	}
	files = inScope(s.opts, files)
	c := &checker{ctx: s.ctx, cfg: s.cfg, root: s.opts.Root, p: p}
	t, err := c.perFile(files)
	if err != nil {
		return nil, err
	}
	tree, err := c.wholeTree()
	t.findings = append(t.findings, tree...)
	model.MarkReportOnly(t.findings, func(f model.Finding) bool {
		r := s.cfg.Python.Rules.Get(f.Rule)
		return r != nil && r.ReportOnlyTests && s.cfg.Python.IsTest(f.File)
	})
	return &scope{c: c, files: files, found: t}, err
}

func (t *tally) add(o *tally) {
	t.findings = append(t.findings, o.findings...)
	t.files += o.files
	t.lines += o.lines
	for d, n := range o.dirLines {
		t.dirLines[d] += n
	}
}

func reportOnly(rs *config.PythonRules) map[string]bool {
	out := map[string]bool{}
	for _, ri := range model.PythonRules {
		if !rs.Gates(ri.Name) {
			out[ri.Name] = true
		}
	}
	return out
}

// inScope keeps the files under the PATH arguments, when there are any.
func inScope(opts Options, files []measured.Source) []measured.Source {
	var out []measured.Source
	for _, f := range files {
		if measured.UnderAny(opts.Root, opts.Paths, f.Rel) {
			out = append(out, f)
		}
	}
	return out
}

// applyRatchet fills res.New in --diff or --baseline mode. The base side of
// a diff is checked with head's tools, so a tool upgrade cannot make
// untouched code look worse. Duplication and dead code have no base, so
// their findings on added lines count as new.
func applyRatchet(opts Options, scopes []scope, res *model.Result) error {
	r := measured.Ratchet{Root: opts.Root, DiffRef: opts.DiffRef, Baseline: opts.Baseline,
		Pathspec: "*.py", TmpPrefix: "codequality-pybase-"}
	return r.Apply(res, func(tree measured.BaseTree) ([]model.Finding, error) {
		return baseFindings(tree, scopes)
	})
}

// baseFindings checks the merge-base version of each changed file.
func baseFindings(tree measured.BaseTree, scopes []scope) ([]model.Finding, error) {
	var out []model.Finding
	for _, sc := range scopes {
		base, err := tree.Write(sc.files, tree.Diff.Files())
		if err != nil {
			return nil, err
		}
		bc := &checker{ctx: sc.c.ctx, cfg: sc.c.cfg, root: sc.c.root, p: sc.c.p}
		t, err := bc.perFile(base)
		if err != nil {
			return nil, err
		}
		out = append(out, t.findings...)
	}
	return out, nil
}
