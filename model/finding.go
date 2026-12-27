// Package model holds the types every part of the checker shares.
package model

import "fmt"

// Finding is one place where code breaks a rule.
type Finding struct {
	Rule    string `json:"rule"`
	File    string `json:"file"`    // slash path relative to the root
	Package string `json:"package"` // directory of File
	Func    string `json:"func,omitempty"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine,omitempty"`
	Value   int    `json:"value"`
	Limit   int    `json:"limit"`
	Message string `json:"message"`
	// KeyDetail distinguishes different operations flagged by the same rule.
	KeyDetail string `json:"-"`
	// ReportOnly marks a finding that never fails a run although its rule
	// can: a test file's, when the rule's tests are report-only.
	ReportOnly bool `json:"reportOnly,omitempty"`
}

// Finding

// Pos is file:line.
func (f Finding) Pos() string {
	return fmt.Sprintf("%s:%d", f.File, f.Line)
}

// Key identifies the finding without line numbers, so it survives edits
// elsewhere in the file. Several findings can share a key (two deep ifs in
// one function); the ratchet compares them as a group.
func (f Finding) Key() string {
	key := f.Rule + "|" + f.File + "|" + f.Func
	if f.KeyDetail != "" {
		key += "|" + f.KeyDetail
	}
	return key
}

// Excess is how far the value is over the limit, at least 1.
func (f Finding) Excess() int {
	if d := f.Value - f.Limit; d > 0 {
		return d
	}
	return 1
}

// Span returns the first and last line the finding covers.
func (f Finding) Span() (int, int) {
	if f.EndLine < f.Line {
		return f.Line, f.Line
	}
	return f.Line, f.EndLine
}

// MarkReportOnly sets ReportOnly on the findings advisory accepts.
func MarkReportOnly(fs []Finding, advisory func(Finding) bool) {
	for i := range fs {
		if advisory(fs[i]) {
			fs[i].ReportOnly = true
		}
	}
}
