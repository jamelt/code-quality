package shell

import (
	"bytes"
	"fmt"

	"mvdan.cc/sh/v3/syntax"

	"codequality/config"
	"codequality/model"
)

// Checker runs the shell rules with one configuration.
type Checker struct {
	cfg    *config.Shell
	guards guardSet
	format *formatter
}

// New returns a checker for cfg's shell block.
func New(cfg *config.Shell) *Checker {
	guards := make(guardSet, len(cfg.Guards))
	for _, g := range cfg.Guards {
		guards[g] = true
	}
	return &Checker{cfg: cfg, guards: guards, format: newFormatter(cfg.Shfmt)}
}

// Checker

// Script runs the per-script rules on s.
func (c *Checker) Script(s *Script) []model.Finding {
	var out []model.Finding
	cs := comments(s.AST)
	for _, f := range s.Funcs {
		out = append(out, c.function(s, f, cs)...)
		out = append(out, c.shape(s, f, cs)...)
	}
	out = append(out, c.commentedCode(s, cs)...)
	out = append(out, c.stepdown(s)...)
	out = append(out, readability{rules: &c.cfg.Rules}.run(s, cs)...)
	if r := &c.cfg.Rules.MagicStrings; r.Applies(s.Rel) {
		out = append(out, magicStrings(s, r)...)
	}
	r := &c.cfg.Rules.Shfmt
	if r.Applies(s.Rel) {
		if n := c.format.changed(s); n > 0 {
			fd := s.finding(measured{rule: model.RuleShfmt, line: 1, value: n}, fmt.Sprintf("%d lines differ from shfmt %s", n, c.format.Flags))
			fd.Func = "" // the whole file
			// Span the whole file, so a --diff ratchet sees it when any line
			// changed: on line 1 alone it was dropped unless the shebang moved.
			fd.EndLine = bytes.Count(s.Src, []byte("\n")) + 1
			out = append(out, fd)
		}
	}
	return out
}

// limitCheck compares one measured value with its rule's limit.
type limitCheck struct {
	rule   *config.Rule
	name   string
	value  int
	limit  int    // values above it are findings; 0 or less turns it off
	format string // message, given the value and the limit
}

func (c *Checker) function(s *Script, f Func, cs []syntax.Comment) []model.Finding {
	rs := &c.cfg.Rules
	w := &cognitive{checker: c}
	w.list(f.Stmts, 0)
	checks := []limitCheck{
		{&rs.Gocognit, model.RuleCognitive, w.total, rs.Gocognit.MinComplexity, "cognitive complexity %d (> %d)"},
		{&rs.Nestif, model.RuleNesting, maxDepth(f.Stmts), rs.Nestif.MinComplexity - 1, "nesting depth %d (> %d)"},
	}
	checks = append(checks, c.sizeChecks(s, f, cs)...)
	var out []model.Finding
	for _, ch := range checks {
		if ch.limit > 0 && ch.value > ch.limit && ch.rule.Applies(s.Rel) {
			m := measured{rule: ch.name, line: f.Line, value: ch.value, limit: ch.limit}
			fd := s.finding(m, fmt.Sprintf(ch.format, ch.value, ch.limit))
			fd.Func, fd.EndLine = f.Name, f.End
			out = append(out, fd)
		}
	}
	return out
}

// sizeChecks measures length: statements outside functions for the top
// level; statements, then lines (as golangci-lint's funlen does), and
// comment lines for a function.
func (c *Checker) sizeChecks(s *Script, f Func, cs []syntax.Comment) []limitCheck {
	rs := &c.cfg.Rules
	stmts := c.countStmts(f.Stmts)
	if f.Name == topLevel {
		return []limitCheck{{&rs.TopLevel, model.RuleTopLevel, stmts, rs.TopLevel.Statements, "%d statements outside functions (> %d)"}}
	}
	checks := []limitCheck{
		{&rs.Funlen, model.RuleFunlen, stmts, rs.Funlen.Statements, "%d statements (> %d)"},
		{&rs.CommentDensity, model.RuleCommentDensity, commentLinesIn(cs, f.Line, f.End), rs.CommentDensity.MaxComments, "%d comment lines inside the body (> %d)"},
	}
	if stmts <= rs.Funlen.Statements {
		checks = append(checks, limitCheck{&rs.Funlen, model.RuleFunlen, codeLines(s.Src, f.Line, f.End), rs.Funlen.Lines, "%d lines (> %d)"})
	}
	return checks
}

// commentedCode reports comment blocks that are shell code, not prose.
func (c *Checker) commentedCode(s *Script, cs []syntax.Comment) []model.Finding {
	if !c.cfg.Rules.CommentedCode.Applies(s.Rel) {
		return nil
	}
	var out []model.Finding
	for _, b := range blocks(cs) {
		if isCode(b.text) {
			n := b.end - b.line + 1
			fd := s.finding(measured{rule: model.RuleCommentedCode, line: b.line, value: n}, fmt.Sprintf("%d lines of commented-out code", n))
			fd.EndLine = b.end
			out = append(out, fd)
		}
	}
	return out
}

// measured is a rule's value at a line, with the limit it is over (0 when
// the rule has none).
type measured struct {
	rule               string
	line, value, limit int
}

// finding reports m in the script, with message msg.
func (s *Script) finding(m measured, msg string) model.Finding {
	return model.Finding{
		Rule: m.rule, File: s.Rel, Package: s.Dir, Func: s.FuncAt(m.line),
		Line: m.line, Value: m.value, Limit: m.limit, Message: msg,
	}
}
