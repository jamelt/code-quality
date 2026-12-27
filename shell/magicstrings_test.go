package shell

import (
	"testing"

	"codequality/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMagicStringsInShellCasesAndUses(t *testing.T) {
	root := writeScripts(t, map[string]string{"run.sh": `#!/bin/bash
readonly ignored=draft
case "$status" in
  draft) log "draft" ;;
  ready) log 'draft' ;;
  d*) log "$status" ;;
esac
[ "$status" != "$first" ]
[ "$status" != "$second" ]
[ "$status" != "$third" ]
`})
	s, err := Parse(root, "run.sh")
	require.NoError(t, err)
	cfg := noTools(t)
	var got []model.Finding
	for _, fd := range New(&cfg.Shell).Script(s) {
		if fd.Rule == model.RuleMagicStrings {
			got = append(got, fd)
		}
	}
	require.Len(t, got, 2)
	assert.Contains(t, got[0].Message, `"draft", "ready"`)
	assert.Contains(t, got[1].Message, `"draft" occurs 3 times`)
	assert.Equal(t, 4, got[1].Line)
	assert.Equal(t, 5, got[1].EndLine)
}
