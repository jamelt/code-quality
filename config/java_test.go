package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestJavaAndGoShareTheirDefaults(t *testing.T) {
	cfg, err := Parse(nil, "defaults")
	require.NoError(t, err)
	shared := 0
	for _, ri := range model.JavaRules {
		g, j := cfg.Rules.Get(ri.Name), cfg.Java.Rules.Get(ri.Name)
		if g == nil || ri.Name == model.RuleDeadcode {
			continue
		}
		require.NotNil(t, j, ri.Name)
		shared++
		assert.Equal(t, g.ReportOnly, j.ReportOnly, ri.Name)
		assert.Equal(t, g.ReportOnlyTests, j.ReportOnlyTests, ri.Name)
		assert.InDelta(t, g.Minutes, j.Minutes, 0, ri.Name)
		assert.InDelta(t, g.PerUnit, j.PerUnit, 0, ri.Name)
		assert.Equal(t, []int{g.MinComplexity, g.Lines, g.Statements, g.Threshold, g.MaxParams, g.MaxComments, g.MaxOperators, g.MaxMethods, g.MinMethods},
			[]int{j.MinComplexity, j.Lines, j.Statements, j.Threshold, j.MaxParams, j.MaxComments, j.MaxOperators, j.MaxMethods, j.MinMethods}, ri.Name)
	}
	assert.Equal(t, 27, shared)
	assert.True(t, cfg.Java.Rules.Deadcode.ReportOnly)
	assert.True(t, cfg.Java.Rules.Gates("parse"))
	assert.True(t, cfg.Java.Rules.Setter.IsDependencyType("JdbcTemplate"))
	assert.Nil(t, cfg.Java.Rules.Get("namedresults"))
}

func TestJavaTestPaths(t *testing.T) {
	cfg, err := Parse(nil, "defaults")
	require.NoError(t, err)
	for _, rel := range []string{"a/src/test/java/X.java", "a/src/integrationTest/java/X.java", "tests/X.java", "FooIT.java", "x/FooTest.java"} {
		assert.True(t, cfg.Java.IsTest(rel), rel)
	}
	for _, rel := range []string{"src/main/java/Testing.java", "src/main/java/Audit.java"} {
		assert.False(t, cfg.Java.IsTest(rel), rel)
	}
}

func TestUnknownJavaRuleIsAnError(t *testing.T) {
	_, err := Parse([]byte("java: {rules: {nope: {enabled: true}}}"), "x")
	assert.ErrorContains(t, err, "nope")
}

func TestJavaHasNoNamedResultsRule(t *testing.T) {
	_, err := Parse([]byte("java: {rules: {namedresults: {enabled: true}}}"), "x")
	assert.ErrorContains(t, err, "namedresults")
}
