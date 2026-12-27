package java

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

// pmd skips a live test on a machine without PMD 7.
func pmd(t *testing.T) {
	t.Helper()
	jdk(t)
	if _, err := FindPMD(context.Background()); err != nil {
		t.Skip(err)
	}
}

// pmdOnly checks root with the given settings, duplication off.
func pmdOnly(t *testing.T, root, yaml string) *model.Result {
	t.Helper()
	pmd(t)
	cfg, err := config.Parse([]byte(yaml), "test")
	require.NoError(t, err)
	cfg.Java.Rules.Dupl.Enabled = false
	res, err := Run(context.Background(), cfg, Options{Root: root})
	require.NoError(t, err)
	return res
}

const low = "java: {rules: {gocognit: {min-complexity: 2}}}"

// deep scores 6: an if, one nested in it and one in that.
const deep = "if (hashCode() > 0) { if (hashCode() > 1) { if (hashCode() > 2) { g(); } } }"

// scored are the gocognit findings' functions and values.
func scored(res *model.Result) map[string]int {
	out := map[string]int{}
	for _, f := range res.Findings {
		if f.Rule == model.RuleCognitive {
			out[f.Func] = f.Value
		}
	}
	return out
}

func TestParsePMDReport(t *testing.T) {
	data, err := os.ReadFile("testdata/pmd.json")
	require.NoError(t, err)
	got, err := parsePMD(data)
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, pmdViolation{File: "/copies/0/FooTest.java", Line: 10, Column: 5, Rule: "CognitiveComplexity",
		Message: "The constructor 'FooTest()' has a cognitive complexity of 3, current threshold is 1"}, got[0])
}

func TestParsePMDReportRefusesProcessingErrors(t *testing.T) {
	_, err := parsePMD([]byte(`{"files": [], "processingErrors": [{"filename": "A.java", "message": "boom"}]}`))
	assert.ErrorContains(t, err, "boom")
}

func TestCognitiveComplexityByFunction(t *testing.T) {
	root := repo(t, map[string]string{"T.java": `class T {
	void plain() { ` + deep + ` }
	T() { ` + deep + ` }
	static { if (T.class != null) { if (T.class.hashCode() > 0) { g(); } } }
	record P(int x) { P { if (x > 0) { if (x > 1) { g(); } } } }
	void anonymous() {
		new Thread(new Runnable() { public void run() { ` + deep + ` } }).run();
	}
}
`})
	got := scored(pmdOnly(t, root, low))
	assert.Equal(t, 6, got["T.plain"])
	assert.Equal(t, 6, got["T.T"])
	assert.Equal(t, 3, got["T.static"])
	assert.Equal(t, 3, got["T.P.P"])
	assert.Positive(t, got["T.anonymous"], "the anonymous class counts in its method")
	assert.Len(t, got, 5, "the anonymous class's run is not scored twice")
}

func TestSuppressionsDoNotHide(t *testing.T) {
	root := repo(t, map[string]string{"T.java": `class T {
	@SuppressWarnings("PMD")
	void annotated() { ` + deep + ` }
	void marked() { ` + deep + ` } // NOPMD
}
`})
	got := scored(pmdOnly(t, root, low))
	assert.Len(t, got, 2, got)
}

func TestDeadcodeOnlyWhenAsked(t *testing.T) {
	root := repo(t, map[string]string{"T.java": "class T {\n\tprivate void never() {}\n}\n"})
	assert.Empty(t, pmdOnly(t, root, "").Findings)
	res := pmdOnly(t, root, "java: {rules: {deadcode: {enabled: true}}}")
	require.Len(t, res.Findings, 1)
	f := res.Findings[0]
	assert.Equal(t, []any{model.RuleDeadcode, "T.never", 2}, []any{f.Rule, f.Func, f.Line})
	assert.Empty(t, res.Failing(), "report only")
}

func TestMissingPMDNamesTheFix(t *testing.T) {
	jdk(t)
	t.Setenv("CODEQUALITY_TOOLS", t.TempDir())
	root := repo(t, map[string]string{"A.java": "class A { void f() {} }\n", "pmd": "#!/bin/sh\necho 'PMD 7.0.0 ('\n"})
	require.NoError(t, os.Chmod(filepath.Join(root, "pmd"), 0o755))
	t.Chdir(root)
	java, javac, err := jdkTools()
	require.NoError(t, err)
	t.Setenv("JAVA_HOME", filepath.Dir(filepath.Dir(javac)))
	require.NotEmpty(t, java)
	t.Setenv("PATH", ".") // a pmd in the repository is never run
	cfg, err := config.Parse(nil, "defaults")
	require.NoError(t, err)
	_, err = Run(context.Background(), cfg, Options{Root: root})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "make java-tools")
}

func TestAllExcludedStartsNoTool(t *testing.T) {
	t.Setenv("CODEQUALITY_TOOLS", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("JAVA_HOME", t.TempDir())
	cfg, err := config.Parse([]byte("java: {exclude: ['.']}"), "x")
	require.NoError(t, err)
	res, err := Run(context.Background(), cfg, Options{Root: repo(t, map[string]string{"A.java": "class A {}\n"})})
	require.NoError(t, err)
	assert.Zero(t, res.Files)
}
