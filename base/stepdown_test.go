package base

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStepdownCore(t *testing.T) {
	tests := []struct {
		name  string
		units []Unit
		want  []string
	}{
		{"callee below its caller", []Unit{{Name: "a", Line: 1, End: 3, Calls: []string{"b"}}, {Name: "b", Line: 5, End: 7}}, nil},
		{"callee above its caller", []Unit{{Name: "b", Line: 1, End: 3}, {Name: "a", Line: 5, End: 7, Calls: []string{"b"}}}, []string{"b<a"}},
		{"below the first of several callers", []Unit{
			{Name: "a", Line: 1, End: 2, Calls: []string{"c"}}, {Name: "c", Line: 3, End: 4}, {Name: "b", Line: 5, End: 6, Calls: []string{"c"}},
		}, nil},
		{"mutual recursion", []Unit{{Name: "even", Line: 1, End: 2, Calls: []string{"odd"}}, {Name: "odd", Line: 3, End: 4, Calls: []string{"even"}}}, nil},
		{"self recursion", []Unit{{Name: "f", Line: 1, End: 2, Calls: []string{"f"}}}, nil},
		{"used by scope code before the caller ends", []Unit{
			{Name: "b", Line: 1, End: 2, Uses: []int{4}}, {Name: "a", Line: 5, End: 6, Calls: []string{"b"}},
		}, nil},
		{"used by scope code after the caller", []Unit{
			{Name: "b", Line: 1, End: 2, Uses: []int{9}}, {Name: "a", Line: 5, End: 6, Calls: []string{"b"}},
		}, []string{"b<a"}},
		{"a name defined twice", []Unit{
			{Name: "b", Line: 1, End: 2}, {Name: "b", Line: 3, End: 4}, {Name: "a", Line: 5, End: 6, Calls: []string{"b"}},
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, calleesOf(Stepdown(tt.units)))
		})
	}
}

func calleesOf(ms []Misplaced) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Callee.Name+"<"+m.Caller.Name)
	}
	return out
}

func TestStepdownKeepsWhatTheScopeRunsThroughACaller(t *testing.T) {
	units := []Unit{
		{Name: "hint", Line: 1, End: 2},
		{Name: "report", Line: 3, End: 4, Calls: []string{"hint"}, Uses: []int{5}},
		{Name: "other", Line: 6, End: 7, Calls: []string{"hint"}},
	}
	assert.Equal(t, []string{"hint<report"}, calleesOf(Stepdown(units)), "hint can move below report, still above line 5")
	units[1].Uses = []int{9}
	units[0], units[1] = Unit{Name: "hint", Line: 1, End: 2}, Unit{Name: "report", Line: 6, End: 7, Calls: []string{"hint"}, Uses: []int{5}}
	units[2] = Unit{Name: "other", Line: 3, End: 4, Calls: []string{"hint"}}
	assert.Equal(t, []string{"hint<other"}, calleesOf(Stepdown(units)))
	units[2].Line, units[2].End, units[1].Uses = 8, 9, []int{5}
	assert.Empty(t, calleesOf(Stepdown(units)), "the top level runs report, so hint, at line 5")
}
