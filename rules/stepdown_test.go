package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStepdownInGo(t *testing.T) {
	src := `package p

func helper() int { return 1 }

type T struct{ n int }

func (t *T) size() int { return t.n }

func Run(t *T) int {
	helper := 2 // a local of the same name
	return helper + t.size()
}

func (t *T) Total() int { return t.size() + helper() + t.inner().n }

func (t *T) inner() *T { return t }

func Build() T { return T{n: helper()} }
`
	var got []string
	for _, f := range stepdown(parse(t, "p.go", src), nil) {
		got = append(got, f.Func)
	}
	assert.Equal(t, []string{"helper", "(*T).size"}, got)
}
