package java

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strings"
	"text/template"

	"github.com/pkg/errors"

	"codequality/llm"
	"codequality/measured"
	"codequality/model"
)

//go:embed prompts/*
var prompts embed.FS

// promptVersion is part of the cache key: bump it when a prompt changes.
const promptVersion = "1"

// slowPath asks the model about the run's target methods.
func (c *checker) slowPath(ctx context.Context, runner *llm.Runner, res *model.Result) error {
	if runner == nil {
		return nil
	}
	targets := measured.Targets{Top: c.cfg.LLM.Top, IsTest: c.cfg.Java.IsTest, Rules: &c.cfg.Java.Rules}.Of(res)
	cands, err := c.candidates(targets)
	if err != nil {
		return err
	}
	checks, err := llm.FunctionChecks{Lang: "java", Version: promptVersion, Prompts: prompts}.Build(cands, targets)
	if err != nil {
		return err
	}
	reuse, err := c.reuseCheck(cands)
	if err != nil {
		return err
	}
	return measured.Advice{Runner: runner, Checks: append(checks, reuse...)}.AddTo(ctx, res)
}

// candidates are the numbered source of the target methods.
func (c *checker) candidates(targets map[llm.Target]bool) ([]llm.Candidate, error) {
	facts := map[string]*measured.Facts{}
	for rel, fm := range c.byFile {
		facts[rel] = &fm.Facts
	}
	return measured.Candidates(c.files, facts, targets)
}

// reuseCheck asks whether a target outside the shared code rebuilds one of
// its public methods; with nothing shared there is nothing to ask.
func (c *checker) reuseCheck(cands []llm.Candidate) ([]llm.Check, error) {
	index := c.sharedIndex()
	if index == "" {
		return nil, nil
	}
	var outside []llm.Candidate
	for _, cand := range cands {
		if !c.cfg.LLM.Indexed(cand.File) {
			cand.Context = index
			outside = append(outside, cand)
		}
	}
	system, err := prompts.ReadFile("prompts/system.txt")
	if err != nil {
		return nil, errors.Wrap(err, "read system prompt")
	}
	tmpl, err := template.ParseFS(prompts, "prompts/reuse.tmpl")
	if err != nil {
		return nil, errors.Wrap(err, "parse reuse prompt")
	}
	return []llm.Check{{Name: "java-reuse", Version: promptVersion, Rules: []string{model.RuleLLMReuse},
		System: string(system), Prompt: tmpl, Candidates: outside}}, nil
}

// sharedIndex lists the public methods of the files under llm.index, one a
// line with its first doc sentence.
func (c *checker) sharedIndex() string {
	var lines []string
	for rel, fm := range c.byFile {
		if !c.cfg.LLM.Indexed(rel) || c.cfg.Java.IsTest(rel) {
			continue
		}
		for _, fn := range fm.Functions {
			if fn.Exported {
				owner := fn.Qualname[:strings.LastIndex(fn.Qualname, ".")]
				lines = append(lines, strings.TrimSuffix(fmt.Sprintf("- %s.%s (%s) — %s", owner, fn.Signature, rel, fn.Doc), " — "))
			}
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}
