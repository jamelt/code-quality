package base

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"codequality/config"
	"codequality/model"
)

// MinStringLength is the shortest literal worth naming.
const MinStringLength = 2

// StringLiteral records a decoded value at its source line.
type StringLiteral struct {
	Text string `json:"text"`
	Line int    `json:"line"`
}

// RepeatedStrings groups literal occurrences within a single file.
func RepeatedStrings(literals []StringLiteral, r *config.Rule, advice string) []model.Finding {
	groups := map[string][]int{}
	for _, lit := range literals {
		if isMagicStringCandidate(lit.Text, r) {
			groups[lit.Text] = append(groups[lit.Text], lit.Line)
		}
	}

	minimum := max(2, r.MinOccurrences)
	var out []model.Finding
	for _, text := range slices.Sorted(maps.Keys(groups)) {
		lines := groups[text]
		if len(lines) >= minimum {
			out = append(out, RepeatedString(text, advice, model.Finding{
				Line: slices.Min(lines), EndLine: slices.Max(lines), Value: len(lines), Limit: minimum - 1,
			}))
		}
	}
	return out
}

// RepeatedString is the finding for a literal used fd.Value times.
func RepeatedString(text, advice string, fd model.Finding) model.Finding {
	fd.Rule = model.RuleMagicStrings
	fd.KeyDetail = "repeated:" + strconv.Quote(text)
	fd.Message = fmt.Sprintf("string %q occurs %d times; %s", text, fd.Value, advice)
	return fd
}

// StringAlternatives reports distinct literal choices in a single branch construct.
func StringAlternatives(literals []StringLiteral, r *config.Rule, advice string) (model.Finding, bool) {
	choices := map[string]bool{}
	var first, last int
	for _, lit := range literals {
		if isMagicStringCandidate(lit.Text, r) {
			choices[strconv.Quote(lit.Text)] = true
			if first == 0 || lit.Line < first {
				first = lit.Line
			}
			last = max(last, lit.Line)
		}
	}

	if len(choices) < 2 {
		return model.Finding{}, false
	}
	names := make([]string, 0, len(choices))
	for name := range choices {
		names = append(names, name)
	}
	slices.Sort(names)
	return model.Finding{
		Rule: model.RuleMagicStrings, Line: first, EndLine: last, Value: len(names), Limit: 1,
		KeyDetail: "choices:" + strings.Join(names, ", "),
		Message:   "literal branch values " + strings.Join(names, ", ") + "; " + advice,
	}, true
}

// isMagicStringCandidate filters empty, trivial and explicitly allowed values.
func isMagicStringCandidate(text string, r *config.Rule) bool {
	return utf8.RuneCountInString(strings.TrimSpace(text)) >= MinStringLength && !slices.Contains(r.Allow, text)
}
