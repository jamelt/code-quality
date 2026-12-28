package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
)

func TestRunWritesReportsAndBaseline(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A")})
	out := t.TempDir()
	f := flags{
		root: dir, paths: []string{dir}, top: 5,
		jsonOut: filepath.Join(out, "r.json"), mdOut: filepath.Join(out, "r.md"),
		writeBaseline: filepath.Join(out, "b.json"),
	}
	var buf bytes.Buffer
	failed, err := run(f, &buf)
	require.NoError(t, err)
	assert.False(t, failed, "a full report does not fail without -fail")
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 2 findings in 1 files")

	var rep struct{ Findings []json.RawMessage }
	data, err := os.ReadFile(f.jsonOut)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &rep))
	assert.Len(t, rep.Findings, 2)
	assert.FileExists(t, f.mdOut)

	f.failOnAny = true
	failed, err = run(f, &buf)
	require.NoError(t, err)
	assert.True(t, failed)
}

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for rel, body := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644))
	}
	return dir
}

func deepFunc(name string) string {
	return fmt.Sprintf("func %s(x int) {\n%s%s}\n", name,
		strings.Repeat("if x > 0 {\n", 6), strings.Repeat("}\n", 6))
}

func TestRunBaselineRatchetFailsOnNewDebt(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A")})
	base := filepath.Join(t.TempDir(), "b.json")
	_, err := run(flags{root: dir, paths: []string{dir}, writeBaseline: base}, &bytes.Buffer{})
	require.NoError(t, err)

	var buf bytes.Buffer
	failed, err := run(flags{root: dir, paths: []string{dir}, baseline: base}, &buf)
	require.NoError(t, err)
	assert.False(t, failed)
	assert.Contains(t, buf.String(), "CODEQUALITY PASS")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "p/b.go"), []byte("package p\n\n"+deepFunc("B")), 0o644))
	failed, err = run(flags{root: dir, paths: []string{dir}, baseline: base}, &buf)
	require.NoError(t, err)
	assert.True(t, failed)
	assert.Contains(t, buf.String(), "CODEQUALITY FAIL 2 new or worse findings")
}

func TestRunRejectsBothRatchets(t *testing.T) {
	_, err := run(flags{diff: "main", baseline: "b.json", paths: []string{"."}}, &bytes.Buffer{})
	assert.ErrorContains(t, err, "alternatives")
}

func TestCommandTakesConfigAndPatterns(t *testing.T) {
	dir := tree(t, map[string]string{
		"q.yml":  "rules:\n  gocognit:\n    enabled: false\n  nestif:\n    enabled: false\n",
		"p/a.go": "package p\n\n" + deepFunc("A"),
	})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"go", "--root", dir, "--config", filepath.Join(dir, "q.yml"), filepath.Join(dir, "p") + "/..."})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 0 findings in 1 files", "the config turned the rules off")
}

func TestExampleConfigParses(t *testing.T) {
	cfg, err := exampleConfig(t)
	require.NoError(t, err)
	require.NotEmpty(t, cfg.Rules.Imports.Deny)
	assert.Equal(t, "github.com/spf13/cobra", cfg.Rules.Imports.Deny[0].Pkg)
	assert.True(t, cfg.Excluded("src/go/x/mocks/m.go"))
	assert.Equal(t, "locales/en.yml", cfg.I18N.Catalog)
	assert.True(t, cfg.I18N.Rules.MsgID.Enabled)
	assert.Equal(t, 4, cfg.I18N.Rules.MsgID.PhraseWords)
	assert.Equal(t, 5.0, cfg.I18N.Rules.MsgID.Minutes)
}

// exampleConfig loads the monorepo example settings from examples/.
func exampleConfig(t *testing.T) (*config.Config, error) {
	t.Helper()
	return config.Load(filepath.Join("..", "..", "examples", "go-vue-monorepo.codequality.yml"))
}

func TestCommandFailsWithErrFailed(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A")})
	cmd := newCommand(&bytes.Buffer{})
	cmd.SetArgs([]string{"--root", dir, "--fail", "go", dir})
	assert.ErrorIs(t, cmd.Execute(), errFailed)
}

func TestI18NCommandReportsTheCatalogue(t *testing.T) {
	dir := tree(t, map[string]string{
		"q.yml":         "i18n:\n  catalog: locale/en.yml\n",
		"locale/en.yml": "yes: Yes\nsetting_account: Account\nanswer_yes: \"yes\"\n",
	})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--root", dir, "--config", filepath.Join(dir, "q.yml"), "i18n"})
	require.NoError(t, cmd.Execute())
	out := buf.String()
	assert.Contains(t, out, "CODEQUALITY REPORT 2 findings in 1 files")
	assert.Contains(t, out, "answer_yes repeats the text of yes")
	assert.Contains(t, out, "its ID must be account")
}

func TestI18NDiffRatchetsOnlyAddedIDs(t *testing.T) {
	base := "yes: Yes\nsetting_account: Account\n"
	head := base + "answer_yes: \"yes\"\n"
	dir := gitI18NRepo(t, base)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "locale/en.yml"), []byte(head), 0o644))

	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--root", dir, "--diff", "main", "--config", filepath.Join(dir, "q.yml"), "i18n"})
	assert.ErrorIs(t, cmd.Execute(), errFailed, "the new ID must fail the ratchet run")
	out := buf.String()
	assert.Contains(t, out, "CODEQUALITY FAIL 1 new or worse findings (msgid 1)")
	assert.Contains(t, out, "answer_yes repeats the text of yes")
}

// gitI18NRepo is a throwaway repository whose base commit holds the i18n
// fixture; q.yml points the built-in command at the test's catalogue.
func gitI18NRepo(t *testing.T, catalog string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for rel, body := range map[string]string{"q.yml": "i18n:\n  catalog: locale/en.yml\n", "locale/en.yml": catalog} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644))
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

func TestExampleConfigExemptsParsingFromNamedResults(t *testing.T) {
	cfg, err := exampleConfig(t)
	require.NoError(t, err)
	assert.False(t, cfg.Rules.NamedResults.Applies("src/go/parsing/csv/reader.go"))
	assert.True(t, cfg.Rules.NamedResults.Applies("src/go/service/x.go"))
}

func TestRootWithoutSubcommandShowsHelp(t *testing.T) {
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetOut(&buf)
	cmd.SetArgs(nil)
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "go          Check Go code")
}

func TestLLMWithoutABackendIsSkippedWithANote(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no opencode
	t.Setenv("CODEQUALITY_LLM_URL", "")
	t.Setenv("CODEQUALITY_LLM_MODEL", "")
	dir := tree(t, map[string]string{"p/a.go": "package p\n"})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	// Forced to opencode, which is not on PATH: the built-in endpoint is
	// never contacted from a test.
	cmd.SetArgs([]string{"--root", dir, "--llm", "--llm-backend", "opencode", "go", dir})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "llm: skipped: opencode is not installed")
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 0 findings")
}

func TestDefaultProfileHasNoModel(t *testing.T) {
	cfg, err := loadProfile("default")
	require.NoError(t, err)
	assert.Equal(t, "auto", cfg.LLM.Provider)
	assert.Equal(t, "", cfg.LLM.URL)
	assert.Equal(t, "", cfg.LLM.Model)
	assert.Equal(t, "plan", cfg.LLM.OpencodeAgent)
	assert.Empty(t, cfg.Rules.Imports.Deny, "house import rules live in examples, not the default")
	assert.Equal(t, "", cfg.Frontend.Rules.BlockLang.Template, "any template language")
	assert.Equal(t, "mine", firstSet("mine", cfg.LLM.Model), "a flag or environment value wins")
}

func TestLLMBackendMustBeKnown(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n"})
	cmd := newCommand(&bytes.Buffer{})
	cmd.SetArgs([]string{"--root", dir, "--llm", "--llm-backend", "magic", "go", dir})
	assert.ErrorContains(t, cmd.Execute(), `unknown llm provider "magic"`)
}

func TestExampleConfigSkipsCopiedThirdPartyCode(t *testing.T) {
	cfg, err := exampleConfig(t)
	require.NoError(t, err)
	assert.True(t, cfg.Excluded("src/go/third_party/lib/a.go"))
	assert.True(t, cfg.Excluded("src/go/api/v1/api.pb.go"))
	assert.False(t, cfg.Excluded("src/go/api/v1/api.go"))
}

func TestBashCommandChecksScripts(t *testing.T) {
	long := "#!/bin/bash\n\nbig() {\n" + strings.Repeat("  echo line\n", 45) + "}\n\nbig\n"
	dir := tree(t, map[string]string{
		"q.yml":         "shell:\n  rules:\n    shellcheck:\n      enabled: false\n    dupl:\n      enabled: false\n",
		"tools/run":     long,
		"tools/note.md": "#!/bin/bash\n",
	})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--root", dir, "--config", filepath.Join(dir, "q.yml"), "--fail", "sh", filepath.Join(dir, "tools")})
	assert.ErrorIs(t, cmd.Execute(), errFailed)
	assert.Contains(t, buf.String(), "45 statements (> 40)")
	assert.Contains(t, buf.String(), "in 1 files", "only the script counts")
}

func TestExampleConfigHasTheShellBlock(t *testing.T) {
	cfg, err := exampleConfig(t)
	require.NoError(t, err)
	assert.Contains(t, cfg.Shell.Guards, "die")
	assert.Equal(t, 2, cfg.Shell.Shfmt.Indent)
	assert.True(t, cfg.Shell.Rules.TopLevel.ReportOnly)
	assert.Equal(t, 40, cfg.Shell.Rules.Funlen.Statements)
}

func TestErrorVerdictIsTheLastLine(t *testing.T) {
	var out bytes.Buffer
	printError(&out, errors.New("eslint runner: boom\n  at x.mjs:1\nNode.js v24"))
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	assert.Equal(t, "CODEQUALITY ERROR eslint runner: boom revision=unknown", lines[len(lines)-1])
	assert.Contains(t, out.String(), "at x.mjs:1")
}
