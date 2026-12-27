package shell

import (
	"bytes"

	"mvdan.cc/sh/v3/syntax"
)

// countStmts counts statements: every command, with groups and && / ||
// chains counted by their parts, and the guard side of cmd || exit left out.
func (c *Checker) countStmts(list []*syntax.Stmt) int {
	total := 0
	for _, st := range list {
		if bc, ok := st.Cmd.(*syntax.BinaryCmd); ok && c.isGuard(bc) {
			total += c.countStmts([]*syntax.Stmt{bc.X})
			continue
		}
		if !transparent(st.Cmd) {
			total++
		}
		lists, _ := inner(st.Cmd)
		for _, l := range lists {
			total += c.countStmts(l)
		}
	}
	return total
}

// transparent commands only group other statements: their parts count,
// not the group.
func transparent(cmd syntax.Command) bool {
	switch cmd.(type) {
	case *syntax.Block, *syntax.Subshell, *syntax.TimeClause, *syntax.BinaryCmd:
		return true
	}
	return false
}

// inner returns the statement lists directly inside cmd and whether cmd is
// a control structure (if, loop, case) that nests them. Conditions are left
// out, as funlen leaves out Go's if conditions; nested function
// declarations are measured on their own.
func inner(cmd syntax.Command) ([][]*syntax.Stmt, bool) {
	switch c := cmd.(type) {
	case *syntax.IfClause:
		var lists [][]*syntax.Stmt
		for b := c; b != nil; b = b.Else {
			lists = append(lists, b.Then)
		}
		return lists, true
	case *syntax.WhileClause:
		return [][]*syntax.Stmt{c.Do}, true
	case *syntax.ForClause:
		return [][]*syntax.Stmt{c.Do}, true
	case *syntax.CaseClause:
		lists := make([][]*syntax.Stmt, 0, len(c.Items))
		for _, it := range c.Items {
			lists = append(lists, it.Stmts)
		}
		return lists, true
	case *syntax.Block:
		return [][]*syntax.Stmt{c.Stmts}, false
	case *syntax.Subshell:
		return [][]*syntax.Stmt{c.Stmts}, false
	case *syntax.TimeClause:
		return [][]*syntax.Stmt{{c.Stmt}}, false
	case *syntax.BinaryCmd:
		return [][]*syntax.Stmt{{c.X}, {c.Y}}, false
	}
	return nil, false
}

// maxDepth is the deepest nesting of control structures in list.
func maxDepth(list []*syntax.Stmt) int {
	deepest := 0
	for _, st := range list {
		lists, control := inner(st.Cmd)
		for _, l := range lists {
			d := maxDepth(l)
			if control {
				d++
			}
			deepest = max(deepest, d)
		}
	}
	return deepest
}

// codeLines counts the non-blank, non-comment lines between a function's
// first and last line.
func codeLines(src []byte, first, last int) int {
	n, line := 0, 0
	for text := range bytes.Lines(src) {
		line++
		if line <= first || line >= last {
			continue
		}
		t := bytes.TrimSpace(text)
		if len(t) > 0 && t[0] != '#' {
			n++
		}
	}
	return n
}

// isGuard reports whether bc is cmd || guard: the shell's early return.
func (c *Checker) isGuard(bc *syntax.BinaryCmd) bool {
	return bc.Op == syntax.OrStmt && c.guards.ends(bc.Y)
}

// guardSet holds the commands that end an error guard: exit, return and
// the configured die-style helpers.
type guardSet map[string]bool

// ends reports whether st ends in a guard command, alone or as the last
// command of a { ...; } block.
func (g guardSet) ends(st *syntax.Stmt) bool {
	if b, ok := st.Cmd.(*syntax.Block); ok && len(b.Stmts) > 0 {
		st = b.Stmts[len(b.Stmts)-1]
	}
	call, ok := st.Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	return g[call.Args[0].Lit()]
}
