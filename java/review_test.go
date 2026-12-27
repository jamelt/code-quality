package java

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/measured"
)

// latin1 is two bytes that are not UTF-8.
const latin1 = "/* \xc4\xd6 */ "

func TestScoresSurviveBytesThatAreNotUTF8(t *testing.T) {
	root := repo(t, map[string]string{
		"L.java": "class L {\n" + latin1 + "void f() { " + deep + " }\n}\n",
		"S.java": "class S {\n" + latin1 + "static { " + deep + " }\n}\n",
	})
	got := scored(pmdOnly(t, root, low))
	assert.Equal(t, 6, got["L.f"])
	assert.Equal(t, 6, got["S.static"])
}

func TestAMethodAfterARewriteOnItsLineIsScored(t *testing.T) {
	root := repo(t, map[string]string{"T.java": "class T {\n" +
		"record R(int a) { R { if (a > 0) {} } static void s() { " + deep + " } }\n}\n"})
	assert.Equal(t, 6, scored(pmdOnly(t, root, low))["T.R.s"])
}

func TestAViolationInNoFunctionIsAnError(t *testing.T) {
	run := &toolRun{checker: &checker{cfg: config.Default()}}
	fm := &FileMeasure{Facts: measured.Facts{File: "A.java", Functions: []measured.Function{{Qualname: "A.f", Line: 2, Start: 2, End: 4}}}}
	_, _, err := run.ruleFinding(fm, pmdViolation{Line: 9, Column: 1, Rule: "CognitiveComplexity", Message: "x"})
	assert.ErrorContains(t, err, "A.java:9")
	_, ok, err := run.ruleFinding(fm, pmdViolation{Line: 3, Column: 1, Rule: "CognitiveComplexity", Message: "x"})
	require.NoError(t, err, "inside A.f: an anonymous or local class, which A.f counts")
	assert.False(t, ok)
}

func TestBlockLambdasHeldByFieldsAreFunctions(t *testing.T) {
	src := "class T {\n" +
		"static final Runnable FIELD = () -> { " + deep + " };\n" +
		"Object table = Map.of(\"a\", (x, y) -> { " + deep + " }, \"b\", z -> z);\n" +
		"enum E { ONE(() -> { " + deep + " }); E(Runnable r) {} }\n}\n"
	fm := facts(t, src)
	got := funcs(fm)
	for _, name := range []string{"T.FIELD", "T.table", "T.E.ONE"} {
		assert.Equal(t, 4, got[name].Statements, name)
		assert.True(t, got[name].Exempt, "%s: its parameters are its interface's", name)
	}
	cognitive := scored(pmdOnly(t, repo(t, map[string]string{"T.java": src}), low))
	assert.Equal(t, map[string]int{"T.FIELD": 6, "T.table": 6, "T.E.ONE": 6}, cognitive)
}

func TestHiddenAndUnreadableFilesAreNotChecked(t *testing.T) {
	root := repo(t, map[string]string{"A.java": "class A {}\n", "._A.java": "\x00\x05"})
	require.NoError(t, os.Symlink("someone@host.1", filepath.Join(root, ".#A.java")))
	require.NoError(t, os.Symlink("nowhere", filepath.Join(root, "Gone.java")))
	res := run(t, helperOnly(t, ""), root)
	assert.Equal(t, 1, res.Files)
	assert.Empty(t, res.Findings)
}

func TestAnUnreadableFileIsItsOwnResult(t *testing.T) {
	j := jdk(t)
	got, err := j.Measure(context.Background(), 0, []measured.Source{{Rel: "Gone.java", Abs: filepath.Join(t.TempDir(), "Gone.java")}})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].Error)
	assert.Contains(t, got[0].Error.Msg, "cannot be read")
}

func TestClassesInASharedTempDirectoryAreNeverRun(t *testing.T) {
	j := jdk(t)
	shared := t.TempDir()
	t.Setenv("TMPDIR", shared)
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	_, key, err := helperKey(j.Version)
	require.NoError(t, err)
	planted := filepath.Join(shared, "code-quality", "java-helper", key)
	require.NoError(t, os.MkdirAll(planted, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(planted, "Measure.class"), []byte("planted"), 0o644))
	got, err := j.Measure(context.Background(), 0, []measured.Source{{Rel: "A.java", Abs: filepath.Join(repo(t, map[string]string{"A.java": "class A {}\n"}), "A.java")}})
	require.NoError(t, err)
	assert.Len(t, got, 1)
}
