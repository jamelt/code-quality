package shell

import (
	"strings"
	"unicode"

	"codequality/base"

	"mvdan.cc/sh/v3/syntax"

	"codequality/config"
	"codequality/model"
)

func magicStrings(s *Script, r *config.Rule) []model.Finding {
	var literals []base.StringLiteral
	var out []model.Finding
	syntax.Walk(s.AST, func(n syntax.Node) bool {
		if d, ok := n.(*syntax.DeclClause); ok && d.Variant.Value == "readonly" {
			return false
		}
		literals = appendStringWords(literals, stringWords(n)...)
		if clause, ok := n.(*syntax.CaseClause); ok {
			choices := caseStrings(clause)
			literals = append(literals, choices...)
			if fd, ok := base.StringAlternatives(choices, r, "consider named readonly variables"); ok {
				fd.Func = s.FuncAt(fd.Line)
				out = append(out, fd)
			}
		}
		return true
	})

	out = append(out, base.RepeatedStrings(literals, r, "use a named readonly variable")...)
	for i := range out {
		out[i].File, out[i].Package = s.Rel, s.Dir
	}
	return out
}

func stringWords(n syntax.Node) []*syntax.Word {
	switch n := n.(type) {
	case *syntax.Assign:
		return []*syntax.Word{n.Value}
	case *syntax.CallExpr:
		if len(n.Args) > 1 && n.Args[0].Lit() != "readonly" {
			return n.Args[1:]
		}
	case *syntax.BinaryTest:
		return comparisonWords(n)
	}
	return nil
}

func comparisonWords(test *syntax.BinaryTest) []*syntax.Word {
	switch test.Op {
	case syntax.TsMatch, syntax.TsMatchShort, syntax.TsNoMatch:
		left, _ := test.X.(*syntax.Word)
		right, _ := test.Y.(*syntax.Word)
		return []*syntax.Word{left, right}
	}
	return nil
}

func caseStrings(clause *syntax.CaseClause) []base.StringLiteral {
	var choices []base.StringLiteral
	for _, item := range clause.Items {
		choices = appendStringWords(choices, item.Patterns...)
	}
	return choices
}

func appendStringWords(dst []base.StringLiteral, words ...*syntax.Word) []base.StringLiteral {
	for _, word := range words {
		if text := staticString(word); text != "" {
			dst = append(dst, base.StringLiteral{Text: text, Line: int(word.Pos().Line())})
		}
	}
	return dst
}

func staticString(word *syntax.Word) string {
	if word == nil {
		return ""
	}
	for _, part := range word.Parts {
		switch part := part.(type) {
		case *syntax.Lit:
			if strings.ContainsAny(part.Value, "\\*?[]{}~") {
				return ""
			}
		case *syntax.SglQuoted:
			if part.Dollar {
				return ""
			}
		case *syntax.DblQuoted:
			if part.Dollar {
				return ""
			}
		}
	}
	text := unquoted(word)
	if strings.HasPrefix(text, "-") || !strings.ContainsFunc(text, unicode.IsLetter) {
		return ""
	}
	return text
}
