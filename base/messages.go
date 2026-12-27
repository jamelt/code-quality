package base

import (
	"fmt"
	"strings"
)

// negativeWords make a name negative: negating it reads as a double
// negative (!notFound, !noCache, !disabled).
var negativeWords = ToSet("not no non never disabled without")

// ConditionMessage is the condition rule's message in every language.
func ConditionMessage(ops, limit int) string {
	return fmt.Sprintf("%d boolean operators in one condition (> %d); extract it into a well-named function or variable", ops, limit)
}

// NegatedElseMessage is the negation rule's message for a negated condition
// with an else, in every language.
const NegatedElseMessage = "a negated condition with an else; swap the branches and drop the negation"

// DoubleNegativeMessage is the negation rule's message for a negated
// negative name, in every language.
func DoubleNegativeMessage(name string) string {
	return fmt.Sprintf("negating %s is a double negative; give it a positive name", name)
}

// NegativeName reports whether a name says not, no, never, disabled ...
func NegativeName(name string) bool {
	for _, w := range SplitName(name) {
		if negativeWords[w] {
			return true
		}
	}
	return false
}

// FileSizeMessage is the filesize rule's message in every language.
func FileSizeMessage(lines, limit int) string {
	return fmt.Sprintf("%d lines of code (> %d); split the file by responsibility", lines, limit)
}

// TypeSizeMessage is the typesize rule's message in every language.
func TypeSizeMessage(methods, limit int) string {
	return fmt.Sprintf("%d methods (> %d); a type this large has more than one responsibility: split it", methods, limit)
}

// MagicNumberMessage is the mnd rule's message in every language: the
// number and where it is (an argument, a comparison ...).
func MagicNumberMessage(num, where string) string {
	return fmt.Sprintf("magic number %s in %s %s; name it with a constant", num, article(where), where)
}

func article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

const (
	// MinForwarders is the fewest forwarding methods that make a layer.
	MinForwarders = 3
	// ForwardShare is the share of a type's methods that must forward.
	ForwardShare = 0.75
)
