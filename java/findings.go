package java

import (
	"fmt"
	"slices"
	"strings"

	"codequality/base"
	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

// judge is Java's settings and words for the shared rules.
func judge(cfg *config.Java) measured.Judge {
	return measured.Judge{
		Rules:   measured.RulesOf(&cfg.Rules),
		Applies: cfg.Applies,
		Words:   measured.Words{Self: "this", Doc: "Javadoc", Bool: "boolean", State: "fields"},
		Injects: func(r *config.Rule, typ string) bool { return functional(typ) || r.IsDependencyType(typ) },
	}
}

// functional reports whether a type is a java.util.function type or one of
// the two older ones: a function passed in as a dependency.
func functional(typ string) bool {
	if typ == "Runnable" || typ == "Callable" {
		return true
	}
	for _, suffix := range []string{"Function", "Supplier", "Consumer", "Predicate", "Operator"} {
		if strings.HasSuffix(typ, suffix) {
			return true
		}
	}
	return false
}

// fileFindings applies every rule PMD does not run to one file's measures.
func (c *checker) fileFindings(fm *FileMeasure) []model.Finding {
	cfg := &c.cfg.Java
	rs := &cfg.Rules
	if fm.Error != nil {
		if !cfg.Applies(&rs.Parse, fm.File) {
			return nil
		}
		return []model.Finding{measured.Finding(model.Finding{Rule: model.RuleParse, File: fm.File,
			Line: fm.Error.Line, Value: 1, Message: fm.Error.Msg})}
	}
	out := c.judged(&fm.Facts)
	if cfg.Applies(&rs.Imports, fm.File) {
		out = append(out, importFindings(&rs.Imports, fm)...)
	}
	return append(out, c.hitFindings(fm)...)
}

// judged are the shared rules' findings, without the signatures of
// constructors the settings free.
func (c *checker) judged(fm *measured.Facts) []model.Finding {
	signature := &c.cfg.Java.Rules.Signature
	return slices.DeleteFunc(judge(&c.cfg.Java).Findings(fm), func(f model.Finding) bool {
		if f.Rule != model.RuleSignature {
			return false
		}
		parts := strings.Split(f.Func, ".")
		constructor := len(parts) > 1 && parts[len(parts)-1] == parts[len(parts)-2]
		return constructor && signature.IsConstructorName(parts[len(parts)-1])
	})
}

func importFindings(r *config.Rule, fm *FileMeasure) []model.Finding {
	var out []model.Finding
	for _, imp := range fm.Imports {
		for i := range r.Deny {
			if d := &r.Deny[i]; d.ForbidsModule(imp.Module, fm.File) {
				out = append(out, measured.InFunc(&fm.Facts, measured.Finding(model.Finding{
					Rule: model.RuleImports, File: fm.File, Line: imp.Line, Value: 1,
					Message: fmt.Sprintf("import %s is not allowed here: %s", imp.Module, d.Reason)})))
			}
		}
	}
	return out
}

// hitFindings are the findings of the places the syntactic rules matched.
func (c *checker) hitFindings(fm *FileMeasure) []model.Finding {
	cfg := &c.cfg.Java
	var out []model.Finding
	for _, h := range fm.Hits {
		r := cfg.Rules.Get(h.Rule)
		if r == nil || !cfg.Applies(r, fm.File) || !wanted(r, h, cfg.IsTest(fm.File)) {
			continue
		}
		fd := model.Finding{Rule: h.Rule, File: fm.File, Line: h.Line, EndLine: h.End, Value: 1,
			Func: h.Func, Message: message(h)}
		switch h.Rule {
		case model.RuleCommentedCode:
			fd.Value = h.End - h.Line + 1
		case model.RuleInit:
			fd.KeyDetail = h.Detail
		}
		if fd.Func == "" {
			fd = measured.InFunc(&fm.Facts, fd)
		}
		out = append(out, measured.Finding(fd))
	}
	return out
}

// wanted leaves out test assertions outside tests and function fields outside
// the dependency types.
func wanted(r *config.Rule, h Hit, test bool) bool {
	switch h.Rule {
	case model.RuleTestAssert:
		return test
	case model.RuleFuncFields:
		return r.StructSuffix != "" && strings.HasSuffix(h.Func, r.StructSuffix)
	}
	return true
}

// message is a hit's finding message.
func message(h Hit) string {
	switch h.Rule {
	case model.RuleEarlyReturn:
		if h.Kind == "body" {
			return fmt.Sprintf("the if branch ends in %s; drop the else and outdent its block", h.Detail)
		}
		return fmt.Sprintf("the else branch ends in %s; invert the condition and %s early", h.Detail, h.Detail)
	case model.RuleSwallowed:
		return swallowedMessage(h) + "; rethrow it, handle it, or log why it does not matter"
	case model.RuleInit:
		return fmt.Sprintf("calls %s in static initialization. Move it to explicit startup.", h.Detail)
	case model.RuleTestAssert:
		switch h.Kind {
		case "assert":
			return "assert is skipped without -ea; use the test library's assertions"
		case "simplify":
			return "this assertion has a more precise form; use " + h.Detail
		}
		return "hand-rolled assertion; use assertEquals, assertTrue or assertThrows"
	case model.RuleFuncFields:
		return h.Detail + " is a functional-interface field; use a small interface and constructor injection"
	case model.RuleSetter:
		field, annotation, _ := strings.Cut(h.Detail, "@")
		return fmt.Sprintf("@%s injects the field %s; pass it to the constructor instead", annotation, field)
	case model.RuleMnd:
		return base.MagicNumberMessage(h.Detail, h.Kind)
	}
	return fmt.Sprintf("%d lines of commented-out code; delete them", h.End-h.Line+1)
}

func swallowedMessage(h Hit) string {
	switch h.Kind {
	case "empty":
		return fmt.Sprintf("the catch block for %s is empty", h.Detail)
	case "continue":
		return h.Detail + " is dropped with continue"
	}
	return h.Detail + " is replaced by null"
}
