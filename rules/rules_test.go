package rules

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

func loadYAML(t *testing.T, body string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "codequality.yml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	cfg, err := config.Load(path)
	require.NoError(t, err)
	return cfg
}

func TestComplexityRulesUseGateThresholds(t *testing.T) {
	src := "package p\n\n" + nestedIfs("Deep", 6) + "\n" + nestedIfs("Shallow", 2)
	fs := only(New(defaults(t)).File(parse(t, "p/p.go", src)), model.RuleCognitive, model.RuleNesting)
	require.NotEmpty(t, fs)
	for _, f := range fs {
		assert.Equal(t, "Deep", f.Func)
		assert.Equal(t, "p", f.Package)
	}
	assert.ElementsMatch(t, []string{model.RuleCognitive, model.RuleNesting}, rulesOf(fs))
	cog := fs[0]
	assert.Equal(t, 21, cog.Value, "1+2+3+4+5+6")
	assert.Equal(t, 15, cog.Limit)
	assert.Equal(t, 3, cog.Line)
	assert.Equal(t, 16, cog.EndLine)
}

// only keeps the findings of the named rules.
func only(fs []model.Finding, names ...string) []model.Finding {
	var out []model.Finding
	for _, f := range fs {
		if slices.Contains(names, f.Rule) {
			out = append(out, f)
		}
	}
	return out
}

// nestedIfs builds a function with depth nested ifs.
func nestedIfs(name string, depth int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(x int) {\n", name)
	for i := range depth {
		fmt.Fprintf(&b, "if x > %d {\n", i)
	}
	b.WriteString(strings.Repeat("}\n", depth+1))
	return b.String()
}

func rulesOf(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

func defaults(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Parse(nil, "defaults")
	require.NoError(t, err)
	return cfg
}

func parse(t *testing.T, rel, src string) *source.File {
	t.Helper()
	f, err := source.ParseBytes(token.NewFileSet(), source.Content{Abs: "/repo/" + rel, Rel: rel, Data: []byte(src)})
	require.NoError(t, err)
	return f
}

func TestFunlenCountsStatementsThenLines(t *testing.T) {
	cfg := defaults(t)
	cfg.Rules.Funlen.Statements, cfg.Rules.Funlen.Lines = 3, 4
	tests := []struct {
		name, body, want string
	}{
		{"short", "a := 1\n_ = a", ""},
		{"statements", "a := 1\nif a > 0 {\na++\na++\n}", "4 statements (> 3)"},
		{"closure statements count", "f := func() {\nprintln()\nprintln()\nprintln()\n}\nf()", "5 statements (> 3)"},
		{"comment lines do not count", "// one\n// two\n// three\nprintln()\nprintln()", ""},
		{"lines", "println()\n\nprintln()\n\nprintln()", "5 lines (> 4)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := parse(t, "p.go", "package p\n\nfunc F() {\n"+tt.body+"\n}\n")
			fs := funlen(f, &cfg.Rules.Funlen)
			if tt.want == "" {
				assert.Empty(t, fs)
				return
			}
			require.Len(t, fs, 1)
			assert.Equal(t, tt.want, fs[0].Message)
		})
	}
}

func TestFunlenCanCountComments(t *testing.T) {
	cfg := defaults(t)
	r := cfg.Rules.Funlen
	r.Lines, r.IgnoreComments = 4, false
	f := parse(t, "p.go", "package p\n\nfunc F() {\n// one\n// two\n// three\nprintln()\nprintln()\n}\n")
	fs := funlen(f, &r)
	require.Len(t, fs, 1)
	assert.Equal(t, "5 lines (> 4)", fs[0].Message)
}

func TestRulesCheckTestsUnlessTold(t *testing.T) {
	src := "package p\n\n" + nestedIfs("TestDeep", 6)
	cfg := defaults(t)
	fs := only(New(cfg).File(parse(t, "p/p_test.go", src)), model.RuleCognitive, model.RuleNesting)
	assert.Equal(t, []string{model.RuleCognitive, model.RuleNesting}, rulesOf(fs), "tests meet the same standard")
	cfg.Rules.Gocognit.Tests = false
	fs = only(New(cfg).File(parse(t, "p/p_test.go", src)), model.RuleCognitive, model.RuleNesting)
	assert.Equal(t, []string{model.RuleNesting}, rulesOf(fs))
}

func TestFilesRunsInParallelAndSorts(t *testing.T) {
	var files []*source.File
	for _, name := range []string{"b.go", "a.go"} {
		files = append(files, parse(t, name, "package p\n\n"+nestedIfs("F", 6)))
	}
	fs := only(New(defaults(t)).Files(files), model.RuleCognitive, model.RuleNesting)
	require.Len(t, fs, 4)
	assert.Equal(t, "a.go", fs[0].File)
	assert.Equal(t, "b.go", fs[3].File)
}
