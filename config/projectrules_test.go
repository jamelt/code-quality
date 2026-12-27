package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectRulesParse(t *testing.T) {
	cfg, err := Parse([]byte(`frontend:
  projects: [ui/web]
  project-rules:
    acme/style-tokens:
      module: eslint-rules/style-tokens.mjs
      options: [{ allow: ['[0px]'] }]
      exclude: ['^ui/web/src/styled-system/']
    acme/old-rule:
      module: eslint-rules/old.mjs
      enabled: false
    acme/advice:
      module: eslint-rules/advice.mjs
      report-only: true
      minutes: 2
`), "test")
	require.NoError(t, err)
	rules := &cfg.Frontend.Rules
	assert.Equal(t, []string{"acme/advice", "acme/style-tokens"}, rules.ProjectNames(), "enabled unless set to false, sorted")
	tokens := rules.Get("acme/style-tokens")
	require.NotNil(t, tokens)
	assert.True(t, tokens.Enabled)
	assert.InDelta(t, DefaultProjectMinutes, tokens.Minutes, 1e-9)
	assert.True(t, tokens.Excludes("ui/web/src/styled-system/css.ts"))
	assert.True(t, rules.Gates("acme/style-tokens"))
	assert.False(t, rules.Gates("acme/advice"))
	assert.False(t, rules.Gates("acme/style-tokens"+ExemptSuffix), "exempt findings never fail")
	assert.Equal(t, []any{map[string]any{"allow": []any{"[0px]"}}}, cfg.Frontend.ProjectRules["acme/style-tokens"].Options)
}

func TestProjectRulesRejectBadInput(t *testing.T) {
	for in, want := range map[string]string{
		"frontend: { project-rules: { style-tokens: { module: a.mjs } } }":            "<namespace>/<rule>",
		"frontend: { project-rules: { Acme/tokens: { module: a.mjs } } }":             "<namespace>/<rule>",
		"frontend: { project-rules: { vue/tokens: { module: a.mjs } } }":              `namespace "vue" is the runner's own`,
		"frontend: { project-rules: { acme/tokens: { options: [] } } }":               "module is required",
		"frontend: { project-rules: { acme/tokens: { module: a, lines: 3 } } }":       "field lines not found",
		"frontend: { project-rules: { acme/tokens: { module: a, exclude: ['('] } } }": "rules.acme/tokens",
	} {
		_, err := Parse([]byte(in), "test")
		assert.ErrorContains(t, err, want, in)
	}
}
