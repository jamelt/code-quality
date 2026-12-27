package measured

import (
	"fmt"

	"codequality/base"

	"codequality/config"
	"codequality/model"
)

// file: the rules that judge the file as a whole.
func (j Judge) file(f *Facts) []model.Finding {
	var out []model.Finding
	if j.Applies(j.Rules.RestateDoc, f.File) {
		out = append(out, j.restatedDocs(f)...)
	}
	if j.Applies(j.Rules.Stepdown, f.File) {
		out = append(out, stepdown(f)...)
	}
	if r := j.Rules.MagicStrings; j.Applies(r, f.File) {
		out = append(out, repeatedStrings(f, r)...)
	}
	return append(out, j.readability(f)...)
}

// readability: long conditions, negations, noise comments and file size.
func (j Judge) readability(f *Facts) []model.Finding {
	var out []model.Finding
	if j.Applies(j.Rules.Condition, f.File) {
		out = append(out, conditions(f, j.Rules.Condition)...)
	}
	if j.Applies(j.Rules.Negation, f.File) {
		out = append(out, negations(f)...)
	}
	if j.Applies(j.Rules.NoiseComment, f.File) {
		out = append(out, noise(f)...)
	}
	if r := j.Rules.FileSize; j.Applies(r, f.File) && f.CodeLines > r.Lines {
		out = append(out, Finding(model.Finding{Rule: model.RuleFileSize, File: f.File, Line: 1, Value: f.CodeLines,
			Limit: r.Lines, Message: base.FileSizeMessage(f.CodeLines, r.Lines)}))
	}
	return out
}

func conditions(f *Facts, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, c := range f.Conditions {
		if c.Ops > r.MaxOperators {
			out = append(out, InFunc(f, Finding(model.Finding{Rule: model.RuleCondition, File: f.File, Line: c.Line,
				Value: c.Ops, Limit: r.MaxOperators, Message: base.ConditionMessage(c.Ops, r.MaxOperators)})))
		}
	}
	return out
}

func negations(f *Facts) []model.Finding {
	var out []model.Finding
	for _, n := range f.Negations {
		msg := base.NegatedElseMessage
		if n.Kind == "name" {
			if !base.NegativeName(n.Name) {
				continue
			}
			msg = base.DoubleNegativeMessage(n.Name)
		}
		out = append(out, InFunc(f, Finding(model.Finding{Rule: model.RuleNegation, File: f.File, Line: n.Line, Value: 1,
			Message: msg})))
	}
	return out
}

func noise(f *Facts) []model.Finding {
	var out []model.Finding
	for _, c := range f.Comments {
		if why := base.NoiseComment(c.Text, c.Code); why != "" {
			out = append(out, InFunc(f, Finding(model.Finding{Rule: model.RuleNoiseComment, File: f.File, Line: c.Line,
				Value: 1, Message: why})))
		}
	}
	return out
}

func (j Judge) restatedDocs(f *Facts) []model.Finding {
	var out []model.Finding
	for _, d := range f.Docs {
		if base.Restates(d.Name, d.Doc) {
			out = append(out, Finding(model.Finding{Rule: model.RuleRestateDoc, File: f.File, Func: d.Name, Line: d.Line, Value: 1,
				Message: fmt.Sprintf("the %s only restates %q; say why or what is not obvious, or delete it", j.Words.Doc, d.Name)}))
		}
	}
	return out
}

// stepdown reports functions and methods defined above the first function or
// class that calls them.
func stepdown(f *Facts) []model.Finding {
	var out []model.Finding
	for _, units := range f.Scopes {
		for _, m := range base.Stepdown(units) {
			out = append(out, Finding(model.Finding{Rule: model.RuleStepdown, File: f.File, Func: m.Callee.Name,
				Line: m.Callee.Line, EndLine: m.Callee.End, Value: 1, Message: base.StepdownMessage(m)}))
		}
	}
	return out
}

func repeatedStrings(f *Facts, r *config.Rule) []model.Finding {
	out := base.RepeatedStrings(f.Strings, r, "use a named constant or enum member")
	for _, choices := range f.Choices {
		fd, ok := base.StringAlternatives(choices, r, "consider an enum and use its members in the match")
		if ok {
			out = append(out, InFunc(f, fd))
		}
	}
	for i := range out {
		out[i].File = f.File
		out[i] = Finding(out[i])
	}
	return out
}
