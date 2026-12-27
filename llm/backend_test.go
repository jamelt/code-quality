package llm

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChoosePrefersOpencode(t *testing.T) {
	dir := fakeOpencode(t, "", 0)
	choice, err := Choose(settings(dir, "http://h/v1"))
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Equal(t, "llm: using opencode", note)
	assert.IsType(t, &Opencode{}, c)
	assert.Equal(t, "opencode (default model)", c.Model())
}

func settings(dir, url string) Settings {
	return Settings{
		Provider: ProviderAuto, OpencodeAgent: "plan", Endpoint: Endpoint{URL: url, Model: "qwen"}, Dir: dir, Timeout: 5 * time.Second,
		LookPath: func(name string) (string, error) {
			p := filepath.Join(dir, name)
			if _, err := os.Stat(p); err != nil {
				return "", err
			}
			return p, nil
		},
	}
}

// fakeOpencode writes an executable "opencode" script into a new directory
// that prints out (and saves its arguments to args.txt), then exits code.
func fakeOpencode(t *testing.T, out string, code int) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + filepath.Join(dir, "args.txt") + "\"\ncat <<'OUT'\n" + out + "\nOUT\nexit " + string(rune('0'+code)) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "opencode"), []byte(script), 0o755))
	return dir
}

func TestChooseFallsBackToTheEndpoint(t *testing.T) {
	choice, err := Choose(settings(t.TempDir(), "http://h/v1"))
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Equal(t, "llm: using endpoint http://h/v1 (opencode is not installed)", note)
	assert.IsType(t, &Client{}, c)
}

func TestChooseSkipsWithANote(t *testing.T) {
	choice, err := Choose(settings(t.TempDir(), ""))
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Nil(t, c)
	assert.Equal(t, "llm: skipped: opencode is not installed, and no endpoint is set (--llm-url, --llm-model)", note)
}

func TestChooseNeedsOpencodeToHaveTheModel(t *testing.T) {
	s := settings(fakeOpencode(t, "", 0), "http://models/v1")
	s.OpencodeModel = "shared/qwen#medium"
	s.Models = func(string) ([]string, error) { return []string{"other/qwen", "shared/qwen"}, nil }
	choice, err := Choose(s)
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.IsType(t, &Opencode{}, c, "the variant is ignored when matching")
	assert.Equal(t, "llm: using opencode", note)

	s.Models = func(string) ([]string, error) { return []string{"openai/gpt"}, nil }
	choice, err = Choose(s)
	c, note = choice.Model, choice.Note
	require.NoError(t, err)
	assert.IsType(t, &Client{}, c, "an opencode without the model falls back to the endpoint")
	assert.Equal(t, "llm: using endpoint http://models/v1 (opencode has no model shared/qwen)", note)

	s.Endpoint.URL = ""
	choice, err = Choose(s)
	c, note = choice.Model, choice.Note
	require.NoError(t, err)
	assert.Nil(t, c)
	assert.Equal(t, "llm: skipped: opencode has no model shared/qwen, and no endpoint is set (--llm-url, --llm-model)", note)
}

func TestChooseHonoursAForcedBackend(t *testing.T) {
	s := settings(fakeOpencode(t, "", 0), "http://h/v1")
	s.Provider = ProviderOpenAI
	choice, err := Choose(s)
	require.NoError(t, err)
	assert.IsType(t, &Client{}, choice.Model, "api skips an installed opencode")

	s = settings(t.TempDir(), "http://h/v1")
	s.Provider = ProviderOpencode
	choice, err = Choose(s)
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Nil(t, c)
	assert.Equal(t, "llm: skipped: opencode is not installed", note)

	s.Provider = "magic"
	_, err = Choose(s)
	assert.ErrorContains(t, err, "unknown llm provider")
}

func TestOpencodeCompleteFindsTheAnswerInTheChatter(t *testing.T) {
	out := `> plan · qwen3.8-27b
$ grep -n "{" a.go
{"findings": [{"rule": "llm-naming", "line": 3, "message": "draft"}]}
Final answer:
{"findings": [{"rule": "llm-naming", "line": 4, "message": "final"}]}
Done.`
	dir := fakeOpencode(t, out, 0)
	o := NewOpencode(OpencodeConfig{Bin: filepath.Join(dir, "opencode"), Model: "other/qwen#medium", Agent: "plan", Dir: dir, Timeout: 5 * time.Second})
	reply, err := o.Complete(context.Background(), "sys", "look at this")
	require.NoError(t, err)
	assert.JSONEq(t, `{"findings": [{"rule": "llm-naming", "line": 4, "message": "final"}]}`, reply)

	args, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	require.NoError(t, err)
	for _, want := range []string{"run", "--agent\nplan", "--archived", "--model\nother/qwen#medium", "Do not use any tools"} {
		assert.Contains(t, string(args), want)
	}
}

func TestOpencodeFailureIsUnavailable(t *testing.T) {
	dir := fakeOpencode(t, "server not running", 1)
	o := NewOpencode(OpencodeConfig{Bin: filepath.Join(dir, "opencode"), Model: "", Agent: "plan", Dir: dir, Timeout: 5 * time.Second})
	_, err := o.Complete(context.Background(), "sys", "q")
	assert.ErrorIs(t, err, ErrUnavailable)
}

func TestRunThroughOpencodeEndToEnd(t *testing.T) {
	dir := fakeOpencode(t, `{"findings":[{"rule":"llm-comments","line":11,"message":"stale"}]}`, 0)
	cache, err := NewCache(t.TempDir())
	require.NoError(t, err)
	r := NewRunner(NewOpencode(OpencodeConfig{Bin: filepath.Join(dir, "opencode"), Model: "", Agent: "plan", Dir: dir, Timeout: 5 * time.Second}), cache, 5)
	adv, err := r.Run(context.Background(), []Check{check(cand("A"))})
	fs, notes := adv.Findings, adv.Notes
	require.NoError(t, err)
	require.Len(t, fs, 1)
	assert.Equal(t, "stale", fs[0].Message)
	assert.Equal(t, "llm: 1 calls to opencode (default model), 0 answers from cache, 0 unreadable", notes[0])
}

func TestCommandProviderPassesTheQuestionOnStdin(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\ncat > \"" + filepath.Join(dir, "in.json") + "\"\n" +
		"echo 'thinking...'\necho '{\"findings\": [{\"rule\": \"llm-naming\", \"line\": 2, \"message\": \"ok\"}]}'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "my-llm"), []byte(script), 0o755))
	s := settings(dir, "")
	s.Provider = ProviderCommand
	s.Command = []string{"my-llm", "--fast"}
	choice, err := Choose(s)
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Equal(t, "llm: using command my-llm", note)
	assert.Equal(t, "command my-llm --fast", c.Model())

	reply, err := c.Complete(context.Background(), "sys", "q")
	require.NoError(t, err)
	assert.JSONEq(t, `{"findings": [{"rule": "llm-naming", "line": 2, "message": "ok"}]}`, reply)
	in, err := os.ReadFile(filepath.Join(dir, "in.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"system": "sys", "user": "q"}`, string(in))
}

func TestCommandProviderNeedsACommand(t *testing.T) {
	s := settings(t.TempDir(), "")
	s.Provider = ProviderCommand
	choice, err := Choose(s)
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Nil(t, c)
	assert.Equal(t, "llm: skipped: no command is set (llm.command)", note)
}

func TestRegisteredProviderIsSelectable(t *testing.T) {
	Register("fake", func(Settings) (Completer, string) { return NewClient(Endpoint{URL: "u", Model: "m"}, time.Second), "" })
	t.Cleanup(func() { delete(providers, "fake") })
	s := settings(t.TempDir(), "")
	s.Provider = "fake"
	choice, err := Choose(s)
	c, note := choice.Model, choice.Note
	require.NoError(t, err)
	assert.Equal(t, "m", c.Model())
	assert.Equal(t, "llm: using fake", note)
}
