package rules

import (
	"embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/llm"
	"codequality/model"
	"codequality/source"
)

// promptVersion is part of every cache key: bump it when a prompt changes.
const promptVersion = "go-1"

//go:embed prompts
var prompts embed.FS

// Target names a function the slow path should ask about: its file and the
// name source.FuncName gives it.
type Target struct {
	File, Func string
}

// LLMInput is what the slow-path checks are built from: the parsed files
// (shared code included), the functions to ask about, the run's findings
// and the LLM settings.
type LLMInput struct {
	Files    []*source.File
	Targets  []Target
	Findings []model.Finding
	Config   *config.LLM
}

// LLMChecks builds the Go slow-path checks for the target functions. Review
// (naming, comments) asks about every target, split about targets over a
// size or complexity limit, and reuse about targets outside the shared code
// that share words with something in the reuse index.
func LLMChecks(in LLMInput) ([]llm.Check, error) {
	files, findings, cfg := in.Files, in.Findings, in.Config
	system, err := prompts.ReadFile("prompts/system.txt")
	if err != nil {
		return nil, errors.Wrap(err, "read system prompt")
	}
	cands := candidates(files, in.Targets)
	idx := newIndex(files, cfg)
	checks := []struct {
		name  string
		rules []string
		keep  func(llm.Candidate) (llm.Candidate, bool)
	}{
		{"review", []string{model.RuleLLMNaming, model.RuleLLMComments}, keepAll},
		{"split", []string{model.RuleLLMSplit}, bigFunctions(findings)},
		{"reuse", []string{model.RuleLLMReuse}, idx.withContext(cfg)},
	}
	var out []llm.Check
	for _, c := range checks {
		tmpl, err := template.ParseFS(prompts, "prompts/"+c.name+".tmpl")
		if err != nil {
			return nil, errors.Wrapf(err, "parse %s prompt", c.name)
		}
		out = append(out, llm.Check{
			Name: "go-" + c.name, Version: promptVersion, Rules: c.rules,
			System: string(system), Prompt: tmpl, Candidates: filter(cands, c.keep),
		})
	}
	return out, nil
}

func keepAll(c llm.Candidate) (llm.Candidate, bool) { return c, true }

// bigFunctions keeps the functions with a cognitive-complexity or length finding.
func bigFunctions(findings []model.Finding) func(llm.Candidate) (llm.Candidate, bool) {
	big := map[Target]bool{}
	for _, f := range findings {
		if f.Rule == model.RuleCognitive || f.Rule == model.RuleFunlen {
			big[Target{f.File, f.Func}] = true
		}
	}
	return func(c llm.Candidate) (llm.Candidate, bool) {
		return c, big[Target{c.File, c.Func}]
	}
}

func filter(cands []llm.Candidate, keep func(llm.Candidate) (llm.Candidate, bool)) []llm.Candidate {
	var out []llm.Candidate
	for _, c := range cands {
		if k, ok := keep(c); ok {
			out = append(out, k)
		}
	}
	return out
}

// candidates turns targets into numbered source, skipping tests.
func candidates(files []*source.File, targets []Target) []llm.Candidate {
	byFile := map[string]*source.File{}
	for _, f := range files {
		byFile[f.Rel] = f
	}
	var out []llm.Candidate
	for _, t := range targets {
		f := byFile[t.File]
		if f == nil || f.IsTest {
			continue
		}
		for _, fn := range f.Funcs {
			if fn.Name == t.Func {
				out = append(out, llm.Candidate{
					File: f.Rel, Package: f.Dir, Func: fn.Name, Line: fn.Line, EndLine: fn.End,
					Code: numbered(f.Src, fn.Line, fn.End),
				})
			}
		}
	}
	return out
}

// numbered returns lines from..to of src, each prefixed with its number.
func numbered(src []byte, from, to int) string {
	lines := strings.Split(string(src), "\n")
	var b strings.Builder
	for n := from; n <= to && n <= len(lines); n++ {
		fmt.Fprintf(&b, "%5d  %s\n", n, lines[n-1])
	}
	return b.String()
}
