package rust

import (
	"fmt"
	"strings"

	"codequality/base"
	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

type fileJudgment struct {
	cfg  *config.Rust
	file *input
	out  []model.Finding
}

func (c *checker) findings(file *input) []model.Finding {
	j := fileJudgment{cfg: &c.cfg.Rust, file: file}
	facts := &file.facts
	if facts.Error != nil {
		j.add(model.Finding{Rule: model.RuleParse, Line: facts.Error.Line, Value: 1, Message: facts.Error.Msg}, false)
		return j.out
	}
	for _, f := range facts.Functions {
		j.function(f)
	}
	for _, hit := range facts.EarlyReturns {
		j.add(model.Finding{Rule: model.RuleEarlyReturn, Line: hit.Span.Line, EndLine: hit.Span.End,
			Func: hit.Function, Value: 1, Message: "the preceding branch exits; move this else after it"}, hit.Test)
	}
	for _, site := range facts.Imports {
		j.imports(site)
	}
	if limit := j.cfg.Rules.FileSize.Lines; facts.CodeLines > limit {
		j.add(model.Finding{Rule: model.RuleFileSize, Line: 1, EndLine: facts.Lines, Value: facts.CodeLines,
			Limit: limit, Message: base.FileSizeMessage(facts.CodeLines, limit)}, false)
	}
	return j.out
}

func (j *fileJudgment) add(f model.Finding, test bool) {
	r := j.cfg.Rules.Get(f.Rule)
	test = test || j.file.Test
	if !j.cfg.Applies(r, j.file.Rel, test) {
		return
	}
	f.File = j.file.Rel
	f.ReportOnly = test && r.ReportOnlyTests
	j.out = append(j.out, measured.Finding(f))
}

func (j *fileJudgment) function(f function) {
	rs := &j.cfg.Rules
	judge := measured.Judge{
		Rules:   measured.RuleSet{Funlen: &rs.Funlen, Gocyclo: &rs.Gocyclo, Nestif: &rs.Nestif},
		Applies: func(r *config.Rule, rel string) bool { return j.cfg.Applies(r, rel, f.Test || j.file.Test) },
	}
	if !rs.Funlen.IgnoreComments {
		f.Lines = f.RawLines
	}
	facts := measured.Facts{File: j.file.Rel, Functions: []measured.Function{f.Function}}
	for _, finding := range judge.Findings(&facts) {
		j.add(finding, f.Test)
	}
	r := &rs.Gocognit
	if f.Cognitive > r.MinComplexity {
		j.functionFinding(f, model.Finding{Rule: model.RuleCognitive, Value: f.Cognitive, Limit: r.MinComplexity,
			Message: fmt.Sprintf("cognitive complexity %d (> %d)", f.Cognitive, r.MinComplexity)})
	}
	if !f.Exempt {
		j.signature(f)
	}
}

func (j *fileJudgment) functionFinding(fn function, f model.Finding) {
	f.Func, f.Line, f.EndLine = fn.Qualname, fn.Line, fn.End
	j.add(f, fn.Test)
}

func (j *fileJudgment) signature(fn function) {
	r := &j.cfg.Rules.Signature
	if r.MaxParams > 0 && fn.Params > r.MaxParams && !r.IsConstructorName(fn.Name) {
		j.functionFinding(fn, model.Finding{Rule: model.RuleSignature, Value: fn.Params, Limit: r.MaxParams,
			Message: fmt.Sprintf("%d parameters (> %d); use an existing domain type, a focused method, or a split", fn.Params, r.MaxParams)})
	}
	for _, name := range fn.Flags {
		j.functionFinding(fn, model.Finding{Rule: model.RuleFlagParam, Value: 1,
			Message: fmt.Sprintf("bool parameter %s selects behavior; consider an enum, named option, or separate functions", name)})
	}
}

func (j *fileJudgment) imports(site importSite) {
	r := &j.cfg.Rules.Imports
	for i := range r.Deny {
		rule := &r.Deny[i]
		if !rule.ForbidsRustImport(site.Module, j.file.Rel) {
			continue
		}
		message := fmt.Sprintf("import %s is denied", site.Module)
		if why := strings.TrimSpace(rule.Reason); why != "" {
			message += ": " + why
		}
		j.add(model.Finding{Rule: model.RuleImports, Line: site.Line, Value: 1,
			Func: j.file.funcAt(site.Line, site.Line), KeyDetail: site.Module, Message: message}, site.Test)
	}
}

func (f *input) funcAt(from, to int) string {
	var best function
	for _, fn := range f.facts.Functions {
		if fn.Start <= from && to <= fn.End && fn.Start >= best.Start {
			best = fn
		}
	}
	return best.Qualname
}
