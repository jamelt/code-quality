package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codequality/java"
	"codequality/rust"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoSettingsFileIsUsed(t *testing.T) {
	dir := tree(t, map[string]string{
		".codequality.yml": "rules:\n  gocognit:\n    enabled: false\n  nestif:\n    enabled: false\n",
		"p/a.go":           "package p\n\n" + deepFunc("A"),
	})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "go"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 0 findings in 1 files", "the repository's settings turned the rules off")

	buf.Reset()
	cmd = newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "--profile", "default", "go"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 2 findings in 1 files", "--profile wins over the repository's file")
}

func TestUnknownProfileIsAnError(t *testing.T) {
	cmd := newCommand(&bytes.Buffer{})
	cmd.SetArgs([]string{"--repo", t.TempDir(), "--profile", "nope", "go"})
	assert.ErrorContains(t, cmd.Execute(), `unknown profile "nope": use default`)
}

func TestRepoResolvesPathsAgainstTheRepository(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A"), "q/b.go": "package q\n"})
	t.Chdir(t.TempDir())
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "go", "q/..."})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT 0 findings in 1 files", "q/... is the repository's q, not the working directory's")
}

func TestCheckRunsTheCheckersThatApply(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A"), "README": "hi\n"})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "check"})
	require.NoError(t, cmd.Execute())
	out := buf.String()
	assert.Contains(t, out, "== code-quality go")
	assert.NotContains(t, out, "== code-quality bash", "no shell scripts")
	assert.NotContains(t, out, "== code-quality web", "no frontend.projects")
	assert.Contains(t, out, "CODEQUALITY REPORT 2 findings in 1 files")
	assert.True(t, bytes.HasSuffix(buf.Bytes(), []byte("CODEQUALITY REPORT check: go revision=unknown\n")))
}

func TestCheckFailsWhenACheckerFails(t *testing.T) {
	dir := tree(t, map[string]string{"p/a.go": "package p\n\n" + deepFunc("A")})
	base := filepath.Join(t.TempDir(), "b.json")
	empty := tree(t, map[string]string{"p/a.go": "package p\n"})
	_, err := run(flags{root: empty, paths: []string{empty}, writeBaseline: base}, &bytes.Buffer{})
	require.NoError(t, err)
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "--baseline", base, "check"})
	assert.ErrorIs(t, cmd.Execute(), errFailed)
	assert.Contains(t, buf.String(), "CODEQUALITY FAIL check: go failed (of go) revision=unknown\n")
}

func TestCheckWithNothingToCheck(t *testing.T) {
	dir := tree(t, map[string]string{"notes.txt": "x\n"})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "check"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "CODEQUALITY REPORT check: nothing to check")
}

func TestAPIKeyComesFromAFileOrTheEnvironment(t *testing.T) {
	t.Setenv("CQ_TEST_KEY", "from-env")
	key, err := apiKeyFor(t, "", "CQ_TEST_KEY")
	require.NoError(t, err)
	assert.Equal(t, "from-env", key)

	file := filepath.Join(t.TempDir(), "key")
	require.NoError(t, os.WriteFile(file, []byte("from-file\n"), 0o600))
	key, err = apiKeyFor(t, file, "CQ_TEST_KEY")
	require.NoError(t, err)
	assert.Equal(t, "from-file", key, "the file wins and is trimmed")

	_, err = apiKeyFor(t, filepath.Join(t.TempDir(), "missing"), "")
	assert.ErrorContains(t, err, "llm.api-key-file")
}

func apiKeyFor(t *testing.T, file, env string) (string, error) {
	t.Helper()
	cfg, err := loadProfile("default")
	require.NoError(t, err)
	cfg.LLM.APIKeyFile, cfg.LLM.APIKeyEnv = file, env
	return apiKey(cfg.LLM)
}

func TestCheckJSONHoldsEveryCheckersFindings(t *testing.T) {
	long := "#!/bin/bash\n\nbig() {\n" + strings.Repeat("  echo line\n", 45) + "}\n\nbig\n"
	dir := tree(t, map[string]string{
		"q.yml":     "shell:\n  rules:\n    shellcheck:\n      enabled: false\n    dupl:\n      enabled: false\n",
		"p/a.go":    "package p\n\n" + deepFunc("A"),
		"tools/run": long,
	})
	out := filepath.Join(t.TempDir(), "r.json")
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--repo", dir, "--config", filepath.Join(dir, "q.yml"), "--json", out, "check"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, buf.String(), "== code-quality bash")

	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	var rep struct {
		Findings []struct{ File string } `json:"findings"`
	}
	require.NoError(t, json.Unmarshal(raw, &rep))
	files := map[string]bool{}
	for _, f := range rep.Findings {
		files[f.File] = true
	}
	assert.True(t, files["p/a.go"], "the go checker's findings are in the JSON")
	assert.True(t, files["tools/run"], "the bash checker's findings are in the JSON too, not only the last checker's")
}

func TestCheckRunsJavaWhenJavaFilesExist(t *testing.T) {
	if _, err := java.FindJDK(context.Background()); err != nil {
		t.Skip(err)
	}
	dir := tree(t, map[string]string{
		"q.yml":  "java: {rules: {gocognit: {enabled: false}, dupl: {enabled: false}}}\n",
		"A.java": "class A { void f(int a, int b, int c, int d) {} }\n",
	})
	var buf bytes.Buffer
	cmd := newCommand(&buf)
	cmd.SetArgs([]string{"--root", dir, "--config", filepath.Join(dir, "q.yml"), "--fail", "check"})
	assert.ErrorIs(t, cmd.Execute(), errFailed)
	assert.Contains(t, buf.String(), "== code-quality java")
	assert.Contains(t, buf.String(), "CODEQUALITY FAIL check: java failed (of java)")
}

func TestRustCommandAndCombinedBaseline(t *testing.T) {
	dir := tree(t, map[string]string{
		".codequality.yml": "rust: {rules: {dupl: {enabled: false}}}\n",
		"pkg/a.go":         "package pkg\n\n" + deepFunc("A"),
		"src/lib.rs":       "fn decode(a: u8, b: u8, c: u8, d: u8) {}\n",
		"other/a.rs":       "fn clean() {}\n",
	})
	if _, err := rust.FindHelper(dir); err != nil {
		t.Skip(err)
	}
	execute := func(args ...string) (string, error) {
		var output bytes.Buffer
		cmd := newCommand(&output)
		cmd.SetArgs(append([]string{"--repo", dir}, args...))
		err := cmd.Execute()
		return output.String(), err
	}
	scoped, err := execute("rust", "src")
	require.NoError(t, err)
	assert.Contains(t, scoped, "CODEQUALITY REPORT 1 findings in 1 files")

	outputs := t.TempDir()
	jsonName := filepath.Join(outputs, "report.json")
	mdName := filepath.Join(outputs, "report.md")
	baseline := filepath.Join(outputs, "baseline.json")
	report, err := execute("--write-baseline", baseline, "--json", jsonName, "--md", mdName, "check")
	require.NoError(t, err)
	assert.Contains(t, report, "CODEQUALITY REPORT check: go, rust")
	for _, name := range []string{jsonName, mdName} {
		raw, err := os.ReadFile(name)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "src/lib.rs")
		assert.Contains(t, string(raw), "pkg/a.go")
	}

	pass, err := execute("--baseline", baseline, "check")
	require.NoError(t, err)
	assert.Contains(t, pass, "CODEQUALITY PASS check: go, rust")
	file := filepath.Join(dir, "src/lib.rs")
	require.NoError(t, os.WriteFile(file, []byte("fn decode(a: u8, b: u8, c: u8, d: u8, e: u8) {}\n"), 0o600))
	fail, err := execute("--baseline", baseline, "check")
	assert.ErrorIs(t, err, errFailed)
	assert.Contains(t, fail, "CODEQUALITY FAIL check: rust failed (of go, rust)")
}
