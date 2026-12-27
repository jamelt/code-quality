package shell

import (
	"fmt"
	"strconv"
	"strings"

	"codequality/base"

	"mvdan.cc/sh/v3/syntax"

	"codequality/model"
)

// The Go rules about a function's shape that bash has too: else after exit,
// too many positional parameters, flag parameters and doc comments that
// restate the name.

// shape runs the shape rules on one function.
func (c *Checker) shape(s *Script, f Func, cs []syntax.Comment) []model.Finding {
	out := c.earlyReturns(s, f)
	if f.Name == topLevel {
		return out // the script's own arguments: option parsing, not a signature
	}
	out = append(out, c.positional(s, f)...)
	out = append(out, c.flagParams(s, f)...)
	return append(out, c.restatedDoc(s, f, cs)...)
}

// earlyReturns reports an else or elif after a branch that leaves (exit,
// return, continue or break): drop the else and unindent its body, as Go's
// earlyreturn and ruff's RET505-508 ask. Guard helpers such as die or fail
// are left out: some scripts' fail records a failure and carries on.
func (c *Checker) earlyReturns(s *Script, f Func) []model.Finding {
	if !c.cfg.Rules.EarlyReturn.Applies(s.Rel) {
		return nil
	}
	var out []model.Finding
	within(f.Stmts, func(n syntax.Node) bool {
		ic, ok := n.(*syntax.IfClause)
		if !ok || ic.Else == nil || len(ic.Then) == 0 {
			return true
		}
		word := leaves(ic.Then[len(ic.Then)-1])
		if word == "" {
			return true
		}
		kw := "else"
		if len(ic.Else.Cond) > 0 {
			kw = "elif"
		}
		line := int(ic.Else.Position.Line())
		out = append(out, s.finding(measured{rule: model.RuleEarlyReturn, line: line, value: 1},
			fmt.Sprintf("%s after %s; drop the %s and unindent its body", kw, word, kw)))
		return true
	})
	return out
}

// within walks one function's statements, leaving out the functions
// declared inside it: they are checked on their own.
func within(stmts []*syntax.Stmt, visit func(syntax.Node) bool) {
	for _, st := range stmts {
		syntax.Walk(st, func(n syntax.Node) bool {
			if _, ok := n.(*syntax.FuncDecl); ok {
				return false
			}
			return visit(n)
		})
	}
}

// leavers are the builtins that always leave a branch.
var leavers = map[string]bool{"exit": true, "return": true, "continue": true, "break": true}

// leaves names the builtin that makes st leave the branch, or "".
func leaves(st *syntax.Stmt) string {
	if b, ok := st.Cmd.(*syntax.Block); ok && len(b.Stmts) > 0 {
		st = b.Stmts[len(b.Stmts)-1]
	}
	call, ok := st.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return ""
	}
	name := call.Args[0].Lit()
	if leavers[name] {
		return name
	}
	return ""
}

// positional reports a function that reads more positional parameters than
// a Go function may take: the caller has to know the order of all of them.
func (c *Checker) positional(s *Script, f Func) []model.Finding {
	r := &c.cfg.Rules.Signature
	if r.MaxParams <= 0 || !r.Applies(s.Rel) {
		return nil
	}
	most := 0
	within(f.Stmts, func(n syntax.Node) bool {
		if pe, ok := n.(*syntax.ParamExp); ok && pe.Param != nil {
			if i, err := strconv.Atoi(pe.Param.Value); err == nil {
				most = max(most, i)
			}
		}
		return true
	})
	if most <= r.MaxParams {
		return nil
	}
	m := measured{rule: model.RuleSignature, line: f.Line, value: most, limit: r.MaxParams}
	fd := s.finding(m, fmt.Sprintf("reads %d positional parameters (> %d); pass fewer, or split the function", most, r.MaxParams))
	fd.Func, fd.EndLine = f.Name, f.End
	return []model.Finding{fd}
}

// flagParams reports positional parameters, or locals copied from one,
// that the function compares with true or false or runs as a command
// (if "$dry_run"; then): a flag parameter, one function doing two jobs.
func (c *Checker) flagParams(s *Script, f Func) []model.Finding {
	if !c.cfg.Rules.FlagParam.Applies(s.Rel) {
		return nil
	}
	fl := flagSearch{params: paramCopies(f.Stmts), seen: map[string]bool{}}
	within(f.Stmts, fl.visit)
	out := make([]model.Finding, 0, len(fl.found))
	for _, u := range fl.found {
		out = append(out, s.finding(measured{rule: model.RuleFlagParam, line: u.line, value: 1},
			fmt.Sprintf("flag parameter %s selects behaviour; split the function or pass a named option", u.name)))
	}
	return out
}

// flagUse is the first test of one flag parameter.
type flagUse struct {
	name string
	line int
}

// flagSearch collects the flag parameters one function tests.
type flagSearch struct {
	params map[string]string // variable name -> the "$N" it holds
	seen   map[string]bool
	found  []flagUse
}

func (fl *flagSearch) visit(n syntax.Node) bool {
	switch x := n.(type) {
	case *syntax.BinaryTest:
		if x.Op == syntax.TsMatch || x.Op == syntax.TsMatchShort || x.Op == syntax.TsNoMatch {
			l, lok := x.X.(*syntax.Word)
			r, rok := x.Y.(*syntax.Word)
			if lok && rok {
				fl.compare(l, r)
			}
		}
	case *syntax.CallExpr:
		fl.testCommand(x.Args)
	case *syntax.IfClause:
		fl.runsFlag(x.Cond)
	case *syntax.WhileClause:
		fl.runsFlag(x.Cond)
	}
	return true
}

// testCommand looks at [ a = b ] and test a = b.
func (fl *flagSearch) testCommand(args []*syntax.Word) {
	if len(args) < 4 || (args[0].Lit() != "[" && args[0].Lit() != "test") {
		return
	}
	for i := 1; i+2 < len(args); i++ {
		switch args[i+1].Lit() {
		case "=", "==", "!=":
			fl.compare(args[i], args[i+2])
		}
	}
}

// runsFlag looks at if "$flag"; then, which runs true or false.
func (fl *flagSearch) runsFlag(cond []*syntax.Stmt) {
	if len(cond) != 1 {
		return
	}
	if call, ok := cond[0].Cmd.(*syntax.CallExpr); ok && len(call.Args) == 1 {
		fl.note(call.Args[0])
	}
}

func (fl *flagSearch) compare(a, b *syntax.Word) {
	if boolWord(b) {
		fl.note(a)
	} else if boolWord(a) {
		fl.note(b)
	}
}

func (fl *flagSearch) note(w *syntax.Word) {
	name := wordParam(w)
	label := ""
	switch {
	case name == "":
		return
	case isDigits(name):
		label = "$" + name
	case fl.params[name] != "":
		label = name + " (" + fl.params[name] + ")"
	default:
		return
	}
	if !fl.seen[label] {
		fl.seen[label] = true
		fl.found = append(fl.found, flagUse{name: label, line: int(w.Pos().Line())})
	}
}

func boolWord(w *syntax.Word) bool {
	lit := unquoted(w)
	return lit == "true" || lit == "false"
}

// unquoted is a word's literal text without quotes, or "" when it expands
// anything.
func unquoted(w *syntax.Word) string {
	var b strings.Builder
	for _, p := range w.Parts {
		switch x := p.(type) {
		case *syntax.Lit:
			b.WriteString(x.Value)
		case *syntax.SglQuoted:
			b.WriteString(x.Value)
		case *syntax.DblQuoted:
			if len(x.Parts) != 1 {
				return ""
			}
			lit, ok := x.Parts[0].(*syntax.Lit)
			if !ok {
				return ""
			}
			b.WriteString(lit.Value)
		default:
			return ""
		}
	}
	return b.String()
}

// wordParam names the one parameter a word expands, quoted or not, such as
// "2" for "${2:-false}", or "" when it is anything else.
func wordParam(w *syntax.Word) string {
	if w == nil || len(w.Parts) != 1 {
		return ""
	}
	part := w.Parts[0]
	if dq, ok := part.(*syntax.DblQuoted); ok {
		if len(dq.Parts) != 1 {
			return ""
		}
		part = dq.Parts[0]
	}
	if pe, ok := part.(*syntax.ParamExp); ok && pe.Param != nil {
		return pe.Param.Value
	}
	return ""
}

// paramCopies maps the variables a function assigns straight from a
// positional parameter (local dry_run=$2) to that parameter.
func paramCopies(stmts []*syntax.Stmt) map[string]string {
	out := map[string]string{}
	add := func(as *syntax.Assign) {
		if as.Name == nil || as.Value == nil {
			return
		}
		if p := wordParam(as.Value); isDigits(p) {
			out[as.Name.Value] = "$" + p
		}
	}
	within(stmts, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.DeclClause:
			for _, as := range x.Args {
				add(as)
			}
		case *syntax.CallExpr:
			for _, as := range x.Assigns {
				add(as)
			}
		}
		return true
	})
	return out
}

func isDigits(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil && s != "0"
}

// restatedDoc reports a comment directly above a function that only
// restates its name.
func (c *Checker) restatedDoc(s *Script, f Func, cs []syntax.Comment) []model.Finding {
	if !c.cfg.Rules.RestateDoc.Applies(s.Rel) {
		return nil
	}
	for _, b := range blocks(cs) {
		if b.end != f.Line-1 || !base.Restates(f.Name, strings.Join(b.text, "\n")) {
			continue
		}
		fd := s.finding(measured{rule: model.RuleRestateDoc, line: b.line, value: 1},
			fmt.Sprintf("the comment only restates %q; say why or what is not obvious, or delete it", f.Name))
		fd.Func = f.Name
		return []model.Finding{fd}
	}
	return nil
}
