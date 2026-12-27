package web

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"codequality/model"
)

// commented reports which samples are commented-out code. Each sample is put
// in a file of its own after a line of code.
func commented(t *testing.T, samples []string) []string {
	t.Helper()
	files := map[string]string{}
	for i, s := range samples {
		files[fmt.Sprintf("sample-%d.ts", i)] = "export const first = 1\n\n" + s + "\n"
	}
	found := map[string]bool{}
	for _, f := range sampleFindings(t, model.RuleCommentedCode, files) {
		found[f.File[strings.LastIndex(f.File, "/")+1:]] = true
	}
	var out []string
	for i, s := range samples {
		if found[fmt.Sprintf("sample-%d.ts", i)] {
			out = append(out, s)
		}
	}
	return out
}

func TestCommentedOutCodeIsFound(t *testing.T) {
	code := []string{
		"// total = total * 2;",
		"// total = total * 2", // no semicolon
		"// const x = 1",
		"// fetchUsers()",
		"// foo.bar;",
		"// a && b();",
		"// !ready;",
		"// null;",
		"// return load(id)",
		"// return a.b;",
		"// throw new Error('x')",
		"// import x from 'y'",
		"// export default foo;",
		"// if (a) {",
		"// if (a) { b() }",
		"// for (const x of y) {",
		"// function f() {",
		"// class A {",
		"// switch (x) {",
		"// type A = string;",
		"// interface A { b: string }",
		"// } x = 1;",
		"// foo(); // why",
		"// if (a) {\n//   b()\n// }",
		"// foo({\n//   a: 1,\n// });",
		"// a();\n// label: c;",
		"//\n// x = 1;\n//",
		"// key: string;\n// title: string;", // the members of a type
		"// var a;\n// var b = 2,",
		"/* return [];\nreturn options\n.map(load) */",
		"// module.exports = {",
		"/* const x = 1; */",
		"/*! foo(); */",
		"/*foo();\nbar();*/",
	}
	assert.Equal(t, code, commented(t, code))
}

func TestProseAndMarkersAreNotCode(t *testing.T) {
	prose := []string{
		"// This is prose.",
		"// This is prose;",
		"// return early",
		"// return early;",
		"// return;",
		"// throw error;",
		"// break;",
		"// continue;",
		"// break outer;",
		"// read-only",
		"// user.name",
		"// foo;",
		"// 'use strict';",
		"// 123;",
		"// -x;",
		"// - item();", // a list
		"// 1. do(x);",
		"// a, b;",
		"// (a);",
		"// key: value;",
		"// label: foo();",
		"// TODO: x = foo();",
		"// @ts-ignore: x = 1;",
		"// see https://example.com/a;",
		"// e.g. foo(bar);",
		"// tag`${foo}`",
		"// `prefix${foo}`",
		"// Allow `export * from x`; declarations",
		"// fix [{ a }]",
		"// await approval",
		"// new tab",
		"// let go",
		"// x => x + 1",
		"// }",
		"// } else {",
		"// });",
		"// ];",
		"// ;",
		"// };",
		"// {",
		"// {}",
		"// else {",
		"// try {",
		"// case 1: x = 2; break;",
		"// name: string;",
		"// foo() {",
		"// .filter(Boolean);",
		"// ?? fallback;",
		"// {value} is the {name};",
		"// <template>\n//   <div />\n// </template>",
		"// x = 1;\n// and then some prose here",
		"/** const x = 1; */",
		"/**\n * @example\n * foo();\n */",
		"/*\n * const x = 1;\n */",
	}
	assert.Empty(t, commented(t, prose))
}

func TestCommentedOutCodeSpansItsBlock(t *testing.T) {
	got := sampleFindings(t, model.RuleCommentedCode, map[string]string{"blocks.ts": `export function sized(a: number) {
  // const b = a
  // const c = b
  work() // total = a;
  // send(total);
  work() // more = a;
  return a
}
/* a(); */ /* b(); */
`, "panel.vue": `<template>
  <p>ok</p>
</template>

<script setup lang="ts">
// const a = 1
</script>
`})
	var at []string
	for _, f := range got {
		at = append(at, fmt.Sprintf("%d-%d %s %d", f.Line, f.EndLine, f.Func, f.Value))
	}
	assert.ElementsMatch(t, []string{
		"2-3 sized 2", // adjacent line comments are one block
		"4-5 sized 2", // a trailing comment and the lines under it
		"6-6 sized 1", // code before it starts a new block
		"9-9  1", "9-9  1",
		"6-6  1", // in the component
	}, at)
	for _, f := range got {
		assert.Equal(t, fmt.Sprintf("%d lines of commented-out code; delete them", f.Value), f.Message)
	}
}
