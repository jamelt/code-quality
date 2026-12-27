package score

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

func TestCost(t *testing.T) {
	c := cfg(t)
	tests := []struct {
		name string
		f    model.Finding
		want float64
	}{
		{"over a limit", model.Finding{Rule: model.RuleCognitive, Value: 20, Limit: 15}, 10 + 2*5},
		{"counted lines", model.Finding{Rule: model.RuleDuplicate, Value: 11}, 15 + 0.5*10},
		{"one-off", model.Finding{Rule: model.RuleFlagParam, Value: 1}, 15},
		{"report-only costs nothing", model.Finding{Rule: model.RuleCyclomatic, Value: 40, Limit: 15}, 0},
		{"unknown rule", model.Finding{Rule: "nope", Value: 3}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, tt.want, Cost(tt.f, &c.Rules), 1e-9)
		})
	}
}

func cfg(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Parse(nil, "defaults")
	require.NoError(t, err)
	return c
}

func TestGrades(t *testing.T) {
	bounds := []float64{50, 100, 200, 400}
	for density, want := range map[float64]string{0: "A", 50: "A", 51: "B", 150: "C", 400: "D", 401: "E", 1e6: "E"} {
		assert.Equal(t, want, grade(density, bounds), "density %v", density)
	}
}

func TestOfAndPackages(t *testing.T) {
	c := cfg(t)
	fs := []model.Finding{
		{Rule: model.RuleFlagParam, Package: "a", Value: 1},
		{Rule: model.RuleFlagParam, Package: "a", Value: 1},
		{Rule: model.RuleSetter, Package: "b", Value: 1},
	}
	s := Scale{Rules: &c.Rules, Grades: c.Score.Grades}.Of(fs, 1000)
	assert.InDelta(t, 50, s.DebtMinutes, 1e-9)
	assert.InDelta(t, 50, s.Density, 1e-9)
	assert.Equal(t, "A", s.Grade)

	pkgs := Scale{Rules: &c.Rules, Grades: c.Score.Grades}.Packages(fs, map[string]int{"a": 100, "b": 1000, "clean": 10})
	assert.Equal(t, "D", pkgs["a"].Grade, "30 minutes over 100 lines is 300 per 1,000")
	assert.InDelta(t, 300, pkgs["a"].Density, 1e-9)
	assert.Equal(t, "A", pkgs["b"].Grade)
	assert.Equal(t, model.Score{Lines: 10, Grade: "A"}, pkgs["clean"])
}

// webRules stands in for another language's rule block.
type webRules map[string]*config.Rule

func (w webRules) Get(name string) *config.Rule { return w[name] }

func TestCostTakesAnyRuleLookup(t *testing.T) {
	rules := webRules{"noany": {Enabled: true, Minutes: 4}}
	assert.InDelta(t, 4, Cost(model.Finding{Rule: "noany", Value: 1}, rules), 1e-9)
}
