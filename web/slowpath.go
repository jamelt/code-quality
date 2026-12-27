package web

import (
	"embed"
	"fmt"
	"path"
	"sort"
	"strings"
	"text/template"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/llm"
	"codequality/model"
	"codequality/score"
)

// promptVersion is part of every cache key: bump it when a prompt changes.
const promptVersion = "web-1"

//go:embed prompts
var prompts embed.FS

// slowPath asks the model about the run's target files and adds its advice
// as report-only findings (listed as new in a ratchet run, since they are
// about the change).
func (c *checker) slowPath(sc scope, res *model.Result, d *gitdiff.Diff) error {
	if c.opts.LLM == nil {
		return nil
	}
	checks, err := llmChecks(c.cfg, sc, c.targetFiles(sc.files, res, d))
	if err != nil {
		return err
	}
	adv, err := c.opts.LLM.Run(c.ctx, checks)
	advice, notes := adv.Findings, adv.Notes
	if err != nil {
		return err
	}
	res.Findings = append(res.Findings, advice...)
	if res.Ratchet != "" {
		res.New = append(res.New, advice...)
	}
	res.Notes = append(res.Notes, notes...)
	return nil
}

// targetFiles are the files to ask about: those the change touched
// (--diff), those with new or worse findings (--baseline), or the costliest.
func (c *checker) targetFiles(files []*File, res *model.Result, d *gitdiff.Diff) []*File {
	var keep func(*File) bool
	switch {
	case d != nil:
		keep = func(f *File) bool { return d.Touches(f.Rel, 1, f.LineCount()) }
	case res.Ratchet != "":
		named := map[string]bool{}
		for _, f := range res.New {
			named[f.File] = true
		}
		keep = func(f *File) bool { return named[f.Rel] }
	default:
		return c.costliest(files, res.Findings)
	}
	var out []*File
	for _, f := range files {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// costliest are the llm.top files whose findings cost the most to fix.
func (c *checker) costliest(files []*File, fs []model.Finding) []*File {
	rules, n := &c.cfg.Frontend.Rules, c.cfg.LLM.Top
	cost := map[string]float64{}
	for _, f := range fs {
		cost[f.File] += score.Cost(f, rules)
	}
	var out []*File
	for _, f := range files {
		if cost[f.Rel] > 0 {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return cost[out[i].Rel] > cost[out[j].Rel] })
	return out[:min(n, len(out))]
}

// llmChecks builds the four web checks for the targets.
func llmChecks(cfg *config.Config, sc scope, targets []*File) ([]llm.Check, error) {
	facts := sc.facts
	system, err := prompts.ReadFile("prompts/system.txt")
	if err != nil {
		return nil, errors.Wrap(err, "read system prompt")
	}
	index := sharedIndex(cfg, sc.files, facts)
	order := strings.Join(cfg.Frontend.Layout, " > ")
	specs := []struct {
		name, rule string
		cand       func(*File) (llm.Candidate, bool)
	}{
		{"split", model.RuleLLMSplit, func(f *File) (llm.Candidate, bool) { return templateCandidate(f, index) }},
		{"reuse", model.RuleLLMReuse, func(f *File) (llm.Candidate, bool) {
			return fileCandidate(f, index), index != "" && !cfg.Frontend.IsShared(f.Rel)
		}},
		{"naming", model.RuleLLMNaming, func(f *File) (llm.Candidate, bool) { return fileCandidate(f, ""), true }},
		{"layout", model.RuleLLMLayout, func(f *File) (llm.Candidate, bool) {
			return fileCandidate(f, order), order != "" && facts[f.Abs].Layout != nil
		}},
	}
	var out []llm.Check
	for _, s := range specs {
		tmpl, err := template.ParseFS(prompts, "prompts/"+s.name+".tmpl")
		if err != nil {
			return nil, errors.Wrapf(err, "parse %s prompt", s.name)
		}
		out = append(out, llm.Check{
			Name: "web-" + s.name, Version: promptVersion, Rules: []string{s.rule},
			System: string(system), Prompt: tmpl, Candidates: candidates(targets, s.cand),
		})
	}
	return out, nil
}

func candidates(targets []*File, cand func(*File) (llm.Candidate, bool)) []llm.Candidate {
	var out []llm.Candidate
	for _, f := range targets {
		if c, ok := cand(f); ok {
			out = append(out, c)
		}
	}
	return out
}

func fileCandidate(f *File, context string) llm.Candidate {
	lines := strings.Split(strings.TrimRight(string(f.Src), "\n"), "\n")
	return llm.Candidate{
		File: f.Rel, Package: f.Dir, Line: 1, EndLine: len(lines),
		Code: numbered(lines, 1), Context: context,
	}
}

// templateCandidate asks about a component's template only.
func templateCandidate(f *File, index string) (llm.Candidate, bool) {
	b, ok := f.vueTemplate()
	if !ok || len(b.Body) == 0 {
		return llm.Candidate{}, false
	}
	return llm.Candidate{
		File: f.Rel, Package: f.Dir, Line: b.Line, EndLine: b.Line + len(b.Body) - 1,
		Code: numbered(b.Body, b.Line), Context: index,
	}, true
}

func numbered(lines []string, first int) string {
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "%5d  %s\n", first+i, l)
	}
	return b.String()
}

// sharedIndex lists the shared components and the exports of shared modules
// in scope, one per line, for the split and reuse checks.
func sharedIndex(cfg *config.Config, files []*File, facts map[string]lintFile) string {
	var lines []string
	for _, f := range files {
		if !cfg.Frontend.IsShared(f.Rel) || f.IsTest {
			continue
		}
		if f.IsVue() {
			lines = append(lines, fmt.Sprintf("- component %s (%s)", strings.TrimSuffix(path.Base(f.Rel), ".vue"), f.Rel))
		} else if ex := facts[f.Abs].Exports; len(ex) > 0 {
			lines = append(lines, fmt.Sprintf("- %s (%s)", strings.Join(ex, ", "), f.Rel))
		}
	}
	return strings.Join(lines, "\n")
}
