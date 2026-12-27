package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"mvdan.cc/sh/v3/syntax"

	"codequality/config"
	"codequality/model"
)

func TestCognitive(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"plain commands", "a\nb | c\n", 0},
		{"if", "if a; then b; fi", 1},
		{"if elif else", "if a; then b; elif c; then d; else e; fi", 3},
		{"if in loop adds nesting", "for x in y; do if a; then b; fi; done", 3},
		{"while", "while a; do b; done", 1},
		{"case counts once", "case $x in a) b ;; c) d ;; esac", 1},
		{"like operators count once", "a && b && c", 1},
		{"each operator change counts", "a && b || c && d", 3},
		{"guard with exit", "cd x || exit 1", 0},
		{"guard with block", "cd x || { echo no >&2; exit 1; }", 0},
		{"guard with die helper", "cd x || die 'no dir'", 0},
		{"guard with the house logFatal helper", "cd x || logFatal 'no dir'", 0},
		{"or without guard", "a || b", 1},
		{"chain then guard", "a && b || exit 1", 1},
	}
	c := newChecker(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &cognitive{checker: c}
			w.list(parseStmts(t, tt.src), 0)
			assert.Equal(t, tt.want, w.total)
		})
	}
}

func parseStmts(t *testing.T, src string) []*syntax.Stmt {
	t.Helper()
	f, err := syntax.NewParser(syntax.KeepComments(true)).Parse(strings.NewReader(src), "t.sh")
	require.NoError(t, err)
	return f.Stmts
}

func newChecker(t *testing.T) *Checker {
	t.Helper()
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	return New(&cfg.Shell)
}

func TestMaxDepth(t *testing.T) {
	tests := []struct {
		src  string
		want int
	}{
		{"a", 0},
		{"if a; then b; fi", 1},
		{"if a; then b; elif c; then if d; then e; fi; fi", 2},
		{"for x in y; do while a; do case $x in a) if b; then c; fi ;; esac; done; done", 4},
		{"{ if a; then b; fi; }", 1},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, maxDepth(parseStmts(t, tt.src)), tt.src)
	}
}

func TestCountStmts(t *testing.T) {
	tests := []struct {
		src  string
		want int
	}{
		{"a\nb\nc", 3},
		{"if a; then b; c; fi", 3},
		{"a && b", 2},
		{"cd x || exit 1", 1},
		{"{ a; b; }", 2},
		{"x=$(a | b)", 1},
	}
	c := newChecker(t)
	for _, tt := range tests {
		assert.Equal(t, tt.want, c.countStmts(parseStmts(t, tt.src)), tt.src)
	}
}

func TestIsCode(t *testing.T) {
	tests := []struct {
		text []string
		want bool
	}{
		{[]string{" install the tools first"}, false},
		{[]string{" echo the value back"}, false},
		{[]string{" it's fine"}, false},
		{[]string{" foo -> bar"}, false},
		{[]string{" shellcheck disable=SC2086"}, false},
		{[]string{` rm -rf "$dir"`}, true},
		{[]string{" exit 1"}, true},
		{[]string{` if [[ -n $x ]]; then`, `   echo "$x"`, ` fi`}, true},
		{[]string{" name=value"}, true},
		{[]string{" local dir"}, true},
		{[]string{" make build | tee log"}, true},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, isCode(tt.text), strings.Join(tt.text, "\\n"))
	}
}

func TestShellShebang(t *testing.T) {
	tests := map[string]bool{
		"#!/bin/bash\n":          true,
		"#!/usr/bin/env bash\n":  true,
		"#!/bin/sh -e\n":         true,
		"#!/usr/bin/env python3": false,
		"echo hi":                false,
		"":                       false,
	}
	for line, want := range tests {
		assert.Equal(t, want, shellShebang(line), line)
	}
}

func TestFind(t *testing.T) {
	root := writeScripts(t, map[string]string{
		"tools/run":            "#!/usr/bin/env bash\necho hi\n",
		"tools/lib.sh":         "f() { :; }\n",
		"tools/notes.txt":      "#!/bin/bash\n",
		"tools/tool.py":        "#!/usr/bin/env python3\n",
		"node_modules/x/a.sh":  "echo\n",
		"skip/me.sh":           "echo\n",
		"tools/tests/t.bats":   "@test x { true; }\n",
		"tools/plain-no-shell": "hello\n",
	})
	got, err := Find(root, []string{root}, func(rel string) bool { return strings.HasPrefix(rel, "skip/") })
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"tools/run", "tools/lib.sh", "tools/tests/t.bats"}, got)
}

// writeScripts creates files under a temp root and returns it.
func writeScripts(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for rel, src := range files {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(src), 0o755))
	}
	return root
}

func TestFindUnreadableScript(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, which can read any file")
	}
	root := writeScripts(t, map[string]string{
		"tools/lib.sh": "f() { :; }\n",
		"tools/locked": "#!/bin/bash\necho hi\n",
	})
	locked := filepath.Join(root, "tools", "locked")
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	_, err := Find(root, []string{root}, func(rel string) bool { return false })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tools/locked")
}

func TestFindNoTrailingNewline(t *testing.T) {
	root := writeScripts(t, map[string]string{"tools/one": "#!/bin/bash"})
	got, err := Find(root, []string{root}, func(rel string) bool { return false })
	require.NoError(t, err)
	assert.Equal(t, []string{"tools/one"}, got)
}

func TestFindAbsoluteTarget(t *testing.T) {
	root := writeScripts(t, map[string]string{"tools/lib.sh": "f() { :; }\n"})
	outside, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	target := filepath.Join(outside, "probe.sh")
	require.NoError(t, os.WriteFile(target, []byte("#!/bin/bash\necho hi\n"), 0o755))
	got, err := Find(root, []string{target}, func(rel string) bool { return false })
	require.NoError(t, err)
	assert.Equal(t, []string{target}, got)
	// An absolute target is read as it is, not joined onto the root.
	s, err := Parse(root, target)
	require.NoError(t, err)
	assert.Equal(t, "#!/bin/bash\necho hi\n", string(s.Src))
}

func TestFormatChanged(t *testing.T) {
	root := writeScripts(t, map[string]string{
		"ok.sh":  "#!/bin/bash\nmain() {\n  echo hi\n}\nmain \"$@\"\n",
		"bad.sh": "#!/bin/bash\nmain() {\n        echo hi\n}\nmain \"$@\"\n",
	})
	c := newChecker(t)
	ok, err := Parse(root, "ok.sh")
	require.NoError(t, err)
	bad, err := Parse(root, "bad.sh")
	require.NoError(t, err)
	assert.Equal(t, 0, c.format.changed(ok))
	assert.Equal(t, 1, c.format.changed(bad))
}

func TestFuncAt(t *testing.T) {
	root := writeScripts(t, map[string]string{"a.sh": "#!/bin/bash\nx=1\nf() {\n  g() {\n    echo\n  }\n}\nf\n"})
	s, err := Parse(root, "a.sh")
	require.NoError(t, err)
	assert.Equal(t, "g", s.FuncAt(5))
	assert.Equal(t, "f", s.FuncAt(3))
	assert.Equal(t, topLevel, s.FuncAt(2))
}

func TestRunRules(t *testing.T) {
	root := writeScripts(t, map[string]string{
		"long.sh":  longFunc(45),
		"dead.sh":  "#!/bin/bash\n\nmain() {\n  echo hi\n}\n\n# rm -rf /tmp/x\nmain \"$@\"\n",
		"broken":   "#!/bin/bash\nif true; then\n",
		"zsh-safe": "#!/bin/bash\nself=\"${BASH_SOURCE[0]:-${(%):-%x}}\"\necho \"$self\"\n",
		"clean.sh": "#!/bin/bash\n\nmain() {\n  echo hi\n}\n\nmain \"$@\"\n",
	})
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	cfg.Shell.Rules.ShellCheck.Enabled = false
	cfg.Shell.Rules.Dupl.Enabled = false
	res, err := New(&cfg.Shell).check(root, "", []string{"long.sh", "dead.sh", "broken", "zsh-safe", "clean.sh"})
	require.NoError(t, err)
	assert.Equal(t, 3, res.scripts)
	byFile := map[string][]string{}
	for _, f := range res.findings {
		byFile[f.File] = append(byFile[f.File], f.Rule)
	}
	assert.ElementsMatch(t, []string{model.RuleFunlen, model.RuleMagicStrings}, byFile["long.sh"])
	assert.Equal(t, []string{model.RuleCommentedCode}, byFile["dead.sh"])
	assert.Equal(t, []string{model.RuleParse}, byFile["broken"])
	assert.Equal(t, []string{model.RuleUnanalyzed}, byFile["zsh-safe"])
	for _, f := range res.findings {
		if f.Rule == model.RuleUnanalyzed {
			assert.Equal(t, 2, f.Line, "the line the parser names")
		}
	}
	assert.Empty(t, byFile["clean.sh"])
}

// longFunc has n echo statements in one function.
func longFunc(n int) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\nset -euo pipefail\n\nbig() {\n")
	for range n {
		b.WriteString("  echo line\n")
	}
	b.WriteString("}\n\nbig\n")
	return b.String()
}

func TestRunShellcheck(t *testing.T) {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		t.Skip("shellcheck is not installed or not on PATH")
	}
	root := writeScripts(t, map[string]string{"q.sh": "#!/bin/bash\n\nmain() {\n  local f=$1\n  rm $f\n}\n\nmain \"$@\"\n"})
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	cfg.Shell.Rules.Dupl.Enabled = false
	res, err := New(&cfg.Shell).check(root, "", []string{"q.sh"})
	require.NoError(t, err)
	require.Contains(t, rulesOf(res.findings), model.RuleShellCheck)
	for _, f := range res.findings {
		if f.Rule == model.RuleShellCheck {
			assert.Equal(t, "main", f.Func)
			assert.Contains(t, f.Message, "SC2086")
		}
	}
}

func rulesOf(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

func TestShellcheckMissingIsAnError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := writeScripts(t, map[string]string{"a.sh": "#!/bin/bash\necho hi\n"})
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	cfg.Shell.Rules.Dupl.Enabled = false
	_, err = New(&cfg.Shell).check(root, "", []string{"a.sh"})
	assert.ErrorIs(t, err, ErrNoShellcheck)
}
