package report

import (
	"fmt"
	"sort"
	"strings"

	"codequality/model"
)

// View is a result shaped for reading: headline, package ranking and one
// table per rule, each capped at Top rows.
type View struct {
	Headline string
	ByRule   string
	Columns  []string // rules with their own column in the package table
	Packages []PackageRow
	Tables   []Table
	Top      int
	// Listed are the findings the tables rank: everything in a full report,
	// only new or worse findings in a ratchet run.
	Listed []model.Finding
}

// NewView builds the view of res.
func NewView(res *model.Result, top int) View {
	listed := res.Findings
	if res.Ratchet != "" {
		listed = res.New
	}
	return View{
		Headline: headline(res),
		ByRule:   byRule(Counts(res.Findings), res.Rules),
		Columns:  columns(res.Rules),
		Packages: Packages(listed, notRanking(res), packageScores(res)),
		Tables:   Tables(perFunction(listed, res), res.Rules, res.ReportOnly),
		Top:      top,
		Listed:   listed,
	}
}

// Verdict is the last line of the text report, for scripts and agents.
func Verdict(res *model.Result) string {
	failing := res.Failing()
	switch {
	case res.Ratchet == "":
		return fmt.Sprintf("CODEQUALITY REPORT %d findings in %d files (%d in failing rules)",
			len(res.Findings), res.Files, len(failing))
	case len(failing) == 0:
		return "CODEQUALITY PASS no new or worse findings in failing rules; " + res.Ratchet
	}
	return fmt.Sprintf("CODEQUALITY FAIL %d new or worse findings (%s); %s",
		len(failing), byRule(Counts(failing), res.Rules), res.Ratchet)
}

func headline(res *model.Result) string {
	s := res.Score
	h := fmt.Sprintf("%d findings in %d files (%d lines), %.1fs\ndebt: %s, %.0f min per 1,000 lines, grade %s",
		len(res.Findings), res.Files, res.Lines, res.Elapsed.Seconds(), Duration(s.DebtMinutes), s.Density, s.Grade)
	if res.Ratchet != "" {
		h += fmt.Sprintf("\n%d new or worse against %s, adding %s of debt", len(res.New), res.Ratchet, Duration(res.NewDebt))
	}
	for _, n := range res.Notes {
		h += "\n" + n
	}
	return h
}

// packageScores ranks a full report by debt; a ratchet view lists only new
// findings, so whole-package debt would mislead there.
func packageScores(res *model.Result) map[string]model.Score {
	if res.Ratchet != "" {
		return nil
	}
	return res.PackageScores
}

// notRanking are the rules whose findings do not count as offending
// functions: report-only and counted rules.
func notRanking(res *model.Result) map[string]bool {
	out := map[string]bool{}
	for _, r := range res.Rules {
		out[r.Name] = r.Counted || res.ReportOnly[r.Name]
	}
	return out
}

func columns(rules []model.RuleInfo) []string {
	var out []string
	for _, r := range rules {
		if r.Column {
			out = append(out, r.Name)
		}
	}
	return out
}

// Duration formats minutes as "45m", "3h20m" or "12d4h" (8-hour days).
func Duration(minutes float64) string {
	m := int(minutes + 0.5)
	switch {
	case m < 60:
		return fmt.Sprintf("%dm", m)
	case m < 8*60:
		return fmt.Sprintf("%dh%02dm", m/60, m%60)
	}
	return fmt.Sprintf("%dd%dh", m/(8*60), m%(8*60)/60)
}

func byRule(counts map[string]int, rules []model.RuleInfo) string {
	var parts []string
	for _, r := range rules {
		if counts[r.Name] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", r.Name, counts[r.Name]))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, " · ")
}

// perFunction folds counted rules into one row per function, so a test with
// forty t.Errorf calls is one entry with value 40.
func perFunction(fs []model.Finding, res *model.Result) []model.Finding {
	var out []model.Finding
	folded := map[string]*model.Finding{}
	for _, f := range fs {
		if !res.Counted(f.Rule) {
			out = append(out, f)
			continue
		}
		if g := folded[f.Key()]; g != nil {
			g.Value++
			continue
		}
		f.Value = 1
		folded[f.Key()] = &f
	}
	keys := make([]string, 0, len(folded))
	for k := range folded {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := *folded[k]
		g.Message = fmt.Sprintf("%d times; first: %s", g.Value, g.Message)
		out = append(out, g)
	}
	return out
}
