package shell

import "mvdan.cc/sh/v3/syntax"

// cognitive scores statements by SonarSource's cognitive complexity, the
// measure gocognit uses for Go: +1 for each if, elif, else, loop and case;
// if, loops and case add their nesting level too; each run of like && or
// || operators adds 1. A guard (cmd || exit 1) adds nothing, because it is
// the shell's early return and counting it would punish error checks.
type cognitive struct {
	checker *Checker
	total   int
}

func (w *cognitive) list(list []*syntax.Stmt, nest int) {
	for _, st := range list {
		w.stmt(st, nest)
	}
}

func (w *cognitive) stmt(st *syntax.Stmt, nest int) {
	switch cmd := st.Cmd.(type) {
	case *syntax.IfClause:
		w.ifClause(cmd, nest)
	case *syntax.WhileClause:
		w.total += 1 + nest
		w.list(cmd.Cond, nest)
		w.list(cmd.Do, nest+1)
	case *syntax.ForClause:
		w.total += 1 + nest
		w.list(cmd.Do, nest+1)
	case *syntax.CaseClause:
		w.total += 1 + nest
		for _, it := range cmd.Items {
			w.list(it.Stmts, nest+1)
		}
	case *syntax.BinaryCmd:
		w.binary(cmd, nest)
	default:
		lists, _ := inner(st.Cmd)
		for _, l := range lists {
			w.list(l, nest)
		}
	}
}

func (w *cognitive) ifClause(c *syntax.IfClause, nest int) {
	w.total += 1 + nest
	w.list(c.Cond, nest)
	w.list(c.Then, nest+1)
	for b := c.Else; b != nil; b = b.Else {
		w.total++ // elif or else: a break in flow, but no deeper nesting
		w.list(b.Cond, nest)
		w.list(b.Then, nest+1)
	}
}

// binary scores a && / || chain once per change of operator; pipes are
// plain data flow and score nothing.
func (w *cognitive) binary(bc *syntax.BinaryCmd, nest int) {
	if bc.Op != syntax.AndStmt && bc.Op != syntax.OrStmt {
		w.stmt(bc.X, nest)
		w.stmt(bc.Y, nest)
		return
	}
	var ops []syntax.BinCmdOperator
	var leaves []*syntax.Stmt
	w.flatten(bc, &ops, &leaves)
	var prev syntax.BinCmdOperator
	for i, op := range ops {
		if op == syntax.OrStmt && w.checker.guards.ends(leaves[i+1]) {
			continue
		}
		if op != prev {
			w.total++
			prev = op
		}
	}
	w.list(leaves, nest)
}

// flatten lists a chain's operators and the statements between them.
func (w *cognitive) flatten(bc *syntax.BinaryCmd, ops *[]syntax.BinCmdOperator, leaves *[]*syntax.Stmt) {
	for _, side := range []*syntax.Stmt{bc.X, bc.Y} {
		if sub, ok := side.Cmd.(*syntax.BinaryCmd); ok && (sub.Op == syntax.AndStmt || sub.Op == syntax.OrStmt) {
			w.flatten(sub, ops, leaves)
		} else {
			*leaves = append(*leaves, side)
		}
		if side == bc.X {
			*ops = append(*ops, bc.Op)
		}
	}
}
