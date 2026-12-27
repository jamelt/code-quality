package shell

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

func TestDiffRatchetKeepsOnlyNewOrWorse(t *testing.T) {
	dir := gitRepo(t, map[string]string{"tools/run": script(map[string]int{"old": 45, "grows": 45})})
	// old is edited but not made worse: only the base comparison keeps it out.
	after := strings.Replace(script(map[string]int{"old": 45, "grows": 50, "fresh": 45}), `echo "line"`, `echo "edited"`, 1)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tools/run"), []byte(after), 0o755))
	res, err := Run(context.Background(), noTools(t), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Files)
	assert.ElementsMatch(t, []string{"old", "grows", "fresh"}, funcsOf(res.Findings))
	assert.ElementsMatch(t, []string{"grows", "fresh"}, funcsOf(res.New))
	assert.Positive(t, res.NewDebt)
}

func funcsOf(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Func)
	}
	return out
}

// noTools is the default config without ShellCheck and jscpd, which the
// check tests cover.
func noTools(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	cfg.Shell.Rules.ShellCheck.Enabled = false
	cfg.Shell.Rules.Dupl.Enabled = false
	cfg.Shell.Rules.MagicStrings.Allow = []string{"line"} // the repeated body in script
	return cfg
}

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := writeScripts(t, files)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

// script returns a bash script with functions of the given statement counts.
func script(funcs map[string]int) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\nset -euo pipefail\n\n")
	for _, name := range []string{"old", "grows", "fresh"} {
		if n, ok := funcs[name]; ok {
			b.WriteString(name + "() {\n" + strings.Repeat("  echo \"line\"\n", n) + "}\n\n")
		}
	}
	b.WriteString("old\n")
	return b.String()
}

func TestFullRunScoresByDirectory(t *testing.T) {
	dir := gitRepo(t, map[string]string{"tools/run": script(map[string]int{"old": 45})})
	res, err := Run(context.Background(), noTools(t), Options{Root: dir, Paths: []string{dir}})
	require.NoError(t, err)
	assert.Equal(t, []string{"old"}, funcsOf(res.Findings))
	assert.Positive(t, res.Score.DebtMinutes)
	assert.Equal(t, res.Score.DebtMinutes, res.PackageScores["tools"].DebtMinutes)
	assert.True(t, res.ReportOnly[model.RuleTopLevel])
	assert.False(t, res.ReportOnly[model.RuleFunlen])
}

func TestDuplicatesNeedJscpd(t *testing.T) {
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	cfg.Shell.Rules.ShellCheck.Enabled = false
	cfg.Frontend.Projects = []string{"no-such-project"}
	t.Setenv("CODEQUALITY_TOOLS", "")
	t.Setenv("PATH", "/bin:/usr/bin") // no jscpd on the system paths
	dir := writeScripts(t, map[string]string{"a.sh": "echo a\n", "b.sh": "echo b\n"})
	_, err = Run(context.Background(), cfg, Options{Root: dir, Paths: []string{dir}})
	assert.ErrorIs(t, err, ErrNoJscpd)
}

func TestUnparsedBaseIsNoted(t *testing.T) {
	dir := gitRepo(t, map[string]string{"tools/run": "#!/bin/bash\nif then fi (\n"})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tools/run"), []byte(script(map[string]int{"old": 45})), 0o644))
	res, err := Run(context.Background(), noTools(t), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.Len(t, res.Notes, 1)
	assert.Contains(t, res.Notes[0], "tools/run: the base version does not parse, so all its findings count as new")
	assert.Equal(t, []string{"old"}, funcsOf(res.New))
}

func TestDiffRatchetSeesAScriptReindentedWithTabs(t *testing.T) {
	spaces := "#!/bin/bash\nset -euo pipefail\n\nmain() {\n  if true; then\n    echo hi\n  fi\n}\n\nmain\n"
	dir := gitRepo(t, map[string]string{"tools/run": spaces})
	// plain shfmt -w re-indents with tabs; the shebang on line 1 stays as it was
	tabs := strings.ReplaceAll(strings.ReplaceAll(spaces, "    echo", "\t\techo"), "  ", "\t")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tools/run"), []byte(tabs), 0o755))
	cfg := noTools(t)
	cfg.Shell.Shfmt.Indent = 2
	res, err := Run(context.Background(), cfg, Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	var newRules []string
	for _, f := range res.New {
		newRules = append(newRules, f.Rule)
	}
	assert.Contains(t, newRules, model.RuleShfmt, "the whole-file shfmt finding counts as new although line 1 did not change")
}
