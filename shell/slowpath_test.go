package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/llm"
	"codequality/model"
)

// scriptedModel answers every question with one llm-split finding.
type scriptedModel struct{ asked []string }

func (m *scriptedModel) Complete(_ context.Context, _, user string) (string, error) {
	m.asked = append(m.asked, user)
	return `{"findings":[{"rule":"llm-split","line":5,"message":"move the echo loop into print_lines"}]}`, nil
}

func (m *scriptedModel) Model() string { return "scripted" }

func TestLLMAsksAboutTheChangedBashFunctions(t *testing.T) {
	dir := gitRepo(t, map[string]string{"tools/run": script(map[string]int{"old": 45})})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tools/run"), []byte(script(map[string]int{"old": 45, "fresh": 45})), 0o755))
	cache, err := llm.NewCache(t.TempDir())
	require.NoError(t, err)
	m := &scriptedModel{}
	opts := Options{Root: dir, Paths: []string{dir}, DiffRef: "main", LLM: llm.NewRunner(m, cache, 5), Notes: []string{"llm: using scripted"}}

	res, err := Run(context.Background(), noTools(t), opts)
	require.NoError(t, err)
	require.Len(t, m.asked, 2, "a review and a split of the one changed function")
	assert.Contains(t, m.asked[0], "fresh()")
	assert.NotContains(t, m.asked[0], "old()", "unchanged functions are not sent")
	assert.Contains(t, res.Notes, "llm: using scripted")
	var advice []model.Finding
	for _, f := range res.New {
		if strings.HasPrefix(f.Rule, "llm-") {
			advice = append(advice, f)
		}
	}
	require.Len(t, advice, 2, "both answers are listed as new in a ratchet run")
	assert.Equal(t, "tools/run", advice[0].File)
	assert.True(t, res.ReportOnly[model.RuleLLMSplit], "advice never fails a run")
}
