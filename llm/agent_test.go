package llm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryAgentPresetTakesThePromptOnce(t *testing.T) {
	presets, err := AgentPresets()
	require.NoError(t, err)
	for _, name := range []string{"claude", "codex", "gemini", "opencode", "kilo", "pi", "goose", "aider", "grok"} {
		p, ok := presets[name]
		require.True(t, ok, name)
		assert.NotEmpty(t, p.Bin, name)
		assert.NotEmpty(t, p.ModelFlag, name)
		n := 0
		for _, a := range p.Args {
			n += strings.Count(a, "{prompt}")
		}
		assert.Equal(t, 1, n, "%s passes the prompt exactly once", name)
	}
	for _, unsafe := range []string{"cline", "openhands", "warp"} {
		assert.NotContains(t, presets, unsafe, "no read-only headless mode, so no preset")
	}
}

func TestOptionsGoWhereThePresetSays(t *testing.T) {
	p := AgentPreset{Args: []string{"-p", "{prompt}", "--tools", "Read", "{options}"}, ModelFlag: "--model"}
	got := withOptions(p, AgentConfig{Model: "m1", Args: []string{"--x"}})
	assert.Equal(t, []string{"-p", "{prompt}", "--tools", "Read", "--model", "m1", "--x"}, got)

	p = AgentPreset{Args: []string{"run", "{prompt}"}, ModelFlag: "-m"}
	assert.Equal(t, []string{"run", "{prompt}", "-m", "m2"}, withOptions(p, AgentConfig{Model: "m2"}), "no marker: appended")
}

func TestAgentRunsTheCLIReadOnly(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + filepath.Join(dir, "args.txt") + "\"\n" +
		"echo 'Thinking...'\necho '{\"findings\": [{\"rule\": \"llm-naming\", \"line\": 3, \"message\": \"vague\"}]}'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755))
	s := settings(dir, "")
	s.Provider = ProviderAgent
	s.Agent = AgentConfig{Name: "claude", Model: "sonnet"}
	choice, err := Choose(s)
	require.NoError(t, err)
	require.NotNil(t, choice.Model)
	assert.Equal(t, "llm: using agent claude", choice.Note)

	reply, err := choice.Model.Complete(context.Background(), "sys", "look at f")
	require.NoError(t, err)
	assert.JSONEq(t, `{"findings": [{"rule": "llm-naming", "line": 3, "message": "vague"}]}`, reply)
	args, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	require.NoError(t, err)
	for _, want := range []string{"-p", "Read,Grep,Glob", "dontAsk", "--model\nsonnet", "look at f", "do not change any files"} {
		assert.Contains(t, string(args), want)
	}
}

func TestAgentProblemsAreNotes(t *testing.T) {
	s := settings(t.TempDir(), "")
	s.Provider = ProviderAgent
	choice, err := Choose(s)
	require.NoError(t, err)
	assert.Contains(t, choice.Note, "no agent is set")

	s.Agent.Name = "cline"
	choice, _ = Choose(s)
	assert.Contains(t, choice.Note, "unknown agent cline")

	s.Agent.Name = "codex"
	choice, _ = Choose(s)
	assert.Equal(t, "llm: skipped: codex is not installed", choice.Note)
}
