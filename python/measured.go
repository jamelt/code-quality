package python

import (
	"fmt"

	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

// judge is Python's settings and words for the shared rules.
func judge(cfg *config.Python) measured.Judge {
	return measured.Judge{
		Rules:   measured.RulesOf(&cfg.Rules),
		Applies: cfg.Applies,
		Words:   measured.Words{Self: "self", Doc: "docstring", Bool: "bool", State: "attributes"},
		Injects: func(r *config.Rule, typ string) bool { return typ == "Callable" || r.IsDependencyType(typ) },
	}
}

// measuredFindings applies the configured limits to the helper's measures.
func measuredFindings(cfg *config.Python, fm *measured.Facts) []model.Finding {
	rs := &cfg.Rules
	if fm.Error != nil {
		if !cfg.Applies(&rs.Parse, fm.File) {
			return nil
		}
		return []model.Finding{measured.Finding(model.Finding{Rule: model.RuleParse, File: fm.File, Line: fm.Error.Line, Value: 1,
			Message: "the project's Python cannot parse this file: " + fm.Error.Msg})}
	}
	out := judge(cfg).Findings(fm)
	if cfg.Applies(&rs.Imports, fm.File) {
		out = append(out, importFindings(&rs.Imports, fm)...)
	}
	return out
}

func importFindings(r *config.Rule, fm *measured.Facts) []model.Finding {
	var out []model.Finding
	for _, imp := range fm.Imports {
		for i := range r.Deny {
			d := &r.Deny[i]
			if d.ForbidsModule(imp.Module, fm.File) {
				fd := measured.Finding(model.Finding{Rule: model.RuleImports, File: fm.File, Line: imp.Line, Value: 1,
					Message: fmt.Sprintf("import %s is not allowed here: %s", imp.Module, d.Reason)})
				out = append(out, measured.InFunc(fm, fd))
			}
		}
	}
	return out
}
