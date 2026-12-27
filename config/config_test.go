package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultsMatchTheGate(t *testing.T) {
	cfg, err := Parse(nil, "none")
	require.NoError(t, err)
	r := cfg.Rules
	assert.Equal(t, 60, r.Funlen.Lines)
	assert.Equal(t, 40, r.Funlen.Statements)
	assert.Equal(t, 15, r.Gocognit.MinComplexity)
	assert.Equal(t, 4, r.Nestif.MinComplexity)
	assert.Equal(t, 80, r.Dupl.Threshold)
	assert.False(t, r.Deadcode.Enabled)
	assert.True(t, cfg.Excluded("a/vendor/b.go"))
}

func TestFileOverridesOnlyWhatItSets(t *testing.T) {
	cfg, err := Load(writeConfig(t, "rules:\n  gocognit:\n    min-complexity: 20\nreport:\n  top: 5\n"))
	require.NoError(t, err)
	assert.Equal(t, 20, cfg.Rules.Gocognit.MinComplexity)
	assert.True(t, cfg.Rules.Gocognit.Enabled, "unset fields keep their defaults")
	assert.Equal(t, 60, cfg.Rules.Funlen.Lines)
	assert.Equal(t, 5, cfg.Report.Top)
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "codequality.yml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	return path
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.yml"))
	assert.ErrorContains(t, err, "read config")
}

func TestLoadRejectsBadInput(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"unknown key", "rules:\n  gocognit:\n    min-complexty: 3\n", "min-complexty"},
		{"bad regexp", "exclude: ['(']\n", "exclude"},
		{"bad deny regexp", "rules:\n  imports:\n    deny:\n      - pkg: x\n        allow-in: ['[']\n", "rules.imports"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tt.body))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}

func TestRuleApplies(t *testing.T) {
	cfg, err := Load(writeConfig(t, "rules:\n  funlen:\n    exclude: ['^gen/']\n"))
	require.NoError(t, err)
	r := &cfg.Rules.Funlen
	assert.True(t, r.Applies("pkg/a.go"))
	assert.True(t, r.Applies("pkg/a_test.go"), "tests are checked by default")
	assert.True(t, r.ReportOnlyTests, "report-only there for now")
	assert.False(t, r.Applies("gen/a.go"), "rule exclusion")
	r.Enabled = false
	assert.False(t, r.Applies("pkg/a.go"))
}

func TestDenyRuleForbids(t *testing.T) {
	cfg, err := Load(writeConfig(t, `
rules:
  imports:
    deny:
      - pkg: github.com/spf13/cobra
        allow-in: ['(^|/)cmd/']
`))
	require.NoError(t, err)
	d := &cfg.Rules.Imports.Deny[0]
	assert.True(t, d.Forbids("github.com/spf13/cobra", "pkg/cli/root.go"))
	assert.True(t, d.Forbids("github.com/spf13/cobra/doc", "pkg/cli/root.go"), "subpackages too")
	assert.False(t, d.Forbids("github.com/spf13/cobra", "src/cmd/tool/main.go"))
	assert.False(t, d.Forbids("github.com/spf13/cobrax", "pkg/a.go"), "prefix must end at a path element")
}
