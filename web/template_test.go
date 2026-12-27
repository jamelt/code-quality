package web

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

const card = `<template lang="pug">
.card
  //- a comment
    with a nested line
  h1.title(:class="{ big }") {{ title }}
  p.
    plain text block
    more text
  .row
    .col
      .cell
        span(v-if="x") deep
</template>

<script setup lang="ts">
const title = 'x'
</script>

<style lang="stylus" scoped>
.card
  color red
</style>
`

func TestBlocksSplitsTheComponent(t *testing.T) {
	bs := blocks(card)
	require.Len(t, bs, 3)
	assert.Equal(t, "template", bs[0].Name)
	assert.Equal(t, "pug", bs[0].Lang)
	assert.Equal(t, 2, bs[0].Line, "content starts on the line after the tag")
	assert.Equal(t, "script", bs[1].Name)
	assert.Equal(t, "ts", bs[1].Lang)
	assert.Contains(t, bs[2].Attrs, "scoped")
}

func TestParsePugSkipsCommentsAndTextBlocks(t *testing.T) {
	b, ok := templateBlock(card)
	require.True(t, ok)
	nodes := parsePug(b)
	assert.Equal(t, 7, lineCount(nodes), "card, h1, p., row, col, cell, span")
	d, line := depth(nodes)
	assert.Equal(t, 5, d)
	assert.Equal(t, 12, line)
}

func TestNormalizeKeepsStructureOnly(t *testing.T) {
	tests := []struct{ a, b string }{
		{`b-button.primary(@click="save(1)" size="sm") Save`, `b-button.primary(size="lg" @click="other()") Cancel`},
		{`| some text`, `| other text`},
		{`if user.admin`, `if other`},
	}
	for _, tt := range tests {
		assert.Equal(t, normalize(tt.a), normalize(tt.b), tt.a)
	}
	assert.NotEqual(t, normalize(`b-button.primary`), normalize(`b-button.secondary`))
}

func TestTemplateClonesFoldsCopiesPerFile(t *testing.T) {
	row := ".row\n  .col\n    b-input(v-model=\"a\")\n  .col\n    b-button Save\n"
	twice := ".page\n" + indent(row) + indent(row)
	files := []*File{pugFile("src/a.vue", twice), pugFile("src/b.vue", row)}
	rules := config.Default().Frontend.Rules
	rules.TemplateClones.Lines = 5
	_, comps := templateFindings(files, &rules)
	fs := templateClones(comps, &rules.TemplateClones)
	require.Len(t, fs, 2)
	assert.Equal(t, "src/a.vue", fs[0].File)
	assert.Equal(t, 10, fs[0].Value, "two copies of five lines")
	assert.Contains(t, fs[0].Message, "repeated 3 times (also src/b.vue:2)")
	assert.Equal(t, model.RuleTemplateClones, fs[1].Rule)
}

func pugFile(rel, body string) *File {
	return &File{Rel: rel, Abs: "/r/" + rel, Dir: "src", Src: []byte("<template lang=\"pug\">\n" + body + "</template>\n")}
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n  ") + "\n"
}

func TestTemplateSizeAndDepthLimits(t *testing.T) {
	rules := config.Default().Frontend.Rules
	rules.TemplateSize.Lines = 3
	rules.TemplateDepth.MaxDepth = 2
	b, _ := templateBlock(card)
	fs, _ := templateFindings([]*File{{Rel: "src/card.vue", Src: []byte(card)}}, &rules)
	require.Len(t, fs, 2)
	assert.Equal(t, model.RuleTemplateSize, fs[0].Rule)
	assert.Equal(t, b.Line, fs[0].Line)
	assert.Equal(t, 7, fs[0].Value)
	assert.Equal(t, model.RuleTemplateDepth, fs[1].Rule)
	assert.Equal(t, 5, fs[1].Value)
}
