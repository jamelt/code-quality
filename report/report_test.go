package report

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestPackagesRankByOffendingFunctions(t *testing.T) {
	res := sample()
	rows := Packages(res.Findings, notRanking(res), nil)
	require.Len(t, rows, 3)
	assert.Equal(t, "big", rows[0].Package)
	assert.Equal(t, 2, rows[0].Functions)
	assert.Equal(t, 3, rows[0].Findings)
	assert.Equal(t, "small", rows[1].Package)
	assert.Equal(t, 0, rows[2].Functions, "test-assertion style does not rank")
}

func sample() *model.Result {
	f := func(rule, pkg, fn string, line, value, limit int) model.Finding {
		return model.Finding{Rule: rule, File: pkg + "/a.go", Package: pkg, Func: fn, Line: line, Value: value, Limit: limit, Message: rule}
	}
	return &model.Result{
		Rules: model.GoRules,
		Root:  "/repo", Files: 3, Lines: 300, Elapsed: 1500 * time.Millisecond,
		Findings: []model.Finding{
			f(model.RuleCognitive, "big", "A", 1, 40, 15),
			f(model.RuleFunlen, "big", "A", 1, 70, 60),
			f(model.RuleCognitive, "big", "B", 9, 18, 15),
			f(model.RuleCognitive, "small", "C", 1, 90, 15),
			f(model.RuleTestAssert, "tests", "TestX", 3, 1, 0),
			f(model.RuleTestAssert, "tests", "TestX", 4, 1, 0),
			f(model.RuleTestAssert, "tests", "TestX", 5, 1, 0),
		},
	}
}

func TestPackagesRankByDebtWhenScored(t *testing.T) {
	scores := map[string]model.Score{
		"big":   {DebtMinutes: 30, Grade: "B"},
		"small": {DebtMinutes: 90, Grade: "E"},
		"tests": {DebtMinutes: 3, Grade: "A"},
	}
	rows := Packages(sample().Findings, nil, scores)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"small", "big", "tests"}, []string{rows[0].Package, rows[1].Package, rows[2].Package})
	assert.Equal(t, "E", rows[0].Grade)
}

func TestDuration(t *testing.T) {
	for minutes, want := range map[float64]string{0: "0m", 44.6: "45m", 200: "3h20m", 8 * 60: "1d0h", 98 * 60: "12d2h"} {
		assert.Equal(t, want, Duration(minutes))
	}
}

func TestTablesWorstFirstAndFoldAssertions(t *testing.T) {
	v := NewView(sample(), 20)
	require.Len(t, v.Tables, 3)
	cog := v.Tables[0]
	assert.Equal(t, model.RuleCognitive, cog.Rule)
	assert.Equal(t, []string{"C", "A", "B"}, []string{cog.Rows[0].Func, cog.Rows[1].Func, cog.Rows[2].Func})
	ta := v.Tables[2]
	require.Len(t, ta.Rows, 1)
	assert.Equal(t, 3, ta.Rows[0].Value)
	assert.Equal(t, "3 times; first: testassert", ta.Rows[0].Message)
}

func TestVerdicts(t *testing.T) {
	res := sample()
	res.ReportOnly = map[string]bool{model.RuleFunlen: true}
	assert.Equal(t, "CODEQUALITY REPORT 7 findings in 3 files (6 in failing rules)", Verdict(res))
	res.Ratchet = "changes since main"
	assert.Equal(t, "CODEQUALITY PASS no new or worse findings in failing rules; changes since main", Verdict(res))
	res.New = res.Findings[1:2]
	assert.Equal(t, "CODEQUALITY PASS no new or worse findings in failing rules; changes since main", Verdict(res),
		"a new report-only finding does not fail")
	res.New = res.Findings[:1]
	assert.Equal(t, "CODEQUALITY FAIL 1 new or worse findings (gocognit 1); changes since main", Verdict(res))
}

func TestReportOnlyTablesAreMarked(t *testing.T) {
	res := sample()
	res.ReportOnly = map[string]bool{model.RuleFunlen: true}
	var buf bytes.Buffer
	require.NoError(t, Text(&buf, NewView(res, 5)))
	assert.Contains(t, buf.String(), "Function length (1) [report only]")
}

func TestTextCapsTables(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, Text(&buf, NewView(sample(), 1)))
	out := buf.String()
	assert.Contains(t, out, "codequality: 7 findings in 3 files (300 lines), 1.5s")
	assert.Contains(t, out, "Cognitive complexity (3, top 1)")
	assert.Contains(t, out, "small/a.go:1")
	assert.NotContains(t, out, "big/a.go:9")
}

func TestRatchetViewListsOnlyNew(t *testing.T) {
	res := sample()
	res.Ratchet = "baseline b.json"
	res.New = res.Findings[3:4]
	var buf bytes.Buffer
	require.NoError(t, Markdown(&buf, NewView(res, 20)))
	out := buf.String()
	assert.Contains(t, out, "| 90 | `C` | `small/a.go:1` |")
	assert.NotContains(t, out, "`A`")
}

func TestJSONHasEveryFinding(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, JSON(&buf, sample()))
	var got struct {
		Findings []model.Finding
		Counts   map[string]int
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Len(t, got.Findings, 7)
	assert.Equal(t, 3, got.Counts[model.RuleTestAssert])
}

func TestReportUsesTheResultsRules(t *testing.T) {
	res := sample()
	res.Rules = []model.RuleInfo{
		{Name: model.RuleTestAssert, Title: "Assertions", Column: true, Counted: true},
		{Name: model.RuleCognitive, Title: "Brain strain"},
	}
	v := NewView(res, 5)
	assert.Equal(t, []string{model.RuleTestAssert}, v.Columns)
	require.Len(t, v.Tables, 2, "rules the result does not list are not shown")
	assert.Equal(t, "Assertions", v.Tables[0].Title)
	assert.Equal(t, "testassert 3 · gocognit 3", v.ByRule)
}
