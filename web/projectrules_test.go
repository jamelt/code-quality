package web

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

const projectRuleConfig = `frontend:
  projects: [src/web]
  project-rules:
    acme/no-red:
      module: rules/no-red.mjs
      options: [{ word: red }]
`

func projectRuleCfg(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse([]byte(projectRuleConfig), "test")
	require.NoError(t, err)
	return cfg
}

func TestExemptionCommentsMoveFindingsAndJudgeTheirReasons(t *testing.T) {
	cfg := projectRuleCfg(t)
	f := &File{Rel: "src/web/a.ts", Dir: "src/web"}
	lf := lintFile{Comments: []comment{
		{Line: 2, Text: " acme-no-red-exempt: the legacy banner keeps its colour", Code: "export const b = 'red' "},
		{Line: 3, Text: " acme/no-red-exempt: the error state is specified in red"},
		{Line: 5, Text: " acme-no-red-exempt: tbd", Code: "export const d = 'red' "},
		{Line: 7, Text: " other-rule-exempt: not ours, whatever it says"},
	}}
	var fs []model.Finding
	for _, line := range []int{1, 2, 4, 5} {
		fs = append(fs, model.Finding{Rule: "acme/no-red", File: f.Rel, Line: line, Value: 1, Message: "red"})
	}
	got := fileComments{f, lf}.exempt(&cfg.Frontend.Rules, fs)
	byLine := map[int]model.Finding{}
	for _, fd := range got {
		if fd.KeyDetail == "" {
			byLine[fd.Line] = fd
		}
	}
	assert.Equal(t, "acme/no-red", byLine[1].Rule)
	assert.Equal(t, "acme/no-red:exempt", byLine[2].Rule, "same-line exemption")
	assert.True(t, byLine[2].ReportOnly)
	assert.Equal(t, "red (exempt: the legacy banner keeps its colour)", byLine[2].Message)
	assert.Equal(t, "acme/no-red:exempt", byLine[4].Rule, "an exemption on its own line covers the next")
	assert.Equal(t, "acme/no-red", byLine[5].Rule, "a short reason exempts nothing")
	require.Len(t, got, 5)
	bad := got[4]
	assert.Equal(t, "acme/no-red", bad.Rule)
	assert.Equal(t, 5, bad.Line)
	assert.Contains(t, bad.Message, `acme-no-red-exempt needs a reason of at least 12 characters (got "tbd")`)
	assert.False(t, bad.ReportOnly)
}

func TestAFileExemptionCoversTheWholeFile(t *testing.T) {
	cfg := projectRuleCfg(t)
	f := &File{Rel: "src/web/landing.ts"}
	lf := lintFile{Comments: []comment{{Line: 1, Text: " acme-no-red-exempt-file: the landing illustration is drawn by hand "}}}
	got := fileComments{f, lf}.exempt(&cfg.Frontend.Rules, []model.Finding{{Rule: "acme/no-red", Line: 9}, {Rule: "noany", Line: 9}})
	assert.Equal(t, "acme/no-red:exempt", got[0].Rule)
	assert.Equal(t, "noany", got[1].Rule, "only the project rule is exempted")
	bad := fileComments{f, lintFile{Comments: []comment{{Line: 1, Text: " acme-no-red-exempt-file "}}}}.exempt(&cfg.Frontend.Rules,
		[]model.Finding{{Rule: "acme/no-red", Line: 9}})
	assert.Equal(t, "acme/no-red", bad[0].Rule)
	assert.Contains(t, bad[1].Message, "acme-no-red-exempt-file needs a reason")
}

// projectRuleRepo is the fixture repository with the acme/no-red rule and
// two files that use it, committed.
func projectRuleRepo(t *testing.T) string {
	t.Helper()
	root := fixtureRepo(t, nodeModules(t))
	web := filepath.Join(root, "src", "web")
	for from, to := range map[string]string{"no-red.mjs": "rules/no-red.mjs", "colors.ts": "app/colors.ts", "landing.ts": "app/landing.ts"} {
		data, err := os.ReadFile(filepath.Join("testdata", "projectrule", from))
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(web, to)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(web, to), data, 0o644))
	}
	git(t, root, "add", "src")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "project rule")
	return root
}

func TestRunLoadsAProjectRule(t *testing.T) {
	root := projectRuleRepo(t)
	res, err := Run(context.Background(), projectRuleCfg(t), Options{Root: root})
	require.NoError(t, err)
	got := map[string][]int{}
	for _, f := range res.Findings {
		if f.Rule == "acme/no-red" || f.Rule == "acme/no-red:exempt" {
			got[f.Rule+" "+filepath.Base(f.File)] = append(got[f.Rule+" "+filepath.Base(f.File)], f.Line)
		}
	}
	assert.Equal(t, map[string][]int{
		"acme/no-red colors.ts":         {1, 5, 5}, // the uncovered one, and the one with a short reason plus that reason
		"acme/no-red:exempt colors.ts":  {2, 4},
		"acme/no-red:exempt landing.ts": {2, 3},
	}, got)
	assert.True(t, res.ReportOnly["acme/no-red:exempt"])
	assert.False(t, res.ReportOnly["acme/no-red"])
	assert.Contains(t, res.Notes, "web: acme/no-red: 4 exempt findings in 2 files, listed under acme/no-red:exempt")
	assert.Contains(t, res.Rules, model.RuleInfo{Name: "acme/no-red", Title: "acme/no-red", Counted: true})
}

func TestTheRatchetGrandfathersAProjectRuleAndNeverFailsAnExemption(t *testing.T) {
	root := projectRuleRepo(t)
	colors := filepath.Join(root, "src/web/app/colors.ts")
	f, err := os.OpenFile(colors, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("export const g = 'red' // acme-no-red-exempt: a new exemption, reviewed\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	res, err := Run(context.Background(), projectRuleCfg(t), Options{Root: root, DiffRef: "HEAD"})
	require.NoError(t, err)
	assert.Empty(t, res.Failing(), "today's findings are grandfathered and the new one is exempt")

	f, err = os.OpenFile(colors, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("export const h = 'red'\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	res, err = Run(context.Background(), projectRuleCfg(t), Options{Root: root, DiffRef: "HEAD"})
	require.NoError(t, err)
	failing := res.Failing()
	require.Len(t, failing, 1, "the file's group grew: the finding on the added line fails")
	assert.Equal(t, "acme/no-red", failing[0].Rule)
	assert.Equal(t, 8, failing[0].Line)
}

func TestAMissingProjectRuleModuleIsAnError(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	_, err := Run(context.Background(), projectRuleCfg(t), Options{Root: root})
	assert.ErrorContains(t, err, "web: project rule acme/no-red: no module rules/no-red.mjs in")
}

// projectRuleJSX adds a .tsx and a .jsx file with the rule's word to the
// fixture repository, committed.
func projectRuleJSX(t *testing.T, root string) {
	t.Helper()
	for from, to := range map[string]string{"Banner.tsx": "app/Banner.tsx", "badge.jsx": "app/badge.jsx"} {
		data, err := os.ReadFile(filepath.Join("testdata", "projectrule", from))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, "src", "web", to), data, 0o644))
	}
	git(t, root, "add", "src")
	git(t, root, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "jsx")
}

func rulesByFile(res *model.Result) map[string][]string {
	got := map[string][]string{}
	for _, f := range res.Findings {
		if f.KeyDetail == "" { // a short exemption reason is judged wherever it is written
			got[filepath.Base(f.File)] = append(got[filepath.Base(f.File)], f.Rule)
		}
	}
	return got
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestAProjectRuleLintsTsxAndJsxAndTheBuiltInRulesLeaveThemAlone(t *testing.T) {
	root := projectRuleRepo(t)
	projectRuleJSX(t, root)
	res, err := Run(context.Background(), projectRuleCfg(t), Options{Root: root})
	require.NoError(t, err)
	got := rulesByFile(res)
	assert.Equal(t, []string{"acme/no-red"}, got["Banner.tsx"], "the project rule only: no noany, no file-name finding")
	assert.Equal(t, []string{"acme/no-red"}, got["badge.jsx"])
	for _, n := range res.Notes {
		assert.NotContains(t, n, "could not", n)
	}
}

func TestAProjectRuleSFilesGlobLimitsItToTheFilesItNames(t *testing.T) {
	root := projectRuleRepo(t)
	projectRuleJSX(t, root)
	cfg, err := config.Parse([]byte(projectRuleConfig+"      files: [\"app/**/*.tsx\"]\n"), "test")
	require.NoError(t, err)
	res, err := Run(context.Background(), cfg, Options{Root: root})
	require.NoError(t, err)
	got := rulesByFile(res)
	assert.Equal(t, []string{"acme/no-red"}, got["Banner.tsx"])
	assert.Empty(t, got["badge.jsx"])
	assert.NotContains(t, got["colors.ts"], "acme/no-red")
}

func TestTheRatchetSeesANewProjectRuleFindingInATsxFile(t *testing.T) {
	root := projectRuleRepo(t)
	projectRuleJSX(t, root)
	banner := filepath.Join(root, "src/web/app/Banner.tsx")
	f, err := os.OpenFile(banner, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("export const Alert = () => <b class=\"red\" />\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	res, err := Run(context.Background(), projectRuleCfg(t), Options{Root: root, DiffRef: "HEAD"})
	require.NoError(t, err)
	failing := res.Failing()
	require.Len(t, failing, 1)
	assert.Equal(t, "acme/no-red", failing[0].Rule)
	assert.Equal(t, 4, failing[0].Line)
}
