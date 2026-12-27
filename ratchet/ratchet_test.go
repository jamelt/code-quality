package ratchet

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestWorse(t *testing.T) {
	base := Groups([]model.Finding{finding("Same", 20), finding("Better", 30), finding("Grew", 20)})
	tests := []struct {
		name string
		head []model.Finding
		want int
	}{
		{"unchanged", []model.Finding{finding("Same", 20)}, 0},
		{"improved", []model.Finding{finding("Better", 25)}, 0},
		{"higher value", []model.Finding{finding("Grew", 21)}, 1},
		{"new function", []model.Finding{finding("Fresh", 16)}, 1},
		{"more of them", []model.Finding{finding("Same", 20), finding("Same", 18)}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Len(t, Worse(tt.head, base, nil), tt.want)
		})
	}
}

func finding(fn string, value int) model.Finding {
	return model.Finding{Rule: model.RuleCognitive, File: "p/a.go", Func: fn, Line: 1, Value: value}
}

func TestWorseKeepsOnlyAccepted(t *testing.T) {
	head := []model.Finding{finding("A", 20), finding("B", 20)}
	got := Worse(head, nil, func(f model.Finding) bool { return f.Func == "B" })
	require.Len(t, got, 1)
	assert.Equal(t, "B", got[0].Func)
}

func TestBaselineRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	fs := []model.Finding{finding("A", 20), finding("A", 30), finding("B", 16)}
	require.NoError(t, Write(path, fs))
	groups, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, Group{Value: 30, Count: 2}, groups[finding("A", 0).Key()])
	assert.Empty(t, Worse(fs, groups, nil))
}

func TestLoadRejectsOtherVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":9,"groups":{}}`), 0o644))
	_, err := Load(path)
	assert.ErrorContains(t, err, "version 9")
}

// A formatting-only reflow lengthens an existing clone's line span: no new
// duplication, so not worse: counting lines would fail a change that only
// reformats. A new clone still is.
func TestWorseDuplicateCountsClonesNotTheirLines(t *testing.T) {
	clone := func(value int) model.Finding {
		return model.Finding{Rule: model.RuleDuplicate, File: "p/a.go", Func: "Search", Line: 1, Value: value}
	}
	base := Groups([]model.Finding{clone(12)})
	assert.Empty(t, Worse([]model.Finding{clone(19)}, base, nil))
	assert.Len(t, Worse([]model.Finding{clone(12), clone(14)}, base, nil), 2)
}
