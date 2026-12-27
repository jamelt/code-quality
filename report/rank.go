// Package report ranks findings and renders them as text, Markdown or JSON.
package report

import (
	"sort"

	"codequality/model"
)

// PackageRow is one package's share of the findings.
type PackageRow struct {
	Package   string         `json:"package"`
	Debt      float64        `json:"debtMinutes"`
	Density   float64        `json:"density"`
	Grade     string         `json:"grade"`
	Functions int            `json:"functions"` // distinct non-test functions with findings
	Findings  int            `json:"findings"`
	ByRule    map[string]int `json:"byRule"`
}

// Table is one ranking of findings for a rule.
type Table struct {
	Title      string
	Rule       string
	ReportOnly bool
	Rows       []model.Finding
}

// Packages ranks packages by debt when scores are given, else by distinct
// offending functions, then findings. Findings of notRanking rules (report-
// only and counted ones) are counted but add no functions: one old test file
// can hold hundreds of plain assertions.
func Packages(fs []model.Finding, notRanking map[string]bool, scores map[string]model.Score) []PackageRow {
	rows := map[string]*PackageRow{}
	funcs := map[string]bool{}
	for _, f := range fs {
		r := rows[f.Package]
		if r == nil {
			r = newRow(f.Package, scores)
			rows[f.Package] = r
		}
		r.Findings++
		r.ByRule[f.Rule]++
		if fn := f.File + "|" + f.Func; f.Func != "" && !notRanking[f.Rule] && !funcs[fn] {
			funcs[fn] = true
			r.Functions++
		}
	}
	out := make([]PackageRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return rowBefore(out[i], out[j]) })
	return out
}

func newRow(pkg string, scores map[string]model.Score) *PackageRow {
	s := scores[pkg]
	return &PackageRow{Package: pkg, Debt: s.DebtMinutes, Density: s.Density, Grade: s.Grade, ByRule: map[string]int{}}
}

func rowBefore(a, b PackageRow) bool {
	switch {
	case a.Debt != b.Debt:
		return a.Debt > b.Debt
	case a.Functions != b.Functions:
		return a.Functions > b.Functions
	case a.Findings != b.Findings:
		return a.Findings > b.Findings
	}
	return a.Package < b.Package
}

// Tables are the per-rule rankings, worst first, in rule order; rules with
// no findings are left out.
func Tables(fs []model.Finding, rules []model.RuleInfo, reportOnly map[string]bool) []Table {
	byRule := map[string][]model.Finding{}
	for _, f := range fs {
		byRule[f.Rule] = append(byRule[f.Rule], f)
	}
	var out []Table
	for _, r := range rules {
		if rows := byRule[r.Name]; len(rows) > 0 {
			out = append(out, Table{Title: r.Title, Rule: r.Name, ReportOnly: reportOnly[r.Name], Rows: worstFirst(rows)})
		}
	}
	return out
}

// worstFirst sorts by how far over the limit, then by position.
func worstFirst(fs []model.Finding) []model.Finding {
	out := append([]model.Finding(nil), fs...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Excess() != out[j].Excess() {
			return out[i].Excess() > out[j].Excess()
		}
		return out[i].Pos() < out[j].Pos()
	})
	return out
}

// Counts is the number of findings per rule.
func Counts(fs []model.Finding) map[string]int {
	out := map[string]int{}
	for _, f := range fs {
		out[f.Rule]++
	}
	return out
}
