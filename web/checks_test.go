package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

func TestNameProblem(t *testing.T) {
	tests := []struct {
		rel   string
		facts lintFile
		want  string
	}{
		{"src/user-card.vue", lintFile{}, ""},
		{"src/vite.config.ts", lintFile{}, ""},
		{"src/user-card.spec.ts", lintFile{}, ""},
		{"src/UserCard.vue", lintFile{}, "UserCard.vue is not kebab-case"},
		{"src/user_card.ts", lintFile{}, "user_card.ts is not kebab-case"},
		{"src/use-cart-items.ts", lintFile{Exports: []string{"useCartItems"}}, ""},
		{"src/use-cart.ts", lintFile{Exports: []string{"useBasket"}}, "use-cart.ts should export useCart"},
		{"src/use-cart.test.ts", lintFile{}, ""},
		{"src/use-cart.dom.test.ts", lintFile{}, ""},
		{"src/cart-store.spec.ts", lintFile{}, ""},
		{"src/cart-store.ts", lintFile{Stores: true}, ""},
		{"src/cart-store.ts", lintFile{}, "cart-store.ts does not define a store (defineStore)"},
	}
	for _, tt := range tests {
		t.Run(tt.rel, func(t *testing.T) {
			assert.Equal(t, tt.want, nameProblem(tt.rel, tt.facts))
		})
	}
}

func TestOutOfOrder(t *testing.T) {
	order := []string{"imports", "props", "state", "computed", "functions"}
	bad, first := outOfOrder(sections("imports", "props", "functions", "state", "computed", "other"), order)
	assert.Equal(t, 2, bad)
	assert.Equal(t, "state", first.Section)
	bad, _ = outOfOrder(sections("imports", "types", "props", "state"), order)
	assert.Zero(t, bad, "sections the order does not name are ignored")
}

func sections(names ...string) []section {
	out := make([]section, len(names))
	for i, n := range names {
		out[i] = section{Section: n, Line: i + 1}
	}
	return out
}

func TestLayoutNotesProposeAConsensus(t *testing.T) {
	facts := map[string]lintFile{
		"a": {Layout: sections("imports", "props", "state", "functions")},
		"b": {Layout: sections("imports", "props", "state", "functions")},
		"c": {Layout: sections("imports", "state", "props", "functions")},
		"d": {},
	}
	notes := layoutNotes(facts)
	require.Len(t, notes, 3)
	assert.Equal(t, "view layout: consensus order imports > props > state > functions; 2 of 3 <script setup> components follow it", notes[0])
	assert.Equal(t, "view layout: 2 components use imports > props > state > functions", notes[1])
}

func TestLintFindingsMapsAndFilters(t *testing.T) {
	rules := config.Default().Frontend.Rules
	rules.Funlen.Tests = false
	f := &File{Abs: "/r/src/old.vue", Rel: "src/old.vue", Dir: "src"}
	test := &File{Abs: "/r/src/old.spec.ts", Rel: "src/old.spec.ts", Dir: "src", IsTest: true}
	out := &lintOutput{Files: []lintFile{
		{File: f.Abs, Findings: []lintResult{
			{Rule: "apistyle", Line: 5}, {Rule: "apistyle", Line: 9, Func: "data"},
			{Rule: "gocognit", Line: 12, Func: "load", Value: 20, Limit: 15, Message: "engine text"},
			{Rule: "nestif", Line: 14, Func: "load", Value: 5, Limit: 4},
		}},
		{File: test.Abs, Findings: []lintResult{{Rule: "funlen", Line: 1, Value: 90, Limit: 60, Message: "too many lines (90)"}}},
	}}
	fs := lintFindings(out, map[string]*File{f.Abs: f, test.Abs: test}, &rules)
	require.Len(t, fs, 3, "funlen does not apply to tests when its tests are off")
	assert.Equal(t, "cognitive complexity 20 (> 15)", fs[0].Message)
	assert.Equal(t, "blocks nested 5 deep (>= 4)", fs[1].Message)
	api := fs[2]
	assert.Equal(t, model.RuleAPIStyle, api.Rule)
	assert.Equal(t, 2, api.Value, "one finding per component")
	assert.Empty(t, api.Func)
	assert.Equal(t, "src", api.Package)
}

func TestFunlenMessageNamesTheUnit(t *testing.T) {
	assert.Equal(t, "75 lines (> 60)", message(lintResult{Rule: "funlen", Value: 75, Limit: 60, Message: "too many lines"}))
	assert.Equal(t, "45 statements (> 40)", message(lintResult{Rule: "funlen", Value: 45, Limit: 40, Message: "too many statements"}))
	assert.Equal(t, "as is", message(lintResult{Rule: "earlyreturn", Message: "as is"}))
}

func TestDeadFindingNamesTheExport(t *testing.T) {
	fd := deadFinding("src/web/lib/a.ts", knipItem{Name: "helper", Line: 4}, "export")
	assert.Equal(t, "helper", fd.Func)
	assert.Equal(t, "src/web/lib", fd.Package)
	assert.Equal(t, "unused export helper", fd.Message)
	file := deadFinding("src/web/lib/b.ts", knipItem{Name: "src/web/lib/b.ts"}, "file")
	assert.Empty(t, file.Func)
	assert.Equal(t, 1, file.Line)
}

func TestProjectOfPicksTheDeepest(t *testing.T) {
	projects := []string{"src/web", "src/web/admin/"}
	assert.Equal(t, "src/web/admin", projectOf(projects, "src/web/admin/a.vue"))
	assert.Equal(t, "src/web", projectOf(projects, "src/web/app/a.vue"))
	assert.Empty(t, projectOf(projects, "doc/a.vue"))
}

func TestProjectOfMatchesARootProject(t *testing.T) {
	for _, root := range []string{".", "./"} {
		assert.Equal(t, ".", projectOf([]string{root}, "src/a.ts"), root)
		assert.Equal(t, ".", projectOf([]string{root}, "a.vue"), root)
		assert.Equal(t, "web", projectOf([]string{root, "./web/"}, "web/b.vue"), root)
		assert.Equal(t, ".", projectOf([]string{"web", root}, "doc/c.vue"), root)
	}
}

func TestComposableName(t *testing.T) {
	assert.Equal(t, "useCartItems", composableName("use-cart-items"))
}

func TestCheckedByHonoursTests(t *testing.T) {
	r := &config.Rule{Enabled: true}
	assert.True(t, (&File{Rel: "a.ts"}).checkedBy(r))
	assert.False(t, (&File{Rel: "a.spec.ts", IsTest: true}).checkedBy(r))
	r.Tests = true
	assert.True(t, (&File{Rel: "a.spec.ts", IsTest: true}).checkedBy(r))
}

// A plugin the checker no longer runs is unused unless the project uses it.
func TestOwnToolsAreNotUnusedDependencies(t *testing.T) {
	got := withoutOwnTools([]knipItem{{Name: "eslint"}, {Name: "eslint-plugin-sonarjs"}, {Name: "knip"}})
	assert.Equal(t, []knipItem{{Name: "eslint-plugin-sonarjs"}}, got)
}
