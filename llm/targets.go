package llm

import (
	"sort"

	"codequality/model"
)

// Target is a function to ask the model about.
type Target struct {
	File, Func string
}

// sizeRules are the findings that make a function a split candidate.
var sizeRules = map[string]bool{
	model.RuleCognitive: true, model.RuleCyclomatic: true, model.RuleFunlen: true, model.RuleNesting: true,
}

// Ranking chooses the functions a run asks the model about.
type Ranking struct {
	Top  int                         // a full run keeps the Top costliest; 0 keeps all
	Keep func(model.Finding) bool    // false leaves a finding out (a test, say)
	Cost func(model.Finding) float64 // debt of one finding
}

// Targets maps the functions to ask about to whether they are over a size or
// complexity limit: those with new or worse findings in a ratchet run, else
// the Top costliest.
func (r Ranking) Targets(res *model.Result) map[Target]bool {
	src, top := res.Findings, r.Top
	if res.Ratchet != "" {
		src, top = res.New, 0
	}
	cost := map[Target]float64{}
	big := map[Target]bool{}
	for _, f := range src {
		if f.Func == "" || !r.Keep(f) {
			continue
		}
		t := Target{f.File, f.Func}
		cost[t] += r.Cost(f)
		big[t] = big[t] || sizeRules[f.Rule]
	}
	ranked := make([]Target, 0, len(cost))
	for t := range cost {
		ranked = append(ranked, t)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if cost[ranked[i]] != cost[ranked[j]] {
			return cost[ranked[i]] > cost[ranked[j]]
		}
		return ranked[i].File+ranked[i].Func < ranked[j].File+ranked[j].Func
	})
	if top > 0 && len(ranked) > top {
		ranked = ranked[:top]
	}
	out := make(map[Target]bool, len(ranked))
	for _, t := range ranked {
		out[t] = big[t]
	}
	return out
}
