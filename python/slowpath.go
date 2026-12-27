package python

import (
	"embed"

	"codequality/llm"
	"codequality/measured"
	"codequality/model"
)

//go:embed prompts/*
var prompts embed.FS

// promptVersion is part of the cache key: bump it when a prompt changes.
const promptVersion = "1"

// slowPath asks the model about the run's target functions and adds its
// advice as report-only findings (listed as new in a ratchet run, since they
// are about the change).
func (s *session) slowPath(scopes []scope, res *model.Result) error {
	if s.opts.LLM == nil {
		return nil
	}
	targets := measured.Targets{Top: s.cfg.LLM.Top, IsTest: s.cfg.Python.IsTest, Rules: &s.cfg.Python.Rules}.Of(res)
	var cands []llm.Candidate
	for _, sc := range scopes {
		cs, err := sc.c.candidates(targets)
		if err != nil {
			return err
		}
		cands = append(cands, cs...)
	}
	checks, err := llm.FunctionChecks{Lang: "python", Version: promptVersion, Prompts: prompts}.Build(cands, targets)
	if err != nil {
		return err
	}
	return measured.Advice{Runner: s.opts.LLM, Checks: checks}.AddTo(s.ctx, res)
}

// candidates are the numbered source of this project's target functions.
func (c *checker) candidates(targets map[llm.Target]bool) ([]llm.Candidate, error) {
	return measured.Candidates(c.fs, c.byFile, targets)
}
