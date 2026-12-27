package web

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

// sampleFindings runs the checker over the fixture with the given files added
// under src/web/app, and returns the findings of one rule in those files.
func sampleFindings(t *testing.T, rule string, files map[string]string) []model.Finding {
	t.Helper()
	root := fixtureRepo(t, nodeModules(t))
	for name, src := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, "src/web/app", name), []byte(src), 0o644))
	}
	cfg := fixtureConfig(t)
	cfg.Frontend.Rules.Gocognit.MinComplexity = 0
	cfg.Frontend.Rules.MagicStrings.MinOccurrences = 2
	res, err := Run(t.Context(), cfg, Options{Root: root})
	require.NoError(t, err)
	var out []model.Finding
	for _, f := range res.Findings {
		if _, ok := files[filepath.Base(f.File)]; ok && f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}

func scores(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s %d", f.Func, f.Value))
	}
	return out
}

func TestCognitiveComplexityOfEachConstruct(t *testing.T) {
	got := sampleFindings(t, model.RuleCognitive, map[string]string{"constructs.ts": `
function oneIf(a: any) { if (a) {} }
function chain(a: any) { if (a) {} else if (a.b) {} else {} }
function elseBlockIf(a: any) { if (a) {} else { if (a) {} } }
function elseIfBody(a: any) { if (a) { if (a) { if (a) {} else if (a) { if (a) {} } } } }
function ternaries(a: any) { return a ? (a.b ? 1 : 2) : 3 }
function inCondition(a: any) { if (a ? 1 : 2) {} }
function switches(a: any) { switch (a) { case 1: switch (a) { default: } case 2: break } }
function loops(a: any) { for (;;) {} for (const k in a) {} for (const v of a) {} while (a) {} do {} while (a) }
function nestedLoops(a: any) { for (const v of a) { while (v) { if (v) {} } } }
function catches(a: any) { try { if (a) {} } catch { if (a) {} } finally { if (a) {} } }
function jumps(a: any) { outer: for (;;) { if (a) break outer; else continue outer } }
function plainJumps(a: any) { for (;;) { if (a) break; continue } }
function likeOperators(a: any) { return a && a.b && a.c }
function mixedOperators(a: any) { return a && a.b || a.c && a.d }
function groupedOperators(a: any) { return a && (a.b && a.c) && a.d }
function negatedGroup(a: any) { return a && !(a.b && a.c) }
function orCounts(a: any) { return a || {} }
function nullish(a: any) { return a?.b?.c ?? a }
function nullishBetween(a: any) { return (a && a.b) ?? (a.c && a.d) }
function assertionBreaksARun(a: any) { return (a && a.b) as boolean && a.c }
function callBreaksARun(a: any) { return a && f(a.b && a.c) && a.d }
function logicalAssignment(a: any) { a ||= 1; a &&= 2; a ??= 3 }
function defaults(a = b || c) {}
function loopHeader(a: any) { for (let i = a && 1; i < (a || 2); i += a ? 1 : 2) {} }
function nothing(a: any) { return a }
if (top) { if (top) {} }
`})
	assert.ElementsMatch(t, []string{
		"oneIf 1",
		"chain 3",
		"elseBlockIf 4",
		"elseIfBody 11", // 1 + 2 + 3, else if 1, its body nested at 3
		"ternaries 3",
		"inCondition 2", // a condition is not nested
		"switches 3",    // the whole switch counts once
		"loops 5",
		"nestedLoops 6",
		"catches 5", // try and finally neither add nor nest
		"jumps 6",
		"plainJumps 3",
		"likeOperators 1",
		"mixedOperators 3",
		"groupedOperators 1", // parentheses alone do not break a run
		"negatedGroup 2",
		"orCounts 1", // || counts, as in Go
		"nullishBetween 2",
		"assertionBreaksARun 2",
		"callBreaksARun 2",
		"defaults 1",
		"loopHeader 4",
	}, scores(got))
}

// As gocognit does for Go: a function inside another counts into it, one
// level deeper, and is not reported itself.
func TestCognitiveComplexityAddsNestedFunctionsToTheOuterOne(t *testing.T) {
	got := sampleFindings(t, model.RuleCognitive, map[string]string{"nesting.ts": `
export function outer(a: any) {
  if (a) {
    a.forEach((x: any) => { if (x) {} })
  }
  function named(b: any) { if (b) { if (b) {} } }
  return named
}
export function onlyInner() {
  const first = (q: any) => q ? 1 : 2
  return { first }
}
export const oneLine = (a: any) => a.map((x: any) => x ? 1 : 2)
export class Cart {
  total(q: any) { if (q) {} }
  run = (q: any) => [q].map(() => q && q.a)
}
export const handlers = {
  save: function (q: any) { while (q) {} },
}
it('works', () => { if (top) {} })
`})
	var at []string
	for _, f := range got {
		at = append(at, fmt.Sprintf("%d %s %d", f.Line, f.Func, f.Value))
	}
	assert.ElementsMatch(t, []string{
		"2 outer 9",     // its if 1, the callback's if in it 3, named's two ifs 2 + 3
		"9 onlyInner 2", // nested, so one level deep
		"13 oneLine 2",
		"15 Cart.total 1",
		"16 Cart.run 1",
		"19 save 1",
		"21 it() 1",
	}, at)
}

// A Pinia setup store's body is the store, as <script setup> is a component:
// the functions in it are each measured, and the body is not.
func TestCognitiveComplexityInASetupStore(t *testing.T) {
	got := sampleFindings(t, model.RuleCognitive, map[string]string{"basket-store.ts": `
export const useBasket = defineStore('basket', () => {
  if (top) {}
  function add(q: any) { if (q) { [q].forEach((x) => { if (x) {} }) } }
  const drop = (q: any) => { if (q) {} }
  return { add, drop }
})
`})
	assert.ElementsMatch(t, []string{"add 4", "drop 1"}, scores(got))
}

func TestCognitiveComplexityInAVueComponent(t *testing.T) {
	got := sampleFindings(t, model.RuleCognitive, map[string]string{"item-list.vue": `<template>
  <p v-if="a && b">{{ a ? 1 : 2 }}</p>
</template>

<script setup lang="ts">
function pick(a: number) {
  if (a) {}
}
</script>
`})
	require.Len(t, got, 1)
	assert.Equal(t, "pick", got[0].Func)
	assert.Equal(t, 6, got[0].Line)
	assert.Equal(t, "cognitive complexity 1 (> 0)", got[0].Message)
}
