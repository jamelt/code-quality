package shell

import (
	"context"
	"time"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/llm"
	"codequality/model"
	"codequality/ratchet"
	"codequality/score"
)

// Options says what to check and against what.
type Options struct {
	Root     string   // findings are relative to this directory
	Paths    []string // files or directories in scope
	DiffRef  string   // ratchet against the merge base of this git ref
	Baseline string   // ratchet against this baseline file
	// LLM, when set, asks a model about the target functions (--llm).
	LLM   *llm.Runner
	Notes []string // shown in the report, such as why --llm was skipped
}

// baseSet is what the base versions of the changed scripts give: their
// findings, and notes on the ones that could not be compared.
type baseSet struct {
	findings []model.Finding
	notes    []string
}

// Run checks the shell scripts under opts.Paths with cfg, then asks the
// model about the target functions when opts.LLM is set. It returns the
// same model.Result as the Go checks, so reports, the ratchet and the debt
// score work unchanged.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	rels, err := Find(opts.Root, opts.Paths, cfg.Excluded)
	if err != nil {
		return nil, err
	}
	checker := New(&cfg.Shell)
	head, err := checker.check(opts.Root, JscpdIn(opts.Root, cfg.Frontend.Projects), rels)
	if err != nil {
		return nil, err
	}
	rules := &cfg.Shell.Rules
	res := &model.Result{
		Root: opts.Root, Files: head.scripts, Lines: head.lines, Findings: head.findings,
		Rules: model.ShellRules, ReportOnly: reportOnly(rules), Notes: opts.Notes,
	}
	if err := checker.applyRatchet(opts, rels, res); err != nil {
		return nil, err
	}
	if err := (advisor{ctx: ctx, runner: opts.LLM, cfg: cfg}).advise(head.parsed, res); err != nil {
		return nil, err
	}
	grades := cfg.Score.Grades
	score.Scale{Rules: rules, Grades: grades}.Fill(res, head.dirLines)
	res.Elapsed = time.Since(start)
	return res, nil
}

func reportOnly(rs *config.ShellRules) map[string]bool {
	out := map[string]bool{}
	for _, ri := range model.ShellRules {
		if !rs.Gates(ri.Name) {
			out[ri.Name] = true
		}
	}
	return out
}

// applyRatchet fills res.New in --diff or --baseline mode.
func (c *Checker) applyRatchet(opts Options, rels []string, res *model.Result) error {
	switch {
	case opts.DiffRef != "":
		d, err := gitdiff.Open(opts.Root, opts.DiffRef)
		if err != nil {
			return err
		}
		base, err := c.baseFindings(d, rels)
		if err != nil {
			return err
		}
		res.Notes = append(res.Notes, base.notes...)
		touched := func(f model.Finding) bool {
			from, to := f.Span()
			return d.Touches(f.File, from, to)
		}
		res.New = ratchet.Worse(res.Findings, ratchet.Groups(base.findings), touched)
		res.Ratchet = "changes since " + opts.DiffRef + " (merge base " + d.Base[:min(10, len(d.Base))] + ")"
	case opts.Baseline != "":
		base, err := ratchet.Load(opts.Baseline)
		if err != nil {
			return err
		}
		res.New = ratchet.Worse(res.Findings, base, nil)
		res.Ratchet = "baseline " + opts.Baseline
	}
	return nil
}

// baseFindings runs the per-script rules on the merge-base version of each
// changed script. ShellCheck and duplication have no base, so their
// findings on changed lines count as new: touch a line, fix what it has.
func (c *Checker) baseFindings(d *gitdiff.Diff, rels []string) (baseSet, error) {
	inScope := make(map[string]bool, len(rels))
	for _, rel := range rels {
		inScope[rel] = true
	}
	var out baseSet
	for _, rel := range d.Files() {
		if !inScope[rel] {
			continue
		}
		data, err := d.BaseContent(rel)
		if err != nil {
			return baseSet{}, err
		}
		s, err := ParseBytes(rel, data)
		if err != nil {
			out.notes = append(out.notes, model.UnparsedBaseNote(rel, err))
			continue
		}
		out.findings = append(out.findings, c.Script(s)...)
	}
	return out, nil
}
