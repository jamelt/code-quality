package shell

import (
	"strings"

	"codequality/base"

	"mvdan.cc/sh/v3/syntax"

	"codequality/config"
	"codequality/model"
)

// The Clean Code readability rules bash has too: magic numbers in
// comparisons (as ruff's PLR2004), long and negated conditions, noise
// comments and file size. Bash has no exceptions to swallow and no types.

// numericTests are the [[ ]], [ ] and test operators that compare numbers.
var numericTests = map[syntax.BinTestOperator]bool{
	syntax.TsEql: true, syntax.TsNeq: true, syntax.TsLss: true,
	syntax.TsLeq: true, syntax.TsGtr: true, syntax.TsGeq: true,
}

// numericFlags are the same operators as test and [ arguments.
var numericFlags = map[string]bool{"-eq": true, "-ne": true, "-lt": true, "-le": true, "-gt": true, "-ge": true}

// comparisons are the (( )) operators that compare.
var comparisons = map[syntax.BinAritOperator]bool{
	syntax.Eql: true, syntax.Neq: true, syntax.Lss: true, syntax.Leq: true, syntax.Gtr: true, syntax.Geq: true,
}

// readability runs the readability rules with the shell rule settings.
type readability struct {
	rules *config.ShellRules
}

// run runs the readability rules on one script.
func (r readability) run(s *Script, cs []syntax.Comment) []model.Finding {
	rs := r.rules
	var out []model.Finding
	if rs.Mnd.Applies(s.Rel) {
		out = append(out, magicNumbers(s)...)
	}
	if rs.Condition.Applies(s.Rel) {
		out = append(out, r.longConditions(s)...)
	}
	if rs.Negation.Applies(s.Rel) {
		out = append(out, negatedElses(s)...)
	}
	if rs.NoiseComment.Applies(s.Rel) {
		out = append(out, noiseComments(s, cs)...)
	}
	if rs.FileSize.Applies(s.Rel) {
		out = append(out, r.fileSize(s, cs)...)
	}
	return out
}

// magicNumbers reports numbers other than 0 and 1 compared in [[ ]], [ ],
// test and (( )).
func magicNumbers(s *Script) []model.Finding {
	var out []model.Finding
	note := func(words ...syntax.Node) {
		for _, w := range words {
			if num := magicLiteral(w); num != "" {
				out = append(out, s.finding(measured{rule: model.RuleMnd, line: int(w.Pos().Line()), value: 1},
					base.MagicNumberMessage(num, "comparison")))
			}
		}
	}
	syntax.Walk(s.AST, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.BinaryTest:
			if numericTests[x.Op] {
				note(x.X, x.Y)
			}
		case *syntax.BinaryArithm:
			if comparisons[x.Op] {
				note(x.X, x.Y)
			}
		case *syntax.CallExpr:
			note(testOperands(x.Args)...)
		}
		return true
	})
	return out
}

// testOperands are the operands of the numeric comparisons in a test or [
// command.
func testOperands(args []*syntax.Word) []syntax.Node {
	if len(args) < 4 || (args[0].Lit() != "[" && args[0].Lit() != "test") {
		return nil
	}
	var out []syntax.Node
	for i := 1; i+2 < len(args); i++ {
		if numericFlags[args[i+1].Lit()] {
			out = append(out, args[i], args[i+2])
		}
	}
	return out
}

// magicLiteral is the number a word or arithmetic operand spells, unless it
// is 0 or 1, or "".
func magicLiteral(n syntax.Node) string {
	w, ok := n.(*syntax.Word)
	if !ok {
		return ""
	}
	lit := unquoted(w)
	if lit == "" || lit == "0" || lit == "1" || strings.Trim(lit, "0123456789") != "" {
		return ""
	}
	return lit
}

// longConditions reports if, elif and while conditions with more than the
// rule's && and || operators.
func (r readability) longConditions(s *Script) []model.Finding {
	limit := r.rules.Condition.MaxOperators
	var out []model.Finding
	check := func(cond []*syntax.Stmt) {
		if ops := boolOperators(cond); len(cond) > 0 && ops > limit {
			out = append(out, s.finding(measured{rule: model.RuleCondition, line: int(cond[0].Pos().Line()), value: ops, limit: limit},
				base.ConditionMessage(ops, limit)))
		}
	}
	syntax.Walk(s.AST, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.IfClause:
			check(x.Cond)
		case *syntax.WhileClause:
			check(x.Cond)
		}
		return true
	})
	return out
}

// boolOperators counts the && and || in a condition, between commands and
// inside [[ ]].
func boolOperators(cond []*syntax.Stmt) int {
	n := 0
	within(cond, func(x syntax.Node) bool {
		switch b := x.(type) {
		case *syntax.BinaryCmd:
			if b.Op == syntax.AndStmt || b.Op == syntax.OrStmt {
				n++
			}
		case *syntax.BinaryTest:
			if b.Op == syntax.AndTest || b.Op == syntax.OrTest {
				n++
			}
		}
		return true
	})
	return n
}

// negatedElses reports if ! cmd and if [[ ! x ]] with a plain else.
func negatedElses(s *Script) []model.Finding {
	var out []model.Finding
	syntax.Walk(s.AST, func(n syntax.Node) bool {
		ic, ok := n.(*syntax.IfClause)
		if ok && ic.Else != nil && len(ic.Else.Cond) == 0 && negatedCond(ic.Cond) {
			out = append(out, s.finding(measured{rule: model.RuleNegation, line: int(ic.Pos().Line()), value: 1},
				base.NegatedElseMessage))
		}
		return true
	})
	return out
}

func negatedCond(cond []*syntax.Stmt) bool {
	if len(cond) != 1 {
		return false
	}
	if cond[0].Negated {
		return true
	}
	tc, ok := cond[0].Cmd.(*syntax.TestClause)
	if !ok {
		return false
	}
	u, ok := tc.X.(*syntax.UnaryTest)
	return ok && u.Op == syntax.TsNot
}

// noiseComments reports banners, end-of-block and change-log comments.
func noiseComments(s *Script, cs []syntax.Comment) []model.Finding {
	lines := strings.Split(string(s.Src), "\n")
	var out []model.Finding
	for _, c := range cs {
		line, col := int(c.Hash.Line()), int(c.Hash.Col())
		code := ""
		if line <= len(lines) && col-1 <= len(lines[line-1]) {
			code = lines[line-1][:col-1]
		}
		if why := base.NoiseComment(c.Text, code); why != "" {
			out = append(out, s.finding(measured{rule: model.RuleNoiseComment, line: line, value: 1}, why))
		}
	}
	return out
}

// fileSize reports scripts with more lines of code than the rule allows.
func (r readability) fileSize(s *Script, cs []syntax.Comment) []model.Finding {
	limit := r.rules.FileSize.Lines
	n := s.Lines - commentOnlyLines(s, cs)
	if n <= limit {
		return nil
	}
	fd := s.finding(measured{rule: model.RuleFileSize, line: 1, value: n, limit: limit}, base.FileSizeMessage(n, limit))
	fd.Func = "" // the whole file
	return []model.Finding{fd}
}

// commentOnlyLines counts the lines that hold nothing but a comment.
func commentOnlyLines(s *Script, cs []syntax.Comment) int {
	lines := strings.Split(string(s.Src), "\n")
	n := 0
	for _, c := range cs {
		line, col := int(c.Hash.Line()), int(c.Hash.Col())
		if line <= len(lines) && col-1 <= len(lines[line-1]) && strings.TrimSpace(lines[line-1][:col-1]) == "" {
			n++
		}
	}
	return n
}
