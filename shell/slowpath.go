package shell

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strings"

	"codequality/config"
	"codequality/llm"
	"codequality/model"
	"codequality/score"
)

//go:embed prompts/*
var prompts embed.FS

// promptVersion is part of the cache key: bump it when a prompt changes.
const promptVersion = "1"

// advisor asks a model about a run's target functions (--llm) and adds its
// advice as report-only findings, listed as new in a ratchet run since they
// are about the change.
type advisor struct {
	ctx    context.Context
	runner *llm.Runner
	cfg    *config.Config
}

func (a advisor) advise(scripts []*Script, res *model.Result) error {
	if a.runner == nil {
		return nil
	}
	targets := a.targets(res)
	checks, err := llm.FunctionChecks{Lang: "bash", Version: promptVersion, Prompts: prompts}.Build(candidates(scripts, targets), targets)
	if err != nil {
		return err
	}
	adv, err := a.runner.Run(a.ctx, checks)
	if err != nil {
		return err
	}
	res.Findings = append(res.Findings, adv.Findings...)
	if res.Ratchet != "" {
		res.New = append(res.New, adv.Findings...)
	}
	res.Notes = append(res.Notes, adv.Notes...)
	return nil
}

// targets are the functions to ask about. The top-level statements and bats
// tests never are.
func (a advisor) targets(res *model.Result) map[llm.Target]bool {
	rules := &a.cfg.Shell.Rules
	return llm.Ranking{
		Top:  a.cfg.LLM.Top,
		Keep: func(f model.Finding) bool { return f.Func != topLevel && !strings.HasSuffix(f.File, ".bats") },
		Cost: func(f model.Finding) float64 { return score.Cost(f, rules) },
	}.Targets(res)
}

// candidates are the numbered source of the target functions in scripts.
func candidates(scripts []*Script, targets map[llm.Target]bool) []llm.Candidate {
	var out []llm.Candidate
	for _, s := range scripts {
		var lines []string
		for _, f := range s.Funcs {
			if _, ok := targets[llm.Target{File: s.Rel, Func: f.Name}]; !ok {
				continue
			}
			if lines == nil {
				lines = strings.Split(string(s.Src), "\n")
			}
			out = append(out, llm.Candidate{File: s.Rel, Package: s.Dir, Func: f.Name,
				Line: f.Line, EndLine: f.End, Code: numbered(lines, f.Line, f.End)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File+out[i].Func < out[j].File+out[j].Func })
	return out
}

// numbered is lines from..to (1-based) with their line numbers.
func numbered(lines []string, from, to int) string {
	var b strings.Builder
	for n := from; n <= to && n <= len(lines); n++ {
		fmt.Fprintf(&b, "%5d  %s\n", n, lines[n-1])
	}
	return b.String()
}
