package java

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/measured"
)

// jdk is the machine's JDK; tests that run the helper skip without one.
func jdk(t *testing.T) JDK {
	t.Helper()
	j, err := FindJDK(context.Background())
	if err != nil {
		t.Skip(err)
	}
	return j
}

// measureSources writes the files to a temporary tree and measures them.
func measureSources(t *testing.T, files map[string]string) map[string]FileMeasure {
	t.Helper()
	j := jdk(t)
	root := t.TempDir()
	var sources []measured.Source
	for rel, src := range files {
		abs := filepath.Join(root, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(abs), 0o755))
		require.NoError(t, os.WriteFile(abs, []byte(src), 0o644))
		sources = append(sources, measured.Source{Rel: rel, Abs: abs})
	}
	got, err := j.Measure(context.Background(), 0, sources)
	require.NoError(t, err)
	out := map[string]FileMeasure{}
	for _, fm := range got {
		out[fm.File] = fm
	}
	return out
}

// funcs are a measured file's functions by name.
func funcs(fm FileMeasure) map[string]measured.Function {
	out := map[string]measured.Function{}
	for _, f := range fm.Functions {
		out[f.Qualname] = f
	}
	return out
}

// method measures one method written inside class C and returns it.
func method(t *testing.T, body string) measured.Function {
	t.Helper()
	got := measureSources(t, map[string]string{"C.java": "class C {\n" + body + "\n}\n"})["C.java"]
	require.Nil(t, got.Error)
	require.Len(t, got.Functions, 1)
	return got.Functions[0]
}

func TestStatementsAreCountedLikeGo(t *testing.T) {
	f := method(t, `void f(int a) { int x = 0; if (a > 0) { x++; x++; } else { x--; }
		for (int i = 0; i < a; i++) x++; switch (a) { case 1 -> x = 1; default -> x = 2; } { x++; x++; } }`)
	assert.Equal(t, 13, f.Statements)
}

func TestLinesLeaveOutBracesAndCommentOnlyLines(t *testing.T) {
	f := method(t, `@Deprecated
	void f() {
		int a = 1; // trailing
		// alone

		/* block
		   more */
		a++;
	}`)
	assert.Equal(t, 3, f.Lines, "int, blank and a++")
	assert.Equal(t, 4, f.Comments, "every body line holding a comment")
	assert.Equal(t, 3, f.Line, "the name's line, not the annotation's")
	assert.Equal(t, 2, f.Start)
	assert.Equal(t, 10, f.End)
	assert.Equal(t, 7, f.Column)
}

func TestCyclomatic(t *testing.T) {
	f := method(t, `int f(int a, boolean b) {
		if (a > 0 && b || a < -1) {}
		for (int i : new int[0]) {}
		while (a > 0) {}
		do {} while (a > 0);
		try {} catch (RuntimeException e) {}
		switch (a) { case 1, 2 -> {} case 3 -> {} default -> {} }
		return a > 0 ? 1 : 0;
	}`)
	assert.Equal(t, 11, f.Cyclo)
}

func TestNestif(t *testing.T) {
	f := method(t, `void f(boolean a, boolean b, boolean c, boolean d) {
		if (a) { if (b) { if (c) {} } else if (d) {} else {} }
	}`)
	require.Len(t, f.Nestif, 1)
	assert.Equal(t, 5, f.Nestif[0].Value)
	assert.Equal(t, 3, f.Nestif[0].Line)

	f = method(t, `void f(boolean a) { if (a) { for (;;) { if (a) {} } } }`)
	require.Len(t, f.Nestif, 1)
	assert.Equal(t, 1, f.Nestif[0].Value, "a loop does not nest")
}

func TestParamsAndFlags(t *testing.T) {
	f := method(t, `void f(boolean a, Boolean b, boolean c) { if (!a && x) {} while (b) {} g(c); }`)
	assert.Equal(t, 3, f.Params)
	assert.Equal(t, []string{"a", "b"}, f.Flags)
	assert.False(t, f.Exempt)

	f = method(t, `@Override public void f(boolean a) { if (a) {} }`)
	assert.True(t, f.Exempt)
	assert.Empty(t, f.Flags)
	assert.True(t, f.Exported)
	assert.Equal(t, "f(boolean)", f.Signature)
}

const shapes = `class Outer {
	private final Runnable field = new Runnable() { public void run() {} };
	static { setup(); }
	{ count++; }
	Outer() {}
	static class Inner { void go() {} }
	void outer() {
		class Local { void inner() {} }
		Runnable r = () -> { int y = 0; };
		new Object() { void hidden() {} };
	}
	record Point(int x) { Point { check(x); } }
	enum Color { RED { String hex() { return "f00"; } }; }
}
`

func TestFunctionNames(t *testing.T) {
	fm := measureSources(t, map[string]string{"Outer.java": shapes})["Outer.java"]
	require.Nil(t, fm.Error)
	var names []string
	for _, f := range fm.Functions {
		names = append(names, f.Qualname)
	}
	assert.ElementsMatch(t, []string{
		"Outer.field.run", "Outer.static", "Outer.init", "Outer.Outer", "Outer.Inner.go", "Outer.outer",
		"Outer.Point.Point", "Outer.Color.RED.hex",
	}, names)
	var rewrites []Rewrite
	for _, r := range fm.Rewrites {
		rewrites = append(rewrites, Rewrite{Kind: r.Kind, Func: r.Func, Line: r.Line, Column: r.Column})
	}
	assert.ElementsMatch(t, []Rewrite{
		{Kind: "static", Func: "Outer.static", Line: 3, Column: 9},
		{Kind: "instance", Func: "Outer.init", Line: 4, Column: 2},
		{Kind: "compact", Func: "Outer.Point.Point", Line: 12, Column: 24},
	}, rewrites)
}

func TestParseErrorIsPerFile(t *testing.T) {
	got := measureSources(t, map[string]string{"Bad.java": "class Bad {\n  void f( {\n}\n", "Good.java": "class Good { void f() {} }\n"})
	require.NotNil(t, got["Bad.java"].Error)
	assert.Equal(t, 2, got["Bad.java"].Error.Line)
	assert.Contains(t, got["Bad.java"].Error.Msg, "JDK ")
	assert.Nil(t, got["Good.java"].Error)
	assert.Len(t, got["Good.java"].Functions, 1)
}

func TestModuleInfoDoesNotBreakOthers(t *testing.T) {
	got := measureSources(t, map[string]string{
		"module-info.java":  "module m { requires java.base; }\n",
		"package-info.java": "/** Docs. */\npackage p;\n",
		"p/A.java":          "package p;\nclass A { void f() {} }\n",
	})
	for rel, fm := range got {
		assert.Nil(t, fm.Error, rel)
	}
	assert.Len(t, got["p/A.java"].Functions, 1)
}

func TestLatin1SourceIsMeasured(t *testing.T) {
	got := measureSources(t, map[string]string{"A.java": "// caf\xe9\nclass A { String f() { return \"caf\xe9\"; } }\n"})["A.java"]
	assert.Nil(t, got.Error)
	assert.Len(t, got.Functions, 1)
	assert.Equal(t, 2, got.Lines)
	assert.Equal(t, 1, got.CodeLines)
}

func TestOldJavaHomeNamesVersion17(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "bin"), 0o755))
	for _, name := range []string{"java", "javac"} {
		require.NoError(t, os.WriteFile(filepath.Join(home, "bin", name), []byte("#!/bin/sh\necho 'javac 1.8.0_372' >&2\n"), 0o755))
	}
	t.Setenv("JAVA_HOME", home)
	_, err := FindJDK(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "17 or newer")
	assert.Contains(t, err.Error(), "1.8.0_372")
}
