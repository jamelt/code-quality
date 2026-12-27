package web

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"codequality/base"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

func TestRunReportsTheFixture(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	res, err := Run(context.Background(), fixtureConfig(t), Options{Root: root})
	require.NoError(t, err)
	got := rulesOf(res.Findings)
	for rule, n := range map[string]int{
		"gocognit": 2, "nestif": 2, "apistyle": 1, "blocklang": 1, "scopedstyle": 1, "noany": 2,
		"filename": 2, "naming": 1, "flagparam": 4, "earlyreturn": 8, "dupl": 1, "emits": 0, "restatedoc": 1,
	} {
		assert.Equal(t, n, got[rule], rule)
	}
	assert.Equal(t, model.WebRules, res.Rules)
	assert.Positive(t, res.Score.DebtMinutes)
	assert.Contains(t, res.Notes[0], "view layout: consensus order imports > props")
	assertStoreFindings(t, res.Findings)
}

func rulesOf(fs []model.Finding) map[string]int {
	out := map[string]int{}
	for _, f := range fs {
		out[f.Rule]++
	}
	return out
}

func fixtureConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse([]byte("frontend:\n  projects: [src/web]\n  rules:\n    dupl: { threshold: 30 }\n"), "test")
	require.NoError(t, err)
	return cfg
}

// fixtureRepo copies testdata/project into a new git repository as src/web,
// commits it, and links the toolchain in.
func fixtureRepo(t *testing.T, modules string) string {
	t.Helper()
	root, err := source.Resolve(t.TempDir())
	require.NoError(t, err)
	web := filepath.Join(root, "src", "web")
	require.NoError(t, os.CopyFS(web, os.DirFS("testdata/project")))
	require.NoError(t, os.Symlink(modules, filepath.Join(web, "node_modules")))
	for _, args := range [][]string{{"init", "-q"}, {"add", "src"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "base"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return root
}

// nodeModules finds an installed front-end toolchain in
// CODEQUALITY_WEB_NODE_MODULES (a node_modules with eslint, typescript-eslint,
// eslint-plugin-vue, jscpd and knip). Tests that need Node skip without one.
func nodeModules(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("CODEQUALITY_WEB_NODE_MODULES")
	if _, err := os.Stat(filepath.Join(dir, "eslint")); err != nil {
		t.Skip("no front-end toolchain installed")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	return dir
}

func TestRunFollowsTheGoRulesInPlainJavaScript(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	cfg := fixtureConfig(t)
	cfg.Frontend.Rules.Gocognit.MinComplexity = 4
	res, err := Run(context.Background(), cfg, Options{Root: root})
	require.NoError(t, err)
	var got []string
	for _, f := range res.Findings {
		if f.File == "src/web/app/flow.js" {
			got = append(got, fmt.Sprintf("%s %s %d", f.Rule, f.Func, f.Value))
		}
	}
	assert.ElementsMatch(t, []string{
		"earlyreturn total 1",                          // else after continue
		"earlyreturn checked 1",                        // the else throws: invert it
		"flagparam label 1",                            // JSDoc boolean, dispatched by switch
		"commentedcode sized 1",                        // no semicolon
		"commentedcode  1",                             // a call; the prose comments around it stay prose
		"commentedcode  1",                             // an import, with no punctuation of its own
		"commentedcode pickLabel 1",                    // a return with no punctuation of its own
		"gocognit either 5",                            // || counts as && does in Go
		"mnd either 1", "mnd either 1", "mnd either 1", // 2, 3 and 4; 1 is fine
	}, got)
}

func TestRunNamesFunctionsWithLiteralPropertyKeys(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	const file = "src/web/app/handlers.js"
	require.NoError(t, os.WriteFile(filepath.Join(root, file), []byte(`export const handlers = {
  404: (retry) => {
    if (retry) { return 'retry' } else { return 'missing' }
  },
  [false]: (retry) => {
    if (retry) { return 'retry' } else { return 'disabled' }
  },
}
`), 0o644))

	res, err := Run(context.Background(), fixtureConfig(t), Options{Root: root})
	require.NoError(t, err)
	var got []string
	for _, f := range res.Findings {
		if f.File == file && f.Rule == model.RuleEarlyReturn {
			got = append(got, f.Func)
		}
	}
	assert.ElementsMatch(t, []string{"404", "false"}, got)
}

// assertStoreFindings checks the setup store fixture: its long body is not a
// long function, and callbacks are named by what they belong to.
func assertStoreFindings(t *testing.T, fs []model.Finding) {
	t.Helper()
	var funcs []string
	for _, f := range fs {
		if f.File == "src/web/app/stores/cart-store.ts" && f.Rule != model.RuleMnd { // ref(2), ref(3) ...
			assert.NotEqual(t, model.RuleFunlen, f.Rule, f.Message)
			funcs = append(funcs, f.Func)
		}
	}
	assert.ElementsMatch(t, []string{"label", "watch(field2.value)"}, funcs)
}

func TestRunDiffFailsOnlyNewFindings(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	util := filepath.Join(root, "src/web/app/util.ts")
	f, err := os.OpenFile(util, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteString("\nexport function grow(a: any, flag: boolean) {\n  if (flag) { if (a) { if (a.b) { if (a.c) { return 1 } } } }\n  return 0\n}\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	res, err := Run(context.Background(), fixtureConfig(t), Options{Root: root, DiffRef: "HEAD"})
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"nestif": 1, "noany": 1, "flagparam": 1}, rulesOf(res.Failing()))
	for _, fd := range res.New {
		assert.Equal(t, "grow", fd.Func)
	}
}

func TestRunNeedsNodeModules(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src/web"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "src/web/a.ts"), []byte("export const a = 1\n"), 0o644))
	root, err := source.Resolve(root)
	require.NoError(t, err)
	_, err = Run(context.Background(), fixtureConfig(t), Options{Root: root})
	assert.ErrorContains(t, err, "run npm install there")
}

func TestRunWithoutFilesSaysWhy(t *testing.T) {
	root, err := source.Resolve(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src/web"), 0o755))
	_, err = Run(context.Background(), fixtureConfig(t), Options{Root: root})
	assert.ErrorContains(t, err, "no front-end files in scope")
}

func TestRunFindsFunctionsAboveTheirFirstCaller(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	res, err := Run(context.Background(), fixtureConfig(t), Options{Root: root})
	require.NoError(t, err)
	var got []string
	for _, f := range res.Findings {
		if f.File == "src/web/app/order.js" && f.Rule == model.RuleStepdown {
			got = append(got, f.Func)
		}
	}
	assert.ElementsMatch(t, []string{
		"early",        // above late, its only caller
		"fetchAll",     // above unused, in a composable; the return after both is no obstacle
		"Report.width", // above render
	}, got) // parse stays above the module code that runs it; even and odd call each other
}

func TestRunChecksReadability(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	cfg := fixtureConfig(t)
	cfg.Frontend.Rules.TypeSize.MaxMethods = 2
	cfg.Frontend.Rules.FileSize.Lines = 40
	res, err := Run(context.Background(), cfg, Options{Root: root})
	readability := map[string]bool{
		model.RuleSwallowed: true, model.RuleCondition: true, model.RuleNegation: true, model.RuleTypeSize: true,
		model.RuleNoiseComment: true, model.RuleFileSize: true,
	}
	require.NoError(t, err)
	var got []string
	for _, f := range res.Findings {
		switch {
		case f.File == "src/web/app/readability.js" && readability[f.Rule]:
			got = append(got, fmt.Sprintf("%s %d %s", f.Rule, f.Line, f.Message))
		case f.File == "src/web/app/readability.spec.js":
			assert.Equal(t, model.RuleSignature, f.Rule)
			assert.True(t, f.ReportOnly, "test files are held to the standard, report-only for now")
		}
	}
	assert.ElementsMatch(t, []string{
		"noisecomment 1 " + base.NoiseComment("====", ""),
		"swallowed 6 the error is dropped by an empty catch block; rethrow it, handle it, or log why it does not matter",
		"swallowed 14 the error is dropped by a catch block that only continues; rethrow it, handle it, or log why it does not matter",
		"swallowed 21 the error is dropped by an empty .catch() handler; rethrow it, handle it, or log why it does not matter",
		"condition 25 " + base.ConditionMessage(4, 3),
		"noisecomment 27 " + base.NoiseComment("x", "}"),
		"negation 32 " + base.NegatedElseMessage,
		"negation 32 " + base.DoubleNegativeMessage("notReady"),
		"noisecomment 39 " + base.NoiseComment("Author: someone", ""),
		"typesize 40 " + base.TypeSizeMessage(3, 2),
		"filesize 1 " + base.FileSizeMessage(42, 40),
	}, got)
}
