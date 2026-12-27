// Package score turns findings into one comparable number: estimated fix
// time (debt), its density per 1,000 lines, and an A–E grade. It is a trend
// and ranking aid in the style of SonarQube's technical-debt model, not a
// measure of readability on its own.
package score

import (
	"codequality/config"
	"codequality/model"
)

// Rules looks up a rule's settings by name; *config.Rules is one, and a
// language with its own rule block supplies another.
type Rules interface {
	Get(name string) *config.Rule
}

// gradeNames label the density bands in order; the last has no upper bound.
var gradeNames = []string{"A", "B", "C", "D", "E"}

// Scale prices findings with a language's rules and grades them; Grades
// are the upper density bounds of A–D.
type Scale struct {
	Rules  Rules
	Grades []float64
}

// Scale

// Fill sets a run's score, per-package scores (lines per package in
// dirLines) and the debt its new or worse findings add.
func (s Scale) Fill(res *model.Result, dirLines map[string]int) {
	res.Score = s.Of(res.Findings, res.Lines)
	res.PackageScores = s.Packages(res.Findings, dirLines)
	res.NewDebt = s.Of(res.New, res.Lines).DebtMinutes
}

// Packages scores each package's findings over that package's lines.
func (s Scale) Packages(fs []model.Finding, lines map[string]int) map[string]model.Score {
	debt := map[string]float64{}
	for _, f := range fs {
		debt[f.Package] += Cost(f, s.Rules)
	}
	out := make(map[string]model.Score, len(lines))
	for pkg, n := range lines {
		out[pkg] = newScore(debt[pkg], n, s.Grades)
	}
	return out
}

// Of scores findings over lines.
func (s Scale) Of(fs []model.Finding, lines int) model.Score {
	debt := 0.0
	for _, f := range fs {
		debt += Cost(f, s.Rules)
	}
	return newScore(debt, lines, s.Grades)
}

// Cost is the estimated minutes to fix one finding; report-only rules cost
// nothing, so heuristics do not move the score until they are promoted.
func Cost(f model.Finding, rules Rules) float64 {
	r := rules.Get(f.Rule)
	if r == nil || r.ReportOnly || f.ReportOnly {
		return 0
	}
	return r.Minutes + r.PerUnit*float64(units(f))
}

// units is how far a finding is over its limit; for counted findings
// (Limit 0, such as clone or dead-code lines) every unit after the first.
func units(f model.Finding) int {
	if f.Limit > 0 {
		return max(0, f.Value-f.Limit)
	}
	return max(0, f.Value-1)
}

// Total is one score over several runs' scores (check's checkers): their
// debt and lines summed, graded on grades.
func Total(grades []float64, scores ...model.Score) model.Score {
	debt, lines := 0.0, 0
	for _, sc := range scores {
		debt += sc.DebtMinutes
		lines += sc.Lines
	}
	return newScore(debt, lines, grades)
}

func newScore(debt float64, lines int, grades []float64) model.Score {
	s := model.Score{DebtMinutes: debt, Lines: lines}
	if lines > 0 {
		s.Density = debt * 1000 / float64(lines)
	}
	s.Grade = grade(s.Density, grades)
	return s
}

func grade(density float64, bounds []float64) string {
	for i, b := range bounds {
		if density <= b && i < len(gradeNames)-1 {
			return gradeNames[i]
		}
	}
	return gradeNames[min(len(bounds), len(gradeNames)-1)]
}
