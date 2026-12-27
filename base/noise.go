package base

import (
	"regexp"
	"strings"
)

// Clean Code's noise comments that no other rule finds: banners, comments
// on closing braces, and change logs. A short title such as "// Service"
// above a type's methods is a sanctioned banner and stays.
var (
	bannerRun   = regexp.MustCompile(`-{4,}|={4,}|\*{4,}|#{4,}|/{4,}|~{4,}|\+{4,}|_{4,}`)
	closingWord = regexp.MustCompile(`(?i)^end\s*(of\b|if\b|for\b|while\b|loop\b|switch\b|case\b|try\b|func|def\b|class\b|block\b)`)
	journal     = regexp.MustCompile(`(?i)^(@author\b|author\s*:|(created|modified|changed|updated|edited|written|added|fixed|removed)\s+by\b|\d{4}-\d{2}-\d{2}\b)`)
	closers     = ToSet("} }) }); ); fi done esac end")
	// directive comments talk to tools (formatters, linters, compilers).
	directive = regexp.MustCompile(`^\s*(fmt:|noqa|type:|pragma|pylint:|ruff:|mypy:|isort:|eslint|nolint|go:|shellcheck|prettier-|istanbul|c8 |v8 |@ts-|jscpd:)`)
)

// NoiseComment says why a comment is noise, or "": text is the comment
// without its marker, code what precedes it on its line.
func NoiseComment(text, code string) string {
	text = strings.TrimSpace(text)
	switch {
	case text == "" || directive.MatchString(text):
		return ""
	case bannerRun.MatchString(text):
		return "a banner comment; let the code's structure show where things are"
	case closers[strings.TrimSpace(code)] || (closingWord.MatchString(text) && len(strings.Fields(text)) <= 4):
		return "a comment marking the end of a block; keep blocks short enough not to need one"
	case journal.MatchString(text):
		return "a change-log or author comment; version control records who changed what and when"
	}
	return ""
}
