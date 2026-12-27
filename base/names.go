package base

import (
	"strings"
	"unicode"
)

// fillerWords carry no information in a doc comment's first sentence.
var fillerWords = ToSet(`a an the this that it its is are be will which of for to by from with and or in on as
returns return gets get sets set creates create new makes make constructs builds build initializes initialises
function func method type struct interface value object instance given specified provided represents defines
holds contains implements wrapper helper`)

// Restates reports whether a one-sentence doc says nothing beyond the name.
func Restates(name, doc string) bool {
	doc = strings.TrimSpace(doc)
	if doc == "" || strings.Count(strings.TrimSuffix(doc, "."), ". ") > 0 || strings.Contains(doc, "\n\n") {
		return false
	}
	nameWords := ToSet(strings.Join(SplitName(name), " "))
	for _, w := range strings.FieldsFunc(strings.ToLower(doc), NotLetter) {
		w = strings.TrimSuffix(w, "s")
		if !fillerWords[w] && !fillerWords[w+"s"] && !nameWords[w] && w != strings.ToLower(lastPart(name)) {
			return false
		}
	}
	return true
}

// SplitName breaks "(*fooServer).GetHTTPName" into foo, server, get, http, name.
func SplitName(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.TrimSuffix(strings.ToLower(string(cur)), "s"))
		}
		cur = nil
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			continue
		case wordStart(runes, i):
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// wordStart reports whether the capital at i starts a word: after a lower
// case letter (getName), or before one at the end of an acronym (HTTPName).
func wordStart(runes []rune, i int) bool {
	if i == 0 || !unicode.IsUpper(runes[i]) {
		return false
	}
	return unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))
}

func lastPart(name string) string {
	return name[strings.LastIndex(name, ".")+1:]
}

// NotLetter reports whether r separates words.
func NotLetter(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// ToSet is the set of the space-separated words.
func ToSet(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}
