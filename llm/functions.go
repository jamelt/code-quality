package llm

import (
	"io/fs"
	"text/template"

	"github.com/pkg/errors"

	"codequality/model"
)

// FunctionChecks are a language's two questions about its target functions:
// a naming and comment review of each, and a split of those over a size or
// complexity limit. Prompts holds prompts/system.txt, prompts/review.tmpl
// and prompts/split.tmpl.
type FunctionChecks struct {
	Lang    string // prefix of the check names
	Version string // part of the cache key: bump it when a prompt changes
	Prompts fs.FS
}

// Build asks the review of every candidate and the split of those targets
// maps to true.
func (fc FunctionChecks) Build(cands []Candidate, targets map[Target]bool) ([]Check, error) {
	var split []Candidate
	for _, c := range cands {
		if targets[Target{File: c.File, Func: c.Func}] {
			split = append(split, c)
		}
	}
	system, err := fs.ReadFile(fc.Prompts, "prompts/system.txt")
	if err != nil {
		return nil, errors.Wrap(err, "read system prompt")
	}
	specs := []struct {
		name  string
		rules []string
		cands []Candidate
	}{
		{"review", []string{model.RuleLLMNaming, model.RuleLLMComments}, cands},
		{"split", []string{model.RuleLLMSplit}, split},
	}
	var out []Check
	for _, sp := range specs {
		tmpl, err := template.ParseFS(fc.Prompts, "prompts/"+sp.name+".tmpl")
		if err != nil {
			return nil, errors.Wrapf(err, "parse %s prompt", sp.name)
		}
		out = append(out, Check{Name: fc.Lang + "-" + sp.name, Version: fc.Version, Rules: sp.rules,
			System: string(system), Prompt: tmpl, Candidates: sp.cands})
	}
	return out, nil
}
