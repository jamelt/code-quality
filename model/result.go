package model

import (
	"fmt"
	"time"
)

// Score is the estimated fix time (debt) of some findings over some lines.
type Score struct {
	DebtMinutes float64 `json:"debtMinutes"`
	Lines       int     `json:"lines"`
	Density     float64 `json:"density"` // debt minutes per 1,000 lines
	Grade       string  `json:"grade"`
}

// Result is one check run, whatever the language: everything a report needs.
type Result struct {
	Root     string
	Files    int
	Lines    int
	Findings []Finding // all findings in scope
	New      []Finding // ratchet modes: findings that are new or worse
	Ratchet  string    // "" for a full report, else what was compared
	Elapsed  time.Duration
	// Rules are the rules this run applies, in report order.
	Rules []RuleInfo
	// ReportOnly names the rules whose findings never fail a run.
	ReportOnly map[string]bool
	// Score is the debt of all findings; PackageScores per package (every
	// package in scope, clean ones too); NewDebt the debt the ratchet's new
	// or worse findings add.
	Score         Score
	PackageScores map[string]Score
	NewDebt       float64
	// Notes are remarks for the reader, such as what the slow path did.
	Notes []string
}

// Result

// Failing is what fails the run: in ratchet mode the new or worse findings,
// otherwise all findings, leaving out report-only rules and findings either
// way.
func (r *Result) Failing() []Finding {
	src := r.Findings
	if r.Ratchet != "" {
		src = r.New
	}
	var out []Finding
	for _, f := range src {
		if !r.ReportOnly[f.Rule] && !f.ReportOnly {
			out = append(out, f)
		}
	}
	return out
}

// Counted reports whether the named rule counts occurrences.
func (r *Result) Counted(rule string) bool {
	for _, ri := range r.Rules {
		if ri.Name == rule {
			return ri.Counted
		}
	}
	return false
}

// UnparsedBaseNote tells the reader that the base version of a changed file
// does not parse, so the ratchet counts all of the file's findings as new.
func UnparsedBaseNote(rel string, err error) string {
	return fmt.Sprintf("%s: the base version does not parse, so all its findings count as new (%v)", rel, err)
}
