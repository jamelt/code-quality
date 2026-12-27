package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
	"codequality/source"
)

func TestLLMChecksPickCandidatesPerCheck(t *testing.T) {
	util := parse(t, "src/go/util/strs/strs.go", `package strs

// TrimQuotes removes surrounding double quotes from a value.
func TrimQuotes(value string) string { return value }

func unexported() {}
`)
	app := parse(t, "src/go/app/a.go", `package app

func cleanQuotedValue(value string) string {
	if len(value) > 1 && value[0] == '"' {
		value = value[1 : len(value)-1]
	}
	return value
}

func Tiny() {}
`)
	test := parse(t, "src/go/app/a_test.go", "package app\n\nfunc TestX() {}\n")
	cfg := loadYAML(t, "llm:\n  index: ['^src/go/util/']\n")
	findings := []model.Finding{{Rule: model.RuleCognitive, File: "src/go/app/a.go", Func: "Tiny"}}
	targets := []Target{{"src/go/app/a.go", "cleanQuotedValue"}, {"src/go/app/a.go", "Tiny"}, {"src/go/app/a_test.go", "TestX"}}

	checks, err := LLMChecks(LLMInput{Files: []*source.File{util, app, test}, Targets: targets, Findings: findings, Config: &cfg.LLM})
	require.NoError(t, err)
	require.Len(t, checks, 3)
	names := func(i int) []string {
		var out []string
		for _, c := range checks[i].Candidates {
			out = append(out, c.Func)
		}
		return out
	}
	assert.Equal(t, "go-review", checks[0].Name)
	assert.Equal(t, []string{"cleanQuotedValue", "Tiny"}, names(0), "tests are never sent")
	assert.Equal(t, []string{"Tiny"}, names(1), "split only asks about functions over a limit")
	assert.Equal(t, []string{"cleanQuotedValue"}, names(2), "reuse only asks when a helper shares words")
	reuse := checks[2].Candidates[0]
	assert.Equal(t, "src/go/util/strs.TrimQuotes(value string) string — TrimQuotes removes surrounding double quotes from a value", reuse.Context)
	assert.Contains(t, reuse.Code, "    3  func cleanQuotedValue(value string) string {")
}

func TestWordSet(t *testing.T) {
	assert.Equal(t, map[string]bool{"pars": true, "http": true, "header": true},
		wordSet("parseHTTPHeaders(ctx context.Context) error 123"))
	assert.Equal(t, wordSet("quoted"), wordSet("Quotes"))
}
