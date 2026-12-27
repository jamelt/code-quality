package web

import (
	"fmt"
	"regexp"
	"strings"

	"codequality/config"
	"codequality/model"
)

// minExemptReason is the shortest reason an exemption comment may give.
const minExemptReason = 12

// exemptComment reads an exemption comment's text: the rule's name, -file
// for a whole-file exemption, and the reason after the colon.
var exemptComment = regexp.MustCompile(`^\s*\*?\s*([a-z][a-z0-9-]*[/-][a-z][a-z0-9-]*)-exempt(-file)?\b(?:\s*:\s*(.*?))?\s*\**\s*$`)

// fileComments is a file with the comments the runner saw in it.
type fileComments struct {
	f  *File
	lf lintFile
}

// exemptions are one project rule's exemption comments in a file.
type exemptions struct {
	file  string         // the whole-file reason, "" when none
	lines map[int]string // the reason by line covered
	bad   []model.Finding
}

// exempt moves the file's findings of each project rule that an exemption
// comment covers to the rule's report-only :exempt rule, with the reason,
// and adds a finding for each exemption without a proper reason.
func (fc fileComments) exempt(rules *config.WebRules, fs []model.Finding) []model.Finding {
	for _, name := range rules.ProjectNames() {
		if !fc.f.checkedBy(rules.Get(name)) {
			continue
		}
		ex := fc.read(name)
		for i := range fs {
			if fs[i].Rule != name {
				continue
			}
			if reason := ex.reason(fs[i].Line); reason != "" {
				fs[i].Rule, fs[i].ReportOnly = name+config.ExemptSuffix, true
				fs[i].Message += " (exempt: " + reason + ")"
			}
		}
		fs = append(fs, ex.bad...)
	}
	return fs
}

// read finds the rule's exemption comments: `// <rule>-exempt: <reason>` at
// the end of a line or on the line before, and `/* <rule>-exempt-file:
// <reason> */` for the whole file. The rule's name is written with - or /
// between namespace and rule. One with a reason under minExemptReason
// characters exempts nothing and is a finding itself.
func (fc fileComments) read(name string) exemptions {
	ex := exemptions{lines: map[int]string{}}
	for _, c := range fc.lf.Comments {
		m := exemptComment.FindStringSubmatch(c.Text)
		if m == nil || !sameRule(m[1], name) {
			continue
		}
		reason, tag := strings.TrimSpace(m[3]), strings.ReplaceAll(name, "/", "-")+"-exempt"+m[2]
		switch {
		case len([]rune(reason)) < minExemptReason:
			ex.bad = append(ex.bad, fc.bad(name, c.Line, tag+": "+reason))
		case m[2] != "":
			ex.file = reason
		case strings.TrimSpace(c.Code) == "":
			ex.lines[c.Line], ex.lines[c.Line+1] = reason, reason
		default:
			ex.lines[c.Line] = reason
		}
	}
	return ex
}

// bad is the finding for an exemption comment ("<tag>: <reason>") whose
// reason is missing or too short.
func (fc fileComments) bad(name string, line int, written string) model.Finding {
	tag, reason, _ := strings.Cut(written, ": ")
	return model.Finding{
		Rule: name, File: fc.f.Rel, Package: fc.f.Dir, Line: line, Value: 1, KeyDetail: "bad-exemption",
		Message: fmt.Sprintf("bad exemption: %s needs a reason of at least %d characters (got %q); the code it covers is still reported",
			tag, minExemptReason, reason),
	}
}

func sameRule(tag, name string) bool {
	return tag == name || tag == strings.ReplaceAll(name, "/", "-")
}

func (ex exemptions) reason(line int) string {
	if ex.file != "" {
		return ex.file
	}
	return ex.lines[line]
}
