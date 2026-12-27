package rules

import (
	"fmt"
	"strings"
	"testing"

	"codequality/base"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
	"codequality/source"
)

func TestReadabilityRules(t *testing.T) {
	src := `package p

import "os"

// Service

// =========== helpers ===========

func load(name string) error {
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	for i := range 3 {
		if _, err := f.Stat(); err != nil {
			continue
		}
		_ = i
	}
	return nil
}

func quiet() {
	if err := os.Remove("x"); err != nil {
	}
	if err := os.Remove("y"); err != nil {
		return
	}
}

func check(a, b, c, d, e bool) bool {
	if a && b || c && d || e {
		return true
	} // end if
	return false
}

func pick(notReady bool, wait int) int {
	if !notReady {
		return wait * 60
	} else {
		return 0
	}
}

// Author: someone
//nolint:gocritic // end of the block is fine for tools
var _ = pick
`
	got := readability(t, parse(t, "p/p.go", src))
	assert.ElementsMatch(t, []string{
		"noisecomment:7",  // the banner; "// Service" is a sanctioned type banner
		"swallowed:11",    // returns nil although err is set
		"swallowed:16",    // continue
		"swallowed:25",    // empty; the bare return below is not an error result
		"condition:33",    // four operators
		"noisecomment:35", // a comment on a closing brace
		"negation:40",     // if !x with an else
		"negation:40",     // !notReady
		"mnd:41",          // 60
		"noisecomment:47", // the author line; the directive below stays
	}, got)
}

// readability lists rule:line for the findings of the readability rules.
func readability(t *testing.T, f *source.File) []string {
	t.Helper()
	cfg := defaults(t)
	var out []string
	for _, fd := range New(cfg).File(f) {
		switch fd.Rule {
		case model.RuleMnd, model.RuleSwallowed, model.RuleCondition, model.RuleNegation, model.RuleNoiseComment, model.RuleFileSize:
			out = append(out, fmt.Sprintf("%s:%d", fd.Rule, fd.Line))
		}
	}
	return out
}

func TestFileAndTypeSize(t *testing.T) {
	cfg := defaults(t)
	cfg.Rules.FileSize.Lines = 5
	var b strings.Builder
	b.WriteString("package p\n\n// T has many methods.\ntype T struct{}\n\n")
	for i := range 4 {
		fmt.Fprintf(&b, "func (T) M%d() {}\n\n", i)
	}
	f := parse(t, "p/t.go", b.String())
	fs := fileSize(f, &cfg.Rules.FileSize)
	require.Len(t, fs, 1)
	assert.Equal(t, base.FileSizeMessage(6, 5), fs[0].Message, "comments and blank lines do not count")

	cfg.Rules.TypeSize.MaxMethods = 3
	ts := TypeSize([]*source.File{f}, &cfg.Rules.TypeSize)
	require.Len(t, ts, 1)
	assert.Equal(t, "T", ts[0].Func)
	assert.Equal(t, 4, ts[0].Value)
}
