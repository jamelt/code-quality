package web

import (
	"fmt"
	"sort"
	"strings"

	"codequality/config"
	"codequality/model"
)

// component is a component's parsed template; the Pug ones are kept for
// the clone search.
type component struct {
	file  *File
	tmpl  block
	nodes []*node
}

// templateFindings measures each component's template (size, depth) and
// returns the parsed Pug templates for the clone search.
func templateFindings(files []*File, rules *config.WebRules) ([]model.Finding, []component) {
	var out []model.Finding
	var comps []component
	for _, f := range files {
		b, ok := f.vueTemplate()
		if !ok {
			continue
		}
		c := component{file: f, tmpl: b, nodes: parsePug(b)}
		if b.Lang == "pug" {
			comps = append(comps, c)
		}
		out = append(out, c.sizeAndDepth(rules)...)
	}
	return out, comps
}

func (f *File) vueTemplate() (block, bool) {
	if !f.IsVue() {
		return block{}, false
	}
	return templateBlock(string(f.Src))
}

func (c component) sizeAndDepth(rules *config.WebRules) []model.Finding {
	f, b := c.file, c.tmpl
	var out []model.Finding
	if r := &rules.TemplateSize; f.checkedBy(r) {
		if n := lineCount(c.nodes); n > r.Lines {
			msg := fmt.Sprintf("template has %d lines (> %d): extract sections into child components", n, r.Lines)
			out = append(out, f.finding(model.Finding{Rule: model.RuleTemplateSize, Line: b.Line, Value: n, Limit: r.Lines, Message: msg}))
		}
	}
	if r := &rules.TemplateDepth; f.checkedBy(r) && b.Lang == "pug" {
		if d, line := depth(c.nodes); d > r.MaxDepth {
			msg := fmt.Sprintf("template nests %d levels deep (> %d)", d, r.MaxDepth)
			out = append(out, f.finding(model.Finding{Rule: model.RuleTemplateDepth, Line: line, Value: d, Limit: r.MaxDepth, Message: msg}))
		}
	}
	return out
}

// finding places fd in the file: it sets its file and package.
func (f *File) finding(fd model.Finding) model.Finding {
	fd.File, fd.Package = f.Rel, f.Dir
	return fd
}

// occurrence is one copy of a repeated template subtree.
type occurrence struct {
	file *File
	n    *node
}

// templateClones finds markup subtrees of at least r.Lines lines that occur
// more than once, in one template or across templates: each copy is a
// candidate for a shared child component. Only the largest repeated
// subtree is reported; its repeated parts are not.
func templateClones(comps []component, r *config.Rule) []model.Finding {
	if !r.Enabled {
		return nil
	}
	groups := map[string][]occurrence{}
	for _, c := range comps {
		if !c.file.checkedBy(r) {
			continue
		}
		walkNodes(c.nodes, func(n *node) {
			if n.size >= r.Lines {
				groups[n.sig] = append(groups[n.sig], occurrence{c.file, n})
			}
		})
	}
	return cloneFindings(repeated(groups))
}

// repeated keeps the groups with two or more copies, largest first.
func repeated(groups map[string][]occurrence) [][]occurrence {
	var out [][]occurrence
	for _, g := range groups {
		if len(g) > 1 {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i][0].n, out[j][0].n
		if a.size != b.size {
			return a.size > b.size
		}
		return out[i][0].file.Rel+fmt.Sprint(a.Line) < out[j][0].file.Rel+fmt.Sprint(b.Line)
	})
	return out
}

// cloneFindings reports each repeated subtree once per file: the value is
// the repeated lines in that file, and the message says where the other
// copies are. Subtrees inside an already reported one are skipped.
func cloneFindings(groups [][]occurrence) []model.Finding {
	covered := map[string][]*node{} // file -> reported subtrees
	var out []model.Finding
	for _, g := range groups {
		byFile := map[*File][]*node{}
		var order []*File
		for _, o := range g {
			if isCovered(covered[o.file.Rel], o.n) {
				continue
			}
			covered[o.file.Rel] = append(covered[o.file.Rel], o.n)
			if byFile[o.file] == nil {
				order = append(order, o.file)
			}
			byFile[o.file] = append(byFile[o.file], o.n)
		}
		for _, f := range order {
			out = append(out, cloneFinding(f, byFile[f], g))
		}
	}
	return out
}

func cloneFinding(f *File, copies []*node, group []occurrence) model.Finding {
	first, size := copies[0], copies[0].size
	where := elsewhere(f, group)
	if where == "" {
		where = fmt.Sprintf("lines %s", lineList(copies))
	}
	msg := fmt.Sprintf("%d lines of markup repeated %d times (%s): extract a component or a v-for",
		size, len(group), where)
	return f.finding(model.Finding{
		Rule: model.RuleTemplateClones, Line: first.Line, EndLine: copies[len(copies)-1].end,
		Value: size * len(copies), Message: msg,
	})
}

// elsewhere names a copy in another file, if there is one.
func elsewhere(f *File, group []occurrence) string {
	for _, o := range group {
		if o.file != f {
			return fmt.Sprintf("also %s:%d", o.file.Rel, o.n.Line)
		}
	}
	return ""
}

func lineList(nodes []*node) string {
	parts := make([]string, 0, min(len(nodes), 6))
	for i, n := range nodes {
		if i == 5 {
			parts = append(parts, "...")
			break
		}
		parts = append(parts, fmt.Sprint(n.Line))
	}
	return strings.Join(parts, ", ")
}

func isCovered(reported []*node, n *node) bool {
	for _, r := range reported {
		if n.Line >= r.Line && n.end <= r.end {
			return true
		}
	}
	return false
}
