package measured

import (
	"fmt"
	"path"

	"codequality/config"
	"codequality/model"
	"codequality/score"
)

// RuleSet is one language's settings for the rules judged from measures.
type RuleSet struct {
	Funlen, Gocyclo, Nestif, Signature, FlagParam, CommentDensity, RestateDoc, Stepdown *config.Rule
	Cohesion, Passthrough, Setter, TypeSize, Condition, Negation, NoiseComment          *config.Rule
	FileSize, MagicStrings                                                              *config.Rule
}

// RulesOf picks the judged rules out of a language's settings.
func RulesOf(s score.Rules) RuleSet {
	return RuleSet{
		Funlen: s.Get(model.RuleFunlen), Gocyclo: s.Get(model.RuleCyclomatic), Nestif: s.Get(model.RuleNesting),
		Signature: s.Get(model.RuleSignature), FlagParam: s.Get(model.RuleFlagParam),
		CommentDensity: s.Get(model.RuleCommentDensity), RestateDoc: s.Get(model.RuleRestateDoc),
		Stepdown: s.Get(model.RuleStepdown), Cohesion: s.Get(model.RuleCohesion),
		Passthrough: s.Get(model.RulePassthrough), Setter: s.Get(model.RuleSetter), TypeSize: s.Get(model.RuleTypeSize),
		Condition: s.Get(model.RuleCondition), Negation: s.Get(model.RuleNegation),
		NoiseComment: s.Get(model.RuleNoiseComment), FileSize: s.Get(model.RuleFileSize),
		MagicStrings: s.Get(model.RuleMagicStrings),
	}
}

// Words are how a language names things in messages.
type Words struct {
	Self  string // self, this
	Doc   string // docstring, Javadoc
	Bool  string // bool, boolean
	State string // what methods share: attributes, fields
}

// Judge turns measures into findings with one language's settings and words.
type Judge struct {
	Rules   RuleSet
	Applies func(r *config.Rule, rel string) bool
	Words   Words
	// Injects reports whether a setter's parameter type is a dependency.
	Injects func(r *config.Rule, typeName string) bool
}

// Findings are a parsed file's findings for every rule in the set.
func (j Judge) Findings(f *Facts) []model.Finding {
	var out []model.Finding
	for i := range f.Functions {
		fn := &f.Functions[i]
		out = append(out, j.size(f.File, fn)...)
		out = append(out, j.shape(f.File, fn)...)
	}
	for i := range f.Classes {
		out = append(out, j.class(f.File, &f.Classes[i])...)
	}
	return append(out, j.file(f)...)
}

// Finding fills in the package (the file's directory).
func Finding(fd model.Finding) model.Finding {
	fd.Package = path.Dir(fd.File)
	return fd
}

// FuncFinding is a finding on function fn of the file at rel.
func FuncFinding(rel string, fn *Function, fd model.Finding) model.Finding {
	fd.File, fd.Func, fd.EndLine = rel, fn.Qualname, fn.End
	if fd.Line == 0 {
		fd.Line = fn.Line
	}
	return Finding(fd)
}

// InFunc sets the finding's function, and its end line when unset, from the
// function whose span holds its line.
func InFunc(f *Facts, fd model.Finding) model.Finding {
	if fn := f.FuncAt(fd.Line); fn != nil {
		fd.Func = fn.Qualname
		if fd.EndLine == 0 {
			fd.EndLine = fn.End
		}
	}
	return fd
}

// size: length, cyclomatic complexity and nested ifs.
func (j Judge) size(rel string, fn *Function) []model.Finding {
	var out []model.Finding
	if r := j.Rules.Funlen; j.Applies(r, rel) {
		switch {
		case r.Statements > 0 && fn.Statements > r.Statements:
			out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleFunlen, Value: fn.Statements, Limit: r.Statements,
				Message: fmt.Sprintf("%d statements (> %d)", fn.Statements, r.Statements)}))
		case r.Lines > 0 && fn.Lines > r.Lines:
			out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleFunlen, Value: fn.Lines, Limit: r.Lines,
				Message: fmt.Sprintf("%d lines (> %d)", fn.Lines, r.Lines)}))
		}
	}
	if r := j.Rules.Gocyclo; j.Applies(r, rel) && fn.Cyclo > r.MinComplexity {
		out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleCyclomatic, Value: fn.Cyclo, Limit: r.MinComplexity,
			Message: fmt.Sprintf("cyclomatic complexity %d (> %d)", fn.Cyclo, r.MinComplexity)}))
	}
	if r := j.Rules.Nestif; j.Applies(r, rel) {
		for _, c := range fn.Nestif {
			if c.Value >= r.MinComplexity {
				out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleNesting, Line: c.Line, Value: c.Value,
					Limit: r.MinComplexity - 1, Message: fmt.Sprintf("nested if complexity %d (>= %d)", c.Value, r.MinComplexity)}))
			}
		}
	}
	return out
}

// shape: signature, flag parameters and comment density.
func (j Judge) shape(rel string, fn *Function) []model.Finding {
	var out []model.Finding
	if r := j.Rules.Signature; j.Applies(r, rel) && !fn.Exempt {
		out = append(out, j.signature(rel, fn)...)
	}
	if j.Applies(j.Rules.FlagParam, rel) {
		for _, name := range fn.Flags {
			out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleFlagParam, Value: 1,
				Message: fmt.Sprintf("%s parameter %s selects behaviour; split the function or pass a named option", j.Words.Bool, name)}))
		}
	}
	if r := j.Rules.CommentDensity; j.Applies(r, rel) && fn.Comments > r.MaxComments {
		out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleCommentDensity, Value: fn.Comments, Limit: r.MaxComments,
			Message: fmt.Sprintf("%d comment lines inside the body (> %d); let names and small functions explain the code", fn.Comments, r.MaxComments)}))
	}
	return out
}

func (j Judge) signature(rel string, fn *Function) []model.Finding {
	r := j.Rules.Signature
	var out []model.Finding
	if r.MaxParams > 0 && fn.Params > r.MaxParams {
		out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleSignature, Value: fn.Params, Limit: r.MaxParams,
			Message: fmt.Sprintf("%d parameters (> %d); make it a method on the class that owns this data, pass an object that already models it, or split the function (a new class only for a real concept with its own behaviour, not a bag of arguments for one call)", fn.Params, r.MaxParams)}))
	}
	if r.MaxResults > 0 && fn.Results > r.MaxResults {
		out = append(out, FuncFinding(rel, fn, model.Finding{Rule: model.RuleSignature, Value: fn.Results, Limit: r.MaxResults,
			Message: fmt.Sprintf("%d results (> %d); return an object that models the result, make it a method that updates %s, or split the function (not a tuple or dataclass of values for one call)", fn.Results, r.MaxResults, j.Words.Self)}))
	}
	return out
}
