package java

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/measured"
)

func facts(t *testing.T, src string) FileMeasure {
	t.Helper()
	got := measureSources(t, map[string]string{"A.java": src})["A.java"]
	require.Nil(t, got.Error)
	return got
}

// hits are a file's matches of a rule as "kind detail line".
func hits(t *testing.T, rule, src string) []string {
	t.Helper()
	var out []string
	for _, h := range facts(t, src).Hits {
		if h.Rule == rule {
			out = append(out, strings.TrimSpace(h.Kind+" "+h.Detail))
		}
	}
	return out
}

func class(t *testing.T, fm FileMeasure, name string) measured.Class {
	t.Helper()
	for _, c := range fm.Classes {
		if c.Name == name {
			return c
		}
	}
	require.Failf(t, "no class", "%s in %v", name, fm.Classes)
	return measured.Class{}
}

func TestCohesionGroups(t *testing.T) {
	c := class(t, facts(t, `class A {
	private int hits, misses; private String name; private static int shared;
	void hit() { hits++; log(); }
	void log() { print(hits); print(1); }
	void rename(String name) { this.name = name; audit(); }
	void audit() { print(name); print(2); }
	static void s() { shared++; shared++; }
	int one() { return misses; }
}`), "A")
	assert.Equal(t, 4, c.Stateful)
	assert.Equal(t, [][]string{{"audit", "rename"}, {"hit", "log"}}, c.Groups)
	assert.Equal(t, 6, c.Methods)
}

func TestForwards(t *testing.T) {
	fm := facts(t, `class UserService {
	private UserRepository repo;
	User get(long id) { return repo.get(id); }
	void save(User u) { this.repo.save(u); }
	int count() { return repo.count(); }
}
class Logging implements Store {
	private final Store inner;
	public void put(String k) { inner.put(k); }
	public void drop(String k) { inner.drop(k); }
	public void clear() { inner.clear(); }
}
class Swapped {
	private Pair p;
	void set(int a, int b) { p.set(b, a); }
}`)
	assert.Equal(t, map[string]string{"get": "repo", "save": "repo", "count": "repo"}, class(t, fm, "UserService").Forwards)
	assert.Empty(t, class(t, fm, "Logging").Forwards, "a decorator of its own interface")
	assert.Empty(t, class(t, fm, "Swapped").Forwards)
}

func TestSettersAndInjectedFields(t *testing.T) {
	fm := facts(t, `class A {
	@Autowired private FooService foo;
	private UserRepository repo;
	private String name;
	void setUserRepository(UserRepository r) { this.repo = r; }
	void setName(String n) { name = n; }
	void setup(int x) {}
}`)
	var got []string
	for _, s := range class(t, fm, "A").Setters {
		got = append(got, s.Method+" "+s.Type)
	}
	assert.Equal(t, []string{"setUserRepository UserRepository", "setName String"}, got)
	var injected []string
	for _, h := range fm.Hits {
		if h.Rule == "setter" {
			injected = append(injected, h.Kind+" "+h.Detail)
		}
	}
	assert.Equal(t, []string{"field foo@Autowired"}, injected)
}

func TestEarlyReturn(t *testing.T) {
	assert.Equal(t, []string{"body return", "else throw"}, hits(t, "earlyreturn", `class A {
	int f(int a) {
		if (a > 0) { return 1; } else { a++; }
		if (a > 1) { a++; } else { throw new IllegalStateException(); }
		if (a > 2) { return 2; } else if (a > 3) { a++; }
		if (a > 4) { a++; } else { a--; }
		return a;
	}
}`))
}

func TestSwallowed(t *testing.T) {
	assert.Equal(t, []string{"empty e", "continue x", "null y"}, hits(t, "swallowed", `class A {
	Object f() {
		for (;;) {
			try { g(); } catch (Exception e) {}
			try { g(); } catch (Exception x) { continue; }
			try { g(); } catch (Exception y) { return null; }
			try { g(); } catch (Exception z) { log(z); }
		}
	}
}`))
}

func TestInit(t *testing.T) {
	fm := facts(t, `class A {
	static { System.getenv("X"); new Thread().start(); Runnable r = () -> System.exit(1); }
	static final String H = System.getProperty("h");
	static final int N = 3;
	void f() { System.getenv("Y"); }
}`)
	var got []string
	for _, h := range fm.Hits {
		if h.Rule == "init" {
			got = append(got, h.Func+" "+h.Detail)
		}
	}
	assert.ElementsMatch(t, []string{"A.static System.getenv", "A.static Thread.start", "A System.getProperty"}, got)
}

func TestTestAssert(t *testing.T) {
	assert.Equal(t, []string{"assert", "fail", "fail"}, hits(t, "testassert", `class A {
	void f(int x, int a, int b) {
		assert x > 0;
		if (a != b) fail("x");
		if (a < b) { throw new AssertionError("y"); }
		if (a > b) { log(); }
	}
}`))
}

func TestFuncFields(t *testing.T) {
	assert.Equal(t, []string{"field JobDeps.clock", "field Box.make"}, hits(t, "funcfields", `record JobDeps(Supplier<String> clock, Store store) {}
class Box { private java.util.function.Function<String, Integer> make; }`))
}

func TestCommentedCode(t *testing.T) {
	fm := facts(t, `class A {
	// int x = 0;
	// x++;
	void f() {
		// returns the value
		int y = 1; // y = 2;
		/*
		 * if (y > 0) {
		 *     y--;
		 * }
		 */
		// TODO: call(y);
	}
	/** Example: <pre>
	 * a.f();
	 * </pre> */
	void g() {}
	// private void old() {
	// }
}`)
	var got [][2]int
	for _, h := range fm.Hits {
		if h.Rule == "commentedcode" {
			got = append(got, [2]int{h.Line, h.End})
		}
	}
	assert.Equal(t, [][2]int{{2, 3}, {8, 10}, {18, 19}}, got)
}

func TestMagicNumbers(t *testing.T) {
	assert.Equal(t, []string{"argument 3", "operation 7", "condition 9", "case 4", "return 5"}, hits(t, "mnd", `class A {
	static final int LIMIT = 60 * 60;
	@Max(12) int f(int y) {
		int x = 10;
		f(3); x = y * 7; if (x > 9) {}
		switch (x) { case 4 -> {} default -> {} }
		if (x == 0) return 1;
		return 5;
	}
}`))
}

func TestConditionsAndNegations(t *testing.T) {
	fm := facts(t, `class A {
	void f(boolean a, boolean b, boolean notReady) {
		if (a && b || a && b) {}
		if (!a) { g(); } else { h(); }
		if (!b) { g(); } else if (a) { h(); }
		while (!notReady) {}
	}
}`)
	require.Len(t, fm.Conditions, 1)
	assert.Equal(t, 3, fm.Conditions[0].Ops)
	var got []string
	for _, n := range fm.Negations {
		got = append(got, strings.TrimSpace(n.Kind+" "+n.Name))
	}
	assert.ElementsMatch(t, []string{"name a", "else", "name b", "name notReady"}, got)
}

func TestStringsDocsUnitsImportsComments(t *testing.T) {
	fm := facts(t, `package p;

import java.util.List;
import static org.apache.log4j.Level.INFO;
import java.io.*;

/** A. */
public class A {
	static final String NAME = "kept";
	@SuppressWarnings("unused")
	void helper() {}
	/**
	 * Get the name.
	 *
	 * @return it
	 */
	String getName(String mode) {
		helper(); // ==== why
		switch (mode) { case "on" -> {} case "off" -> {} default -> {} }
		return "value";
	}
}
`)
	var imports, texts []string
	for _, i := range fm.Imports {
		imports = append(imports, i.Module)
	}
	for _, s := range fm.Strings {
		texts = append(texts, s.Text)
	}
	assert.Equal(t, []string{"java.util.List", "org.apache.log4j.Level.INFO", "java.io.*"}, imports)
	assert.ElementsMatch(t, []string{"on", "off", "value"}, texts)
	require.Len(t, fm.Choices, 1)
	assert.Len(t, fm.Choices[0], 2)
	require.Len(t, fm.Docs, 2)
	assert.Equal(t, measured.Doc{Name: "A.getName", Line: 12, Doc: "Get the name."}, fm.Docs[1])
	f := funcs(fm)["A.getName"]
	assert.Equal(t, "Get the name.", f.Doc)
	var why measured.Comment
	for _, c := range fm.Comments {
		if c.Line == 18 {
			why = c
		}
	}
	assert.Equal(t, " ==== why", why.Text)
	assert.Contains(t, why.Code, "helper();")
	require.Len(t, fm.Scopes, 1)
	assert.Equal(t, []string{"A.helper"}, fm.Scopes[0][1].Calls)
	assert.False(t, fm.Generated)
}

func TestGenerated(t *testing.T) {
	assert.True(t, facts(t, "/**\n * Autogenerated by Thrift Compiler\n */\npackage p;\nclass A {}\n").Generated)
	assert.True(t, facts(t, "package p;\n@javax.annotation.processing.Generated(\"x\")\nclass A {}\n").Generated)
	assert.False(t, facts(t, "class A {\n // do not edit this: DO NOT EDIT\n}\n").Generated)
}

func TestSimplifiableAssertions(t *testing.T) {
	assert.Equal(t, []string{
		"simplify assertEquals", "simplify assertNotEquals", "simplify assertNull", "simplify assertFalse",
		"simplify assertTrue", "simplify assertEquals (assertSame for references)",
		"simplify assertNotEquals (assertNotSame for references)",
	}, hits(t, "testassert", `class A {
	void f(String a, String b, boolean ok) {
		assertTrue(a.equals(b));
		Assertions.assertFalse(a.equals(b), "why");
		assertTrue(a == null);
		assertTrue("message first", !ok);
		assertEquals(true, ok);
		assertTrue(a == b);
		assertTrue(a.length() != 3);
		assertTrue(ok);
		assertEquals(a, b);
	}
}`))
}

func TestDeclarationsWithoutModifiersKeepTheirLines(t *testing.T) {
	fm := facts(t, `class Outer {
	void main() { new Reporter().run(); helper(); Reporter other = new Reporter() {}; }
	void helper() {}
}

class Reporter {
	Reporter() {}
	void run() {}
}

interface Sink<T> extends Runnable {}
`)
	assert.Equal(t, 6, class(t, fm, "Reporter").Line)
	assert.Equal(t, 11, class(t, fm, "Sink").Line)
	var lines []int
	for _, unit := range fm.Scopes[0] {
		lines = append(lines, unit.Line)
	}
	assert.Equal(t, []int{2, 3}, lines)
}
