package measured

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/pkg/errors"

	"codequality/llm"
	"codequality/model"
	"codequality/score"
)

// Targets are the functions to ask a model about, mapped to whether they are
// over a size or complexity limit. Tests never are.
type Targets struct {
	Top    int // a full run keeps the Top costliest
	IsTest func(rel string) bool
	Rules  score.Rules
}

// Of picks the targets of a run's result.
func (t Targets) Of(res *model.Result) map[llm.Target]bool {
	return llm.Ranking{
		Top:  t.Top,
		Keep: func(f model.Finding) bool { return !t.IsTest(f.File) },
		Cost: func(f model.Finding) float64 { return score.Cost(f, t.Rules) },
	}.Targets(res)
}

// Candidates are the numbered source of the target functions in files, keyed
// by rel.
func Candidates(idx *Index, files map[string]*Facts, targets map[llm.Target]bool) ([]llm.Candidate, error) {
	var out []llm.Candidate
	for rel, fm := range files {
		src := idx.ByRel(rel)
		if src == nil {
			continue
		}
		cands, err := fileCandidates(src, fm, targets)
		if err != nil {
			return nil, err
		}
		out = append(out, cands...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File+out[i].Func < out[j].File+out[j].Func })
	return out, nil
}

func fileCandidates(src *Source, fm *Facts, targets map[llm.Target]bool) ([]llm.Candidate, error) {
	var out []llm.Candidate
	var lines []string
	for i := range fm.Functions {
		fn := &fm.Functions[i]
		if _, ok := targets[llm.Target{File: src.Rel, Func: fn.Qualname}]; !ok {
			continue
		}
		if lines == nil {
			data, err := os.ReadFile(src.Abs)
			if err != nil {
				return nil, errors.Wrap(err, "read "+src.Rel)
			}
			lines = strings.Split(string(data), "\n")
		}
		out = append(out, llm.Candidate{File: src.Rel, Package: Finding(model.Finding{File: src.Rel}).Package,
			Func: fn.Qualname, Line: fn.Start, EndLine: fn.End, Code: numbered(lines, fn.Start, fn.End)})
	}
	return out, nil
}

// numbered is lines from..to (1-based) with their line numbers.
func numbered(lines []string, from, to int) string {
	var b strings.Builder
	for n := from; n <= to && n <= len(lines); n++ {
		fmt.Fprintf(&b, "%5d  %s\n", n, lines[n-1])
	}
	return b.String()
}
