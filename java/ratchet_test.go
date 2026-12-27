package java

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
	"codequality/ratchet"
)

// longClass is a class whose methods have the given numbers of statements.
func longClass(name string, methods ...any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "class %s {\n", name)
	for i := 0; i < len(methods); i += 2 {
		fmt.Fprintf(&b, "    void %s() {\n%s    }\n", methods[i], strings.Repeat("        g(\"x\");\n", methods[i+1].(int)))
	}
	b.WriteString("}\n")
	return b.String()
}

// committed is a repository whose base commit, on main, holds files.
func committed(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := repo(t, files)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

// ratcheted runs with short methods allowed only 8 statements.
func ratcheted(t *testing.T, opts Options) []string {
	t.Helper()
	pmd(t)
	cfg, err := config.Parse([]byte("java: {rules: {funlen: {statements: 8}}}"), "x")
	require.NoError(t, err)
	res, err := Run(context.Background(), cfg, opts)
	require.NoError(t, err)
	var out []string
	for _, f := range res.New {
		out = append(out, f.Rule+" "+f.Func)
	}
	return append(out, res.Notes...)
}

func TestDiffKeepsOnlyNewOrWorse(t *testing.T) {
	dir := committed(t, map[string]string{"A.java": longClass("A", "old", 12, "grows", 12)})
	after := strings.Replace(longClass("A", "old", 12, "grows", 15, "fresh", 12), `g("x")`, `g("edited")`, 1)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "A.java"), []byte(after), 0o644))
	assert.ElementsMatch(t, []string{"funlen A.grows", "funlen A.fresh"}, ratcheted(t, Options{Root: dir, DiffRef: "main"}))
}

func TestARenamedClassKeepsItsDebt(t *testing.T) {
	dir := committed(t, map[string]string{"a/Foo.java": longClass("Foo", "old", 20)})
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "b"), 0o755))
	git(t, dir, "mv", "a/Foo.java", "b/Bar.java")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b/Bar.java"), []byte(longClass("Bar", "old", 20)), 0o644))
	assert.Empty(t, ratcheted(t, Options{Root: dir, DiffRef: "main"}))
}

func TestAnUnparsableBaseIsNoted(t *testing.T) {
	dir := committed(t, map[string]string{"A.java": "class A {\n"})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "A.java"), []byte(longClass("A", "old", 12)), 0o644))
	got := ratcheted(t, Options{Root: dir, DiffRef: "main"})
	require.Len(t, got, 2)
	assert.Equal(t, "funlen A.old", got[0])
	assert.Contains(t, got[1], "A.java: the base version does not parse, so all its findings count as new")
}

func TestBaselineAcceptsTodaysDebt(t *testing.T) {
	pmd(t)
	cfg, err := config.Parse([]byte("java: {rules: {funlen: {statements: 8}}}"), "x")
	require.NoError(t, err)
	dir := repo(t, map[string]string{"A.java": longClass("A", "old", 12)})
	res, err := Run(context.Background(), cfg, Options{Root: dir})
	require.NoError(t, err)
	file := filepath.Join(t.TempDir(), "base.json")
	require.NoError(t, ratchet.Write(file, res.Findings))
	assert.Empty(t, ratcheted(t, Options{Root: dir, Baseline: file}))
}
