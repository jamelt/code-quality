package llm

import (
	"bytes"
	"context"
	_ "embed"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"
)

// agentPresets is how to run each supported agent CLI for one read-only,
// non-interactive answer.
//
//go:embed agents.yml
var agentPresets []byte

// AgentPreset runs one agent CLI: Bin with Args, where "{prompt}" is
// replaced by the question (or, with Stdin, the question goes to stdin) and
// "{options}" by the model flag and the user's extra arguments (appended
// when the preset has no "{options}"). ModelFlag names the CLI's model flag.
type AgentPreset struct {
	Bin       string   `yaml:"bin"`
	Args      []string `yaml:"args"`
	Stdin     bool     `yaml:"stdin"`
	ModelFlag string   `yaml:"model-flag"`
	Note      string   `yaml:"note"`
}

// AgentConfig picks a preset and adapts it: Model is passed with the
// preset's model flag, Args are appended to its arguments.
type AgentConfig struct {
	Name, Model string
	Args        []string
}

// Agent asks an agent CLI (a coding-agent harness such as Claude Code,
// Codex or Gemini CLI) instead of a model server, so the user's own agent
// setup (login, model, provider) does the talking. Presets run it read-only.
type Agent struct {
	name    string
	argv    []string
	stdin   bool
	dir     string
	timeout time.Duration
}

// agent builds the agent backend, or nil and the reason it cannot be used.
func (s Settings) agent() (Completer, string) {
	if s.Agent.Name == "" {
		return nil, "no agent is set (llm.agent: " + strings.Join(AgentNames(), ", ") + ")"
	}
	presets, err := AgentPresets()
	if err != nil {
		return nil, err.Error()
	}
	p, ok := presets[s.Agent.Name]
	if !ok {
		return nil, "unknown agent " + s.Agent.Name + " (use " + strings.Join(AgentNames(), ", ") + ", or provider: command)"
	}
	bin, err := s.LookPath(p.Bin)
	if err != nil {
		return nil, p.Bin + " is not installed"
	}
	argv := append([]string{bin}, withOptions(p, s.Agent)...)
	return &Agent{name: s.Agent.Name, argv: argv, stdin: p.Stdin, dir: s.Dir, timeout: s.Timeout}, ""
}

// AgentPresets lists the built-in presets by name.
func AgentPresets() (map[string]AgentPreset, error) {
	var out map[string]AgentPreset
	return out, errors.Wrap(yaml.Unmarshal(agentPresets, &out), "agent presets")
}

// AgentNames lists the built-in agent names, sorted.
func AgentNames() []string {
	presets, _ := AgentPresets()
	names := make([]string, 0, len(presets))
	for n := range presets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// withOptions puts the model flag and extra arguments where the preset's
// "{options}" marker is, or at the end.
func withOptions(p AgentPreset, c AgentConfig) []string {
	var opts []string
	if c.Model != "" && p.ModelFlag != "" {
		opts = append(opts, p.ModelFlag, c.Model)
	}
	opts = append(opts, c.Args...)
	i := slices.Index(p.Args, "{options}")
	if i < 0 {
		return append(slices.Clone(p.Args), opts...)
	}
	return slices.Concat(p.Args[:i], opts, p.Args[i+1:])
}

// Agent

// Model names the agent and its arguments, for cache keys and notes.
func (a *Agent) Model() string {
	return "agent " + a.name + " " + strings.Join(a.argv[1:], " ")
}

// Complete asks one question and returns the answer's JSON object.
func (a *Agent) Complete(ctx context.Context, system, user string) (string, error) {
	prompt := system + "\n\n" + user + "\n\nDo not use any tools and do not change any files: answer only from the code above, with the JSON object alone."
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	argv := slices.Clone(a.argv)
	for i, arg := range argv {
		argv[i] = strings.ReplaceAll(arg, "{prompt}", prompt)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = a.dir
	if a.stdin {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", errors.Wrapf(ErrUnavailable, "%s: %v: %.200s", a.name, err, strings.TrimSpace(stderr.String()))
	}
	return lastAnswer(string(out)), nil
}
