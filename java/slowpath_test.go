package java

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/llm"
)

// asked is a model that records its prompts and raises one point each time.
type asked struct{ prompts []string }

func (a *asked) Complete(_ context.Context, _, user string) (string, error) {
	a.prompts = append(a.prompts, user)
	return `{"findings": [{"line": 2, "message": "advice"}]}`, nil
}

func (a *asked) Model() string { return "fake" }

// with is the prompts that contain text.
func (a *asked) with(text string) []string {
	var out []string
	for _, p := range a.prompts {
		if strings.Contains(p, text) {
			out = append(out, p)
		}
	}
	return out
}

func TestAdviceAsksReviewSplitAndReuse(t *testing.T) {
	jdk(t)
	cfg, err := config.Parse([]byte(`llm: {index: ['^shared/']}
java: {rules: {funlen: {statements: 1}, gocognit: {enabled: false}, dupl: {enabled: false}}}`), "x")
	require.NoError(t, err)
	root := repo(t, map[string]string{
		"app/A.java":       "class A {\n    void big(int v) { g(v); g(v); }\n}\n",
		"app/ATest.java":   "class ATest {\n    void secretTest() { g(); g(); }\n}\n",
		"shared/Util.java": "public class Util {\n    /** Keeps v in range. */\n    public static int clamp(int v) { return v; }\n}\n",
	})
	model := &asked{}
	cache, err := llm.NewCache(t.TempDir())
	require.NoError(t, err)
	res, err := Run(context.Background(), cfg, Options{Root: root, LLM: llm.NewRunner(model, cache, 20)})
	require.NoError(t, err)

	assert.NotEmpty(t, model.with("for two things only"), "review")
	assert.NotEmpty(t, model.with("over the project's complexity or length limits"), "split")
	reuse := model.with("may rebuild something")
	require.NotEmpty(t, reuse)
	assert.Contains(t, reuse[0], "- Util.clamp(int) (shared/Util.java) — Keeps v in range.")
	assert.Empty(t, model.with("secretTest"), "tests are never sent")

	var advice []string
	for _, f := range res.Findings {
		if strings.HasPrefix(f.Rule, "llm-") {
			advice = append(advice, f.Rule)
			assert.True(t, res.ReportOnly[f.Rule], f.Rule)
		}
	}
	assert.Contains(t, advice, "llm-reuse")
	assert.Contains(t, advice, "llm-split")
}
