package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFrontendDefaultsShareTheGoScale(t *testing.T) {
	cfg, err := Parse(nil, "none")
	require.NoError(t, err)
	web, goRules := cfg.Frontend.Rules, cfg.Rules
	assert.Equal(t, goRules.Gocognit.MinComplexity, web.Gocognit.MinComplexity)
	assert.Equal(t, goRules.Gocognit.Minutes, web.Gocognit.Minutes)
	assert.Equal(t, goRules.Funlen.Lines, web.Funlen.Lines)
	assert.Equal(t, goRules.Dupl.Threshold, web.Dupl.Threshold)
	assert.True(t, web.ComponentSize.ReportOnly, "component size is a guideline")
	assert.False(t, web.Deadcode.Enabled)
	assert.Equal(t, "ts", web.BlockLang.Script)
	assert.Empty(t, web.BlockLang.Template, "any template language unless set")
}

func TestFrontendSectionParses(t *testing.T) {
	cfg, err := Load(writeConfig(t, `frontend:
  projects: [src/web]
  tests: ['\.spec\.ts$']
  shared: ['^src/web/lib/']
  layout: [imports, props, state]
  rules:
    props: { max-props: 5 }
    templatesize: { lines: 50, report-only: true }
`))
	require.NoError(t, err)
	f := cfg.Frontend
	assert.Equal(t, []string{"src/web"}, f.Projects)
	assert.Equal(t, 5, f.Rules.Props.MaxProps)
	assert.True(t, f.Rules.Props.Enabled, "unset fields keep their defaults")
	assert.False(t, f.Rules.Gates("templatesize"))
	assert.True(t, f.Rules.Gates("noany"))
	assert.False(t, f.Rules.Gates("llm-split"), "unknown rules never gate")
	assert.True(t, f.IsTest("src/web/a/b.spec.ts"))
	assert.True(t, f.IsShared("src/web/lib/x.ts"))
	assert.True(t, f.Excluded("src/web/types.d.ts"))
}

func TestFrontendRejectsBadInput(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"unknown rule", "frontend:\n  rules:\n    nosuch: {}\n", "nosuch"},
		{"bad regexp", "frontend:\n  tests: ['(']\n", "frontend: tests"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tt.body))
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestRuleExcludes(t *testing.T) {
	cfg, err := Parse([]byte("frontend:\n  rules:\n    noany:\n      exclude: ['^src/web/legacy/']\n"), "test")
	require.NoError(t, err)
	assert.True(t, cfg.Frontend.Rules.NoAny.Excludes("src/web/legacy/a.ts"))
	assert.False(t, cfg.Frontend.Rules.NoAny.Excludes("src/web/app/a.ts"))
}
