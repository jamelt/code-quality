package service

import (
	"context"
	"sort"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/model"
	"codequality/rules"
	"codequality/score"
	"codequality/source"
)

// slowPath asks the model about the run's target functions and adds its
// advice as report-only findings (listed as new in a ratchet run, since they
// are about the change).
func (r checkRun) slowPath(ctx context.Context, d *gitdiff.Diff) error {
	cfg, opts, files, res := r.cfg, r.opts, r.files, r.res
	if opts.LLM == nil {
		return nil
	}
	shared, err := indexFiles(cfg, opts.Root, files)
	if err != nil {
		return err
	}
	checks, err := rules.LLMChecks(rules.LLMInput{
		Files: append(files, shared...), Targets: r.targets(d), Findings: res.Findings, Config: &cfg.LLM,
	})
	if err != nil {
		return err
	}
	adv, err := opts.LLM.Run(ctx, checks)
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

// targets are the functions to ask about: those the change touched (--diff),
// those with new or worse findings (--baseline), or the costliest ones.
func (r checkRun) targets(d *gitdiff.Diff) []rules.Target {
	switch {
	case d != nil:
		return touched(r.files, d)
	case r.res.Ratchet != "":
		return functionsOf(r.res.New)
	}
	return costliest(r.res.Findings, &r.cfg.Rules, r.cfg.LLM.Top)
}

func touched(files []*source.File, d *gitdiff.Diff) []rules.Target {
	var out []rules.Target
	for _, f := range files {
		for _, fn := range f.Funcs {
			if d.Touches(f.Rel, fn.Line, fn.End) {
				out = append(out, rules.Target{File: f.Rel, Func: fn.Name})
			}
		}
	}
	return out
}

func functionsOf(fs []model.Finding) []rules.Target {
	seen := map[rules.Target]bool{}
	var out []rules.Target
	for _, f := range fs {
		t := rules.Target{File: f.File, Func: f.Func}
		if f.Func != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// costliest are the n functions whose findings cost the most to fix.
func costliest(fs []model.Finding, rs *config.Rules, n int) []rules.Target {
	cost := map[rules.Target]float64{}
	for _, f := range fs {
		if f.Func != "" {
			cost[rules.Target{File: f.File, Func: f.Func}] += score.Cost(f, rs)
		}
	}
	out := make([]rules.Target, 0, len(cost))
	for t, c := range cost {
		if c > 0 {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if cost[out[i]] != cost[out[j]] {
			return cost[out[i]] > cost[out[j]]
		}
		return out[i].File+out[i].Func < out[j].File+out[j].Func
	})
	return out[:min(n, len(out))]
}

// indexFiles parses the shared code for the reuse index that the run did
// not already load, so a subtree run can still be offered the shared helpers.
func indexFiles(cfg *config.Config, root string, loaded []*source.File) ([]*source.File, error) {
	if len(cfg.LLM.Index) == 0 {
		return nil, nil
	}
	have := map[string]bool{}
	for _, f := range loaded {
		have[f.Rel] = true
	}
	all, err := source.Find(root, []string{root}, cfg.Excluded)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range all {
		if rel := source.Rel(root, p); cfg.LLM.Indexed(rel) && !have[rel] {
			paths = append(paths, p)
		}
	}
	return source.Parse(root, paths)
}
