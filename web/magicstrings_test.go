package web

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestMagicStringsInScriptsAndTemplates(t *testing.T) {
	root := fixtureRepo(t, nodeModules(t))
	files := map[string]string{
		"status.ts": `export function label(status: string) {
  switch (status) {
    case 'draft': return 'awaiting confirmation'
    case 'ready': return 'awaiting confirmation'
  }
  log('draft', 'draft')
}
`,
		"status-card.vue": `<template>
  <div>
    <div v-if="status === 'draft'">Draft</div>
    <div v-else-if="other === 'draft'">Draft</div>
    <div v-else-if="current === 'draft'">Draft</div>
  </div>
</template>
`,
		"status.tsx":     `export const status = ['pending', 'pending', 'pending']`,
		"status.spec.ts": `const testCases = ['pending', 'pending', 'pending']`,
	}
	for name, src := range files {
		require.NoError(t, os.WriteFile(filepath.Join(root, "src/web/app", name), []byte(src), 0o644))
	}
	cfg := fixtureConfig(t)
	cfg.Frontend.Rules.MagicStrings.MinOccurrences = 2
	cfg.Frontend.Rules.MagicStrings.Allow = []string{"ready"}
	res, err := Run(t.Context(), cfg, Options{Root: root})
	require.NoError(t, err)
	got := map[string][]model.Finding{}
	for _, fd := range res.Findings {
		if fd.Rule == model.RuleMagicStrings {
			got[filepath.Base(fd.File)] = append(got[filepath.Base(fd.File)], fd)
		}
	}
	require.Len(t, got["status.ts"], 2)
	assert.Contains(t, got["status.ts"][1].Message, `"draft" occurs 3 times`)
	assert.Contains(t, got["status.ts"][0].Message, `"awaiting confirmation" occurs 2 times`)
	assert.Equal(t, 4, got["status.ts"][0].EndLine)
	require.Len(t, got["status-card.vue"], 1)
	assert.Contains(t, got["status-card.vue"][0].Message, `"draft" occurs 3 times`)
	assert.Equal(t, 5, got["status-card.vue"][0].EndLine)
	require.Len(t, got["status.tsx"], 1)
	assert.Empty(t, got["status.spec.ts"])

	cfg.Frontend.Rules.MagicStrings.Allow = nil
	cfg.Frontend.Rules.MagicStrings.MinOccurrences = 4
	res, err = Run(t.Context(), cfg, Options{Root: root})
	require.NoError(t, err)
	var choices []model.Finding
	for _, fd := range res.Findings {
		if fd.Rule == model.RuleMagicStrings && strings.HasPrefix(fd.KeyDetail, "choices:") {
			choices = append(choices, fd)
		}
	}
	require.Len(t, choices, 1)
	assert.Contains(t, choices[0].Message, `"draft", "ready"`)
}

func TestRepeatedLongStrings(t *testing.T) {
	got := sampleFindings(t, model.RuleMagicStrings, map[string]string{"repeats.ts": `import a from 'imported/module/path'
import b from 'imported/module/path'
export * from 'imported/module/path'
f('a sentence here', "a sentence here")
f('1234-6789-', '1234-6789-')
f('  padded to fit  ', 'padded to fit')
f(1, 'mixed with a key'); const m = { 'mixed with a key': 1 }; f(2, 'mixed with a key')
@Component('decorator argument') class A {}
@Component('decorator argument') class B {}
f(o?.x ?? 'fallback text here', o['member name text']); g(o['member name text'], 'fallback text here')
// Short tokens, then what is not worth a constant:
f('123456789', '123456789')
f('plain_word_longer', 'plain_word_longer')
f('   padded   ', '   padded   ')
f('application/json', 'application/json')
const k1 = { 'quoted property key': 1 }, k2 = { 'quoted property key': 2 }
require('required module path'); require('required module path')
import('dynamic import path'); import('dynamic import path')
'a bare directive here'; 'a bare directive here'
f(` + "`template literal here`, `template literal here`" + `)
let t: 'type only literal'; let u: 'type only literal'
enum E { A = 'enum member value', B = 'enum member value' }
const LABEL_TEXT = 'declared as a constant'; f('declared as a constant')
`, "repeats.tsx": `export const A = () => <div className="flex items-center" title="flex items-center">
  {'inside braces string'}{'inside braces string'}
</div>
`})
	var at []string
	for _, f := range got {
		at = append(at, fmt.Sprintf("%s %d-%d %s", filepath.Base(f.File), f.Line, f.EndLine, f.Message))
	}
	want := func(file string, first, last int, text string) string {
		return fmt.Sprintf("%s %d-%d string %q occurs 2 times; use a named constant or enum member", file, first, last, text)
	}
	assert.ElementsMatch(t, []string{
		want("repeats.ts", 4, 4, "a sentence here"),
		want("repeats.ts", 5, 5, "1234-6789-"),
		want("repeats.ts", 6, 6, "padded to fit"),
		want("repeats.ts", 7, 7, "mixed with a key"),
		want("repeats.ts", 8, 9, "decorator argument"),
		want("repeats.ts", 10, 10, "fallback text here"),
		want("repeats.tsx", 2, 2, "inside braces string"),
		// Short tokens in value positions are reported whatever their length.
		want("repeats.ts", 12, 12, "123456789"),
		want("repeats.ts", 13, 13, "plain_word_longer"),
	}, at)
}
