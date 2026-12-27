package measured

import (
	"fmt"
	"sort"
	"strings"

	"codequality/base"

	"codequality/model"
)

// class: cohesion, pass-through, setter injection and type size.
func (j Judge) class(rel string, c *Class) []model.Finding {
	var out []model.Finding
	if r := j.Rules.Cohesion; j.Applies(r, rel) && c.Stateful >= r.MinMethods && len(c.Groups) > 1 {
		parts := make([]string, len(c.Groups))
		for i, g := range c.Groups {
			parts[i] = "{" + strings.Join(g, " ") + "}"
		}
		out = append(out, c.finding(rel, model.Finding{Rule: model.RuleCohesion, Value: len(c.Groups), Limit: 1,
			Message: fmt.Sprintf("%s does %d unrelated jobs: methods %s share no %s or calls; split the class",
				c.Name, len(c.Groups), strings.Join(parts, " "), j.Words.State)}))
	}
	if j.Applies(j.Rules.Passthrough, rel) {
		if field, n := mostForwarded(c.Forwards); n >= base.MinForwarders && float64(n) >= base.ForwardShare*float64(c.Methods) {
			out = append(out, c.finding(rel, model.Finding{Rule: model.RulePassthrough, Value: n,
				Message: fmt.Sprintf("%d of %s's %d methods only forward to %s.%s; use %s directly instead of the layer",
					n, c.Name, c.Methods, j.Words.Self, field, field)}))
		}
	}
	if j.Applies(j.Rules.Setter, rel) {
		out = append(out, j.setters(rel, c)...)
	}
	if r := j.Rules.TypeSize; j.Applies(r, rel) && c.Methods > r.MaxMethods {
		out = append(out, c.finding(rel, model.Finding{Rule: model.RuleTypeSize, Value: c.Methods, Limit: r.MaxMethods,
			Message: base.TypeSizeMessage(c.Methods, r.MaxMethods)}))
	}
	return out
}

// finding is a finding on the class itself.
func (c *Class) finding(rel string, fd model.Finding) model.Finding {
	fd.File, fd.Func, fd.Line, fd.EndLine = rel, c.Name, c.Line, c.End
	return Finding(fd)
}

// setters: setter methods that store a dependency on the object.
func (j Judge) setters(rel string, c *Class) []model.Finding {
	var out []model.Finding
	for _, s := range c.Setters {
		if j.Injects(j.Rules.Setter, s.Type) {
			out = append(out, Finding(model.Finding{Rule: model.RuleSetter, File: rel, Func: c.Name + "." + s.Method,
				Line: s.Line, EndLine: s.End, Value: 1,
				Message: fmt.Sprintf("%s stores the dependency %s (%s) on %s; pass it to the constructor instead",
					s.Method, s.Param, s.Type, j.Words.Self)}))
		}
	}
	return out
}

// mostForwarded is the field most methods forward to, and how many.
func mostForwarded(forwards map[string]string) (string, int) {
	counts := map[string]int{}
	for _, field := range forwards {
		counts[field]++
	}
	fields := make([]string, 0, len(counts))
	for f := range counts {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	best, n := "", 0
	for _, f := range fields {
		if counts[f] > n {
			best, n = f, counts[f]
		}
	}
	return best, n
}
