package shell

import (
	"mvdan.cc/sh/v3/syntax"

	"codequality/base"

	"codequality/model"
)

// stepdown reports functions defined above the first function (or bats
// test) that calls them. Bash runs a function only once it is defined, so
// one the script's top level calls stays above that call.
func (c *Checker) stepdown(s *Script) []model.Finding {
	if !c.cfg.Rules.Stepdown.Applies(s.Rel) {
		return nil
	}
	var out []model.Finding
	for _, m := range base.Stepdown(scriptUnits(s.AST)) {
		fd := s.finding(measured{rule: model.RuleStepdown, line: m.Callee.Line, value: 1}, base.StepdownMessage(m))
		fd.Func, fd.EndLine = m.Callee.Name, m.Callee.End
		out = append(out, fd)
	}
	return out
}

// scriptUnits are the script's top-level functions and bats tests with the
// functions each one runs, and the lines where the top level runs them.
func scriptUnits(file *syntax.File) []base.Unit {
	names := map[string]bool{}
	for _, st := range file.Stmts {
		if fd, ok := st.Cmd.(*syntax.FuncDecl); ok && fd.Name != nil {
			names[fd.Name.Value] = true
		}
	}
	var units []base.Unit
	uses := map[string][]int{}
	for _, st := range file.Stmts {
		line, end := int(st.Pos().Line()), int(st.End().Line())
		switch x := st.Cmd.(type) {
		case *syntax.FuncDecl:
			if x.Name != nil {
				units = append(units, base.Unit{Name: x.Name.Value, Line: line, End: end, Calls: commands(bodyStmts(x.Body), names)})
			}
		case *syntax.TestDecl:
			name := "@test " + x.Description.Lit()
			units = append(units, base.Unit{Name: name, Line: line, End: end, Calls: commands([]*syntax.Stmt{x.Body}, names)})
		default:
			for _, n := range commands([]*syntax.Stmt{st}, names) {
				uses[n] = append(uses[n], line)
			}
		}
	}
	for i := range units {
		units[i].Uses = uses[units[i].Name]
	}
	return units
}

// commands lists the functions from names that stmts run, leaving out the
// functions declared inside them.
func commands(stmts []*syntax.Stmt, names map[string]bool) []string {
	var out []string
	within(stmts, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok && len(call.Args) > 0 && names[call.Args[0].Lit()] {
			out = append(out, call.Args[0].Lit())
		}
		return true
	})
	return out
}
