// Package ratchet separates new debt from old: a finding fails the ratchet
// only when its group (rule, file, function, and optional detail) is new or got worse
// (a duplicate: only when it has more clones, never because a clone got longer).
package ratchet

import (
	"encoding/json"
	"os"

	"github.com/pkg/errors"

	"codequality/model"
)

const baselineVersion = 1

// Group sums up the findings that share a key: the worst value and how many.
type Group struct {
	Value int `json:"value"`
	Count int `json:"count"`
}

// Baseline is the saved state a later run is compared with.
type Baseline struct {
	Version int              `json:"version"`
	Groups  map[string]Group `json:"groups"`
}

// Worse returns the findings whose group is absent from base or has a higher
// value or count there, and that keep accepts (nil keeps all).
func Worse(head []model.Finding, base map[string]Group, keep func(model.Finding) bool) []model.Finding {
	now := Groups(head)
	var out []model.Finding
	for _, f := range head {
		if !worse(now[f.Key()], base, f) {
			continue
		}
		if keep == nil || keep(f) {
			out = append(out, f)
		}
	}
	return out
}

// Groups sums up findings by key.
func Groups(fs []model.Finding) map[string]Group {
	out := map[string]Group{}
	for _, f := range fs {
		g := out[f.Key()]
		g.Count++
		g.Value = max(g.Value, f.Value)
		out[f.Key()] = g
	}
	return out
}

// worse reports f's group when it is new, has more findings, or its worst
// value grew. A duplicate is judged by its clones only: its value is the
// clone's line span, which a formatting-only reflow lengthens with no new
// duplication.
func worse(now Group, base map[string]Group, f model.Finding) bool {
	was, ok := base[f.Key()]
	return !ok || now.Count > was.Count || (f.Rule != model.RuleDuplicate && now.Value > was.Value)
}

// Load reads a baseline file.
func Load(path string) (map[string]Group, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "read baseline")
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, errors.Wrapf(err, "parse baseline %s", path)
	}
	if b.Version != baselineVersion {
		return nil, errors.Errorf("baseline %s has version %d, want %d", path, b.Version, baselineVersion)
	}
	return b.Groups, nil
}

// Write saves the findings as a baseline; JSON sorts the keys, so the file
// diffs cleanly between runs.
func Write(path string, fs []model.Finding) error {
	b := Baseline{Version: baselineVersion, Groups: Groups(fs)}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return errors.Wrap(err, "encode baseline")
	}
	return errors.Wrap(os.WriteFile(path, append(data, '\n'), 0o644), "write baseline")
}
