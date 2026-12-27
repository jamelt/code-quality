package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/llm"
	"codequality/model"
	"codequality/ratchet"
)

func TestFullRunReportsEverything(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 6)})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Files)
	assert.Equal(t, []string{"Old"}, funcsOf(res.Findings))
	assert.Empty(t, res.Ratchet)
	assert.Positive(t, res.Score.DebtMinutes)
	assert.Equal(t, res.Lines, res.PackageScores["p"].Lines)
	assert.Equal(t, res.Score.DebtMinutes, res.PackageScores["p"].DebtMinutes)
}

func funcsOf(fs []model.Finding) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range fs {
		if !seen[f.Func] {
			seen[f.Func] = true
			out = append(out, f.Func)
		}
	}
	return out
}

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	writeFiles(t, dir, files)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	}
}

// branchy returns a function whose cognitive complexity is 1+2+...+depth.
func branchy(name string, depth int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(x int) {\n", name)
	for i := range depth {
		fmt.Fprintf(&b, "if x > %d {\n", i)
	}
	b.WriteString(strings.Repeat("}\n", depth+1))
	return b.String()
}

func TestDiffRatchetKeepsOnlyNewOrWorse(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 6) + branchy("Grows", 6)})
	writeFiles(t, dir, map[string]string{
		"p/a.go": "package p\n\n" + branchy("Old", 6) + branchy("Grows", 7) + branchy("Fresh", 6),
		"p/b.go": "package p\n\n" + branchy("Untracked", 6),
	})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Old", "Grows", "Fresh", "Untracked"}, funcsOf(res.Findings))
	assert.ElementsMatch(t, []string{"Grows", "Fresh", "Untracked"}, funcsOf(res.New))
	assert.Positive(t, res.NewDebt)
	assert.Less(t, res.NewDebt, res.Score.DebtMinutes, "Old's debt is not new")
	assert.Contains(t, res.Ratchet, "changes since main")
}

func TestInitBranchRatchet(t *testing.T) {
	const base = `package p

import "os"

func init() {
	os.Getenv("MODE")
}
`
	cases := []struct {
		name, old, replacement, want string
	}{
		{"existing call shifts", "func init()", "\nfunc init()", ""},
		{"alias keeps the same operation", "import \"os\"\n\nfunc init() {\n\tos.",
			"import host \"os\"\n\nfunc init() {\n\thost.", ""},
		{"adds another instance", "os.Getenv(\"MODE\")",
			"os.Getenv(\"MODE\")\n\tos.Getenv(\"PROFILE\")", "os.Getenv"},
		{"replaces an existing operation", "os.Getenv(\"MODE\")", "os.Exit(1)", "os.Exit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := gitRepo(t, map[string]string{"p/a.go": base})
			head := strings.Replace(base, tc.old, tc.replacement, 1)
			require.NotEqual(t, base, head)
			writeFiles(t, dir, map[string]string{"p/a.go": head})

			res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
			require.NoError(t, err)
			require.NotEmpty(t, res.Findings)
			assert.True(t, res.ReportOnly[model.RuleInit])
			assert.Empty(t, res.Failing())
			assert.Zero(t, res.NewDebt)
			assert.Zero(t, res.Score.DebtMinutes)
			if tc.want == "" {
				assert.Empty(t, res.New)
				return
			}
			require.Len(t, res.New, 1)
			assert.Equal(t, model.RuleInit, res.New[0].Rule)
			assert.Equal(t, tc.want, res.New[0].KeyDetail)
		})
	}
}

// A git-detected rename is not a change: the moved file keeps its base
// findings, keyed by the working-tree name.
func TestRenamedFileKeepsBaseFindings(t *testing.T) {
	dir := gitRepo(t, map[string]string{"cmd/a.go": "package cmd\n\n" + branchy("Old", 6)})
	gitMv(t, dir, "cmd/a.go", "p/a.go")
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.NotEmpty(t, res.Findings, "the moved file keeps its findings")
	assert.Empty(t, res.New, "a rename adds no debt")
}

func gitMv(t *testing.T, dir, old, new string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(new)), 0o755))
	out, err := exec.Command("git", "-C", dir, "mv", old, new).CombinedOutput()
	require.NoError(t, err, string(out))
}

// The move itself is not a change, but making the moved code more complex
// is: the finding still fails under the new name.
func TestRenamedFileReportsGrowth(t *testing.T) {
	dir := gitRepo(t, map[string]string{"cmd/a.go": "package cmd\n\n" + branchy("Old", 6)})
	gitMv(t, dir, "cmd/a.go", "p/a.go")
	writeFiles(t, dir, map[string]string{"p/a.go": "package cmd\n\n" + branchy("Old", 7)})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	assert.Equal(t, []string{"Old"}, funcsOf(res.New), "Old got more complex")
	var cognitive int
	for _, f := range res.New {
		if f.Rule == model.RuleCognitive {
			cognitive = f.Value
		}
	}
	assert.Equal(t, 28, cognitive, "1+2+...+7, worse than the base's 21")
}

// A rule that depends on the path can start to apply once the file leaves
// its old home: that finding is new and must fail.
func TestRenamedFileTripsPathDependentRule(t *testing.T) {
	cfg, err := config.Parse([]byte(`
rules:
  imports:
    deny:
      - pkg: github.com/spf13/cobra
        allow-in: ['(^|/)cmd/']
        reason: CLI lives in cmd
`), "test")
	require.NoError(t, err)
	cobraFile := "package cmd\n\nimport \"github.com/spf13/cobra\"\n\nvar _ = cobra.Command{}\n"
	dir := gitRepo(t, map[string]string{"cmd/a.go": cobraFile})
	gitMv(t, dir, "cmd/a.go", "p/a.go")
	res, err := Run(t.Context(), cfg, Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	var out []string
	for _, f := range res.New {
		if f.Rule == model.RuleImports {
			out = append(out, f.File)
		}
	}
	assert.Equal(t, []string{"p/a.go"}, out, "leaving cmd/ trips the import rule now")
}

// A file copied to a new path is not a change: the copy keeps the findings
// of the original, which the branch keeps and shrinks to a shell.
func TestCopiedFileKeepsBaseFindings(t *testing.T) {
	dir := gitRepo(t, map[string]string{"cmd/a.go": "package cmd\n\n" + branchy("Old", 6)})
	writeFiles(t, dir, map[string]string{
		"cmd/a.go": "package cmd\n\nvar shell = true\n",
		"p/a.go":   "package p\n\n" + branchy("Old", 6),
	})
	gitAdd(t, dir, "p/a.go")
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.NotEmpty(t, res.Findings, "the copy keeps its findings")
	assert.Empty(t, res.New, "a copy adds no debt")
}

// gitAdd stages the files, so git's rename and copy detection sees them.
func gitAdd(t *testing.T, dir string, files ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "add"}, files...)...).CombinedOutput()
	require.NoError(t, err, string(out))
}

// The copy itself is not a change, but making the copied function more
// complex is: the finding still fails under the new name.
func TestCopiedFileReportsGrowth(t *testing.T) {
	dir := gitRepo(t, map[string]string{"cmd/a.go": "package cmd\n\n" + branchy("Old", 6)})
	writeFiles(t, dir, map[string]string{
		"cmd/a.go": "package cmd\n\nvar shell = true\n",
		"p/a.go":   "package p\n\n" + branchy("Old", 7),
	})
	gitAdd(t, dir, "p/a.go")
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	assert.Equal(t, []string{"Old"}, funcsOf(res.New), "Old got more complex in the copy")
}

// A brand-new function in a copy is new debt, even though the file came from
// an existing one.
func TestCopiedFileReportsFreshFunction(t *testing.T) {
	dir := gitRepo(t, map[string]string{"cmd/a.go": "package cmd\n\n" + branchy("Old", 6) + branchy("Other", 6)})
	writeFiles(t, dir, map[string]string{
		"cmd/a.go": "package cmd\n\nvar shell = true\n",
		"p/a.go":   "package p\n\n" + branchy("Old", 6) + branchy("Other", 6) + branchy("Fresh", 6),
	})
	gitAdd(t, dir, "p/a.go")
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	assert.Equal(t, []string{"Fresh"}, funcsOf(res.New), "Fresh has no base to come from")
}

// A method's receiver can be renamed with the method (env to Env): the
// finding keeps its base key, so the rename adds no debt.
func TestRenamedReceiverKeepsBaseFindings(t *testing.T) {
	base := "package cmd\n\ntype env struct{}\n\n" + methodBody("env", "askTerminal", 6)
	dir := gitRepo(t, map[string]string{"cmd/a.go": base})
	gitMv(t, dir, "cmd/a.go", "p/a.go")
	head := "package cmd\n\ntype Env struct{}\n\n" + methodBody("Env", "askTerminal", 6)
	writeFiles(t, dir, map[string]string{"p/a.go": head})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.NotEmpty(t, res.Findings, "the moved method keeps its findings")
	assert.Empty(t, res.New, "renaming the receiver type adds no debt")
}

// methodBody is a method on pointer receiver t with a depth-deep branch.
func methodBody(recv, name string, depth int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func (*%s) %s(x int) {\n", recv, name)
	for i := range depth {
		fmt.Fprintf(&b, "if x > %d {\n", i)
	}
	b.WriteString(strings.Repeat("}\n", depth+1))
	return b.String()
}

// Files the branch does not rename or touch keep the ratchet's old result.
func TestUnchangedFileHasNoNewFindings(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 6)})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.NotEmpty(t, res.Findings)
	assert.Empty(t, res.New)
}

func TestBaselineRatchet(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 6)})
	base := filepath.Join(t.TempDir(), "baseline.json")
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}})
	require.NoError(t, err)
	require.NoError(t, ratchet.Write(base, res.Findings))

	writeFiles(t, dir, map[string]string{"p/b.go": "package p\n\n" + branchy("Fresh", 6)})
	res, err = Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, Baseline: base})
	require.NoError(t, err)
	assert.Equal(t, []string{"Fresh"}, funcsOf(res.New))
}

func TestSubtreeRunKeepsRootRelativePaths(t *testing.T) {
	dir := gitRepo(t, map[string]string{
		"p/a.go": "package p\n\n" + branchy("A", 6),
		"q/b.go": "package q\n\n" + branchy("B", 6),
	})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{filepath.Join(dir, "q")}})
	require.NoError(t, err)
	require.NotEmpty(t, res.Findings)
	assert.Equal(t, "q/b.go", res.Findings[0].File)
	assert.Equal(t, []string{"B"}, funcsOf(res.Findings))
}

// echoModel answers every question with one naming finding.
type echoModel struct{ asked []string }

func (m *echoModel) Model() string { return "echo" }

func (m *echoModel) Complete(_ context.Context, _, user string) (string, error) {
	m.asked = append(m.asked, user)
	return `{"findings":[{"rule":"llm-naming","line":3,"message":"say what it returns"}]}`, nil
}

func TestSlowPathAsksAboutTouchedFunctions(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 2)})
	writeFiles(t, dir, map[string]string{"p/a.go": "package p\n\n" + branchy("Old", 2) + branchy("Fresh", 2)})
	cache, err := llm.NewCache(t.TempDir())
	require.NoError(t, err)
	m := &echoModel{}
	opts := Options{Root: dir, Paths: []string{dir}, DiffRef: "main", LLM: llm.NewRunner(m, cache, 5)}

	res, err := Run(t.Context(), config.Default(), opts)
	require.NoError(t, err)
	require.Len(t, m.asked, 1, "only Fresh was touched, and only the review check applies")
	assert.Contains(t, m.asked[0], "func Fresh(x int) {")
	require.Len(t, res.New, 1)
	assert.Equal(t, model.RuleLLMNaming, res.New[0].Rule)
	assert.Empty(t, res.Failing(), "llm findings are report-only")
	assert.Zero(t, res.NewDebt, "and cost nothing")
	assert.Contains(t, res.Notes[0], "llm: 1 calls to echo")
}

func TestTestFileFindingsAreReportOnly(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a_test.go": "package p\n\n" + branchy("Old", 6)})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}})
	require.NoError(t, err)
	var cognitive []model.Finding
	for _, f := range res.Findings {
		if f.Rule == model.RuleCognitive {
			cognitive = append(cognitive, f)
		}
	}
	require.Len(t, cognitive, 1, "tests are checked")
	assert.True(t, cognitive[0].ReportOnly)
	for _, f := range res.Failing() {
		assert.NotEqual(t, model.RuleCognitive, f.Rule, "a test's complexity does not fail the run yet")
	}
}

func TestUnparsedBaseIsNoted(t *testing.T) {
	dir := gitRepo(t, map[string]string{"p/a.go": "package p\n\nfunc broken( {\n"})
	writeFiles(t, dir, map[string]string{"p/a.go": "package p\n\n" + branchy("Fixed", 6)})
	res, err := Run(t.Context(), config.Default(), Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.Len(t, res.Notes, 1)
	assert.Contains(t, res.Notes[0], "p/a.go: the base version does not parse, so all its findings count as new")
	assert.Equal(t, []string{"Fixed"}, funcsOf(res.New))
}

func TestMagicStringsRatchetTracksTheAddedUse(t *testing.T) {
	const base = `package p

const statusDraft = "draft"

func report() {
	println("draft")
	println("draft")
	println("stable", "stable", "stable")
}
`
	dir := gitRepo(t, map[string]string{"p/a.go": base})
	cfg := config.Default()
	cfg.Rules.MagicStrings.ReportOnly = false
	writeFiles(t, dir, map[string]string{
		"p/a.go": base + "\nfunc export() { println(\"draft\") }\n",
	})
	res, err := Run(t.Context(), cfg, Options{Root: dir, Paths: []string{dir}, DiffRef: "main"})
	require.NoError(t, err)
	require.Len(t, res.Failing(), 1)
	fd := res.Failing()[0]
	assert.Equal(t, model.RuleMagicStrings, fd.Rule)
	assert.Equal(t, 3, fd.Value)
	assert.Contains(t, fd.Message, "statusDraft")
	assert.Equal(t, 6, fd.Line)
	assert.Equal(t, 11, fd.EndLine)
}
