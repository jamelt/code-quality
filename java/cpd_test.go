package java

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

// copyOf is a class whose one method repeats the same work in every class.
func copyOf(class, before string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "class %s {\n%s    int f(int a, int b) {\n", class, before)
	for i := range 8 {
		fmt.Fprintf(&b, "        int v%d = a + %d; if (v%d > b) { b += v%d; }\n", i, i, i, i)
	}
	b.WriteString("        return b;\n    }\n}\n")
	return b.String()
}

// clones runs only duplication over the files and returns its findings.
func clones(t *testing.T, files map[string]string) []model.Finding {
	t.Helper()
	pmd(t)
	cfg, err := config.Parse([]byte("java: {rules: {gocognit: {enabled: false}}}"), "x")
	require.NoError(t, err)
	res, err := Run(context.Background(), cfg, Options{Root: repo(t, files)})
	require.NoError(t, err)
	var out []model.Finding
	for _, f := range res.Findings {
		if f.Rule == model.RuleDuplicate {
			out = append(out, f)
		}
	}
	return out
}

func TestParseCPDReport(t *testing.T) {
	data, err := os.ReadFile("testdata/cpd.xml")
	require.NoError(t, err)
	got, err := parseCPD(data)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Len(t, got[0], 3)
	assert.Equal(t, cloneSite{Path: "/copies/0/B.java", Line: 1, End: 13}, got[0][1])
}

func TestThreeCopiesAreThreeFindings(t *testing.T) {
	got := clones(t, map[string]string{"A.java": copyOf("A", ""), "B.java": copyOf("B", ""), "C.java": copyOf("C", "")})
	require.Len(t, got, 3)
	assert.Equal(t, "A.java", got[0].File)
	assert.Contains(t, got[0].Message, "duplicate B.java:")
	assert.Contains(t, got[2].Message, "duplicate A.java:")
	assert.Equal(t, got[0].EndLine-got[0].Line+1, got[0].Value)
}

func TestCopyWithinOneFileInOneFunction(t *testing.T) {
	body := copyOf("A", "")
	method := body[strings.Index(body, "    int f("):strings.LastIndex(body, "}")]
	got := clones(t, map[string]string{"A.java": "class A {\n" + method + strings.Replace(method, "int f(", "int g(", 1) + "}\n"})
	require.Len(t, got, 2)
	assert.ElementsMatch(t, []string{"A.f", "A.g"}, []string{got[0].Func, got[1].Func})
}

func TestMarkersDoNotHideACopy(t *testing.T) {
	for _, marker := range []string{"    // CPD-OFF\n", "    @SuppressWarnings(\"CPD-START\")\n"} {
		got := clones(t, map[string]string{"A.java": copyOf("A", marker), "B.java": copyOf("B", marker)})
		assert.Len(t, got, 2, marker)
	}
}

func TestSharedCommentsAndImportsAreNotCopies(t *testing.T) {
	header := "/*\n" + strings.Repeat(" * Licensed under the licence of the example project, see its file.\n", 30) + " */\n"
	imports := ""
	for i := range 40 {
		imports += fmt.Sprintf("import com.example.pkg%d.Type%d;\n", i, i)
	}
	assert.Empty(t, clones(t, map[string]string{
		"A.java": header + imports + "class A { int a; }\n",
		"B.java": header + imports + "class B { long b; }\n",
	}))
}
