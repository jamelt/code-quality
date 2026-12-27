package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
	"codequality/source"
)

func TestDuplicatesAcrossFiles(t *testing.T) {
	files := loadTree(t, map[string]string{
		"a/a.go":      "package a\n\n" + copied("A"),
		"b/b.go":      "package b\n\n" + copied("B"),
		"b/b_test.go": "package b\n\n" + copied("C"),
	})
	cfg := defaults(t)
	cfg.Rules.Dupl.Tests = false
	fs, err := Duplicates(files, &cfg.Rules.Dupl)
	require.NoError(t, err)
	require.Len(t, fs, 2, "tests are left out when the rule's tests are off")
	assert.Equal(t, "a/a.go", fs[0].File)
	assert.Equal(t, "A", fs[0].Func)
	assert.Contains(t, fs[0].Message, "b/b.go:")
	assert.Equal(t, model.RuleDuplicate, fs[1].Rule)

	cfg.Rules.Dupl.Enabled = false
	fs, err = Duplicates(files, &cfg.Rules.Dupl)
	require.NoError(t, err)
	assert.Empty(t, fs)
}

// copied is a function long enough for dupl's 80-token threshold.
func copied(name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(xs []int) int {\n\ttotal := 0\n", name)
	for i := range 6 {
		fmt.Fprintf(&b, "\tif len(xs) > %d && xs[%d] > 0 {\n\t\ttotal += xs[%d] * %d\n\t}\n", i, i, i, i+1)
	}
	b.WriteString("\treturn total\n}\n")
	return b.String()
}

// loadTree writes files under a temp root and parses them.
func loadTree(t *testing.T, files map[string]string) []*source.File {
	t.Helper()
	root, err := source.Resolve(t.TempDir())
	require.NoError(t, err)
	var paths []string
	for rel, body := range files {
		p := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
		if strings.HasSuffix(rel, ".go") {
			paths = append(paths, p)
		}
	}
	parsed, err := source.Parse(root, paths)
	require.NoError(t, err)
	return parsed
}

func TestDeadcodeFindsUnreachableFunctions(t *testing.T) {
	files := loadTree(t, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		"main.go":       "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() { lib.Used() }\n",
		"lib/lib.go":    "package lib\n\nfunc Used() { helper() }\n\nfunc helper() {}\n\nfunc Unused() {\n\thelper()\n}\n",
		"lib/x_test.go": "package lib\n\nfunc testOnly() {}\n",
	})
	cfg := defaults(t)
	cfg.Rules.Deadcode.Enabled = true
	fs, err := Deadcode(files, &cfg.Rules.Deadcode)
	require.NoError(t, err)
	require.Len(t, fs, 1)
	assert.Equal(t, "lib/lib.go", fs[0].File)
	assert.Equal(t, "Unused", fs[0].Func)
	assert.Equal(t, 3, fs[0].Value, "value is the function's length in lines")
}

func TestDeadcodeSkipsLibrariesWithoutMain(t *testing.T) {
	files := loadTree(t, map[string]string{
		"go.mod":     "module example.com/m\n\ngo 1.22\n",
		"lib/lib.go": "package lib\n\nfunc Unused() {}\n",
	})
	cfg := defaults(t)
	cfg.Rules.Deadcode.Enabled = true
	fs, err := Deadcode(files, &cfg.Rules.Deadcode)
	require.NoError(t, err)
	assert.Empty(t, fs)
}
