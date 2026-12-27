package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTestAssertionsFollowScopes(t *testing.T) {
	src := `package p

import tt "testing"

func helper(t string) { t.Errorf("x") } // t is not a testing handle here

func TestA(t *tt.T) {
	t.Errorf("one")
	t.Run("sub", func(s *tt.T) {
		s.Fatal("two")
		t.Log("not an assertion")
	})
	func(t int) { _ = t }(1)
}

func BenchmarkB(b *tt.B) { b.Fatalf("three") }

func FuzzF(f *tt.F) { f.Error("four") }
`
	cfg := defaults(t)
	fs := testAssertions(parse(t, "p_test.go", src), &cfg.Rules.TestAssert)
	require.Len(t, fs, 4)
	assert.Equal(t, []int{8, 10, 16, 18}, []int{fs[0].Line, fs[1].Line, fs[2].Line, fs[3].Line})
	assert.Equal(t, "TestA", fs[1].Func, "findings in closures belong to the enclosing function")
	assert.Contains(t, fs[1].Message, "s.Fatal")
}

func TestTestAssertionsIgnoreNonTestFiles(t *testing.T) {
	src := "package p\n\nimport \"testing\"\n\nfunc H(t *testing.T) { t.Errorf(\"x\") }\n"
	cfg := defaults(t)
	assert.Empty(t, testAssertions(parse(t, "p.go", src), &cfg.Rules.TestAssert))
	assert.Len(t, testAssertions(parse(t, "p_test.go", src), &cfg.Rules.TestAssert), 1)
}

func TestImportsDeniedOutsideAllowedPaths(t *testing.T) {
	cfg := loadYAML(t, `
rules:
  imports:
    deny:
      - pkg: github.com/spf13/cobra
        allow-in: ['(^|/)cmd/']
        reason: CLI lives in cmd
`)
	src := "package p\n\nimport \"github.com/spf13/cobra\"\n\nvar _ = cobra.Command{}\n"
	fs := imports(parse(t, "pkg/cli/root.go", src), &cfg.Rules.Imports)
	require.Len(t, fs, 1)
	assert.Equal(t, 3, fs[0].Line)
	assert.Contains(t, fs[0].Message, "CLI lives in cmd")
	assert.Empty(t, imports(parse(t, "cmd/tool/root.go", src), &cfg.Rules.Imports))
}

func TestSettersThatStoreDependencies(t *testing.T) {
	src := `package p

type S struct {
	db    Store
	name  string
	log   func(string)
	docks *DockerClient
}

func (s *S) SetStore(db Store) { s.db = db }

func (s *S) SetName(n string) { s.name = n }

func (s *S) SetLog(log func(string)) { s.log = log }

func (s *S) SetDocker(c *DockerClient) { s.docks = c }

func (s *S) setStore(db Store) { s.db = db }
`
	cfg := defaults(t)
	fs := setters(parse(t, "p.go", src), &cfg.Rules.Setter)
	var names []string
	for _, f := range fs {
		names = append(names, f.Func)
	}
	assert.Equal(t, []string{"(*S).SetStore", "(*S).SetLog", "(*S).SetDocker"}, names, "data setters like SetName are fine")
}

func TestFuncFieldsInDepsStructs(t *testing.T) {
	src := `package p

type RunnerDeps struct {
	Now      func() int
	Log, Out func(string)
	Name     string
}

type Options struct{ Hook func() }
`
	cfg := defaults(t)
	fs := funcFields(parse(t, "p.go", src), &cfg.Rules.FuncFields)
	require.Len(t, fs, 3)
	assert.Equal(t, "RunnerDeps", fs[0].Func)
	assert.Contains(t, fs[2].Message, "RunnerDeps.Out")
}
