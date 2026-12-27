package llm

import (
	"context"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pkg/errors"
)

// Provider names for Settings.Provider. Auto tries opencode, then the
// OpenAI-compatible endpoint, then skips with a note.
const (
	ProviderAuto     = "auto"
	ProviderOpencode = "opencode"
	ProviderOpenAI   = "openai"
	ProviderCommand  = "command"
	ProviderAgent    = "agent"
)

// Settings say where the slow path may send its questions.
type Settings struct {
	Provider      string // auto, opencode, openai ("api" is an alias) or command
	OpencodeModel string // provider/model#variant for opencode; "" for its default
	OpencodeAgent string // agent opencode runs: a read-only one
	Endpoint      Endpoint
	Command       []string    // argv of the command provider
	Agent         AgentConfig // the agent provider's preset and adaptations
	Dir           string      // repository root, where opencode and the command run
	Timeout       time.Duration
	// LookPath finds a binary; exec.LookPath unless a test replaces it.
	LookPath func(string) (string, error)
	// Models lists opencode's models as provider/model; by default it runs
	// "opencode models".
	Models func(bin string) ([]string, error)
}

// Factory builds a provider's Completer from the settings, or returns nil
// and the reason it cannot be used (not installed, not configured).
type Factory func(Settings) (Completer, string)

// providers are the backends Choose can pick by name. Register adds more.
var providers = map[string]Factory{
	ProviderOpencode: func(s Settings) (Completer, string) { return s.opencode() },
	ProviderOpenAI:   func(s Settings) (Completer, string) { return s.openai() },
	ProviderCommand:  func(s Settings) (Completer, string) { return s.command() },
	ProviderAgent:    func(s Settings) (Completer, string) { return s.agent() },
}

// Register makes a provider selectable by name (llm.provider in the config,
// or --llm-provider). It replaces a provider of the same name.
func Register(name string, f Factory) {
	providers[name] = f
}

// Choice is the backend Choose picked (nil when the slow path is skipped)
// and a note naming it, or why the slow path is skipped.
type Choice struct {
	Model Completer
	Note  string
}

// Choose picks the model backend; only an unknown provider is an error.
func Choose(s Settings) (Choice, error) {
	if s.LookPath == nil {
		s.LookPath = exec.LookPath
	}
	if s.Models == nil {
		s.Models = opencodeModels
	}
	name := s.Provider
	switch name {
	case ProviderAuto, "":
		c, note := s.auto()
		return Choice{Model: c, Note: note}, nil
	case "api":
		name = ProviderOpenAI
	}
	f, ok := providers[name]
	if !ok {
		return Choice{}, errors.Errorf("unknown llm provider %q: use %s", s.Provider, strings.Join(Providers(), ", "))
	}
	c, why := f(s)
	if c == nil {
		return Choice{Note: "llm: skipped: " + why}, nil
	}
	return Choice{Model: c, Note: "llm: using " + describe(name, s)}, nil
}

// Providers lists the selectable provider names, for help and errors.
func Providers() []string {
	names := []string{ProviderAuto}
	for n := range providers {
		names = append(names, n)
	}
	sort.Strings(names[1:])
	return names
}

// auto prefers opencode, then the endpoint, else skips with a note.
func (s Settings) auto() (Completer, string) {
	oc, why := s.opencode()
	if oc != nil {
		return oc, "llm: using opencode"
	}
	if c, _ := s.openai(); c != nil {
		return c, "llm: using endpoint " + s.Endpoint.URL + " (" + why + ")"
	}
	return nil, "llm: skipped: " + why + ", and no endpoint is set (--llm-url, --llm-model)"
}

func describe(name string, s Settings) string {
	switch name {
	case ProviderOpenAI:
		return "endpoint " + s.Endpoint.URL
	case ProviderCommand:
		return "command " + s.Command[0]
	case ProviderAgent:
		return "agent " + s.Agent.Name
	}
	return name
}

// opencode returns the opencode backend, or nil and the reason it cannot be
// used: not installed, or without the wanted model.
func (s Settings) opencode() (Completer, string) {
	bin, err := s.LookPath("opencode")
	if err != nil {
		return nil, "opencode is not installed"
	}
	if s.OpencodeModel != "" {
		want := strings.SplitN(s.OpencodeModel, "#", 2)[0]
		models, err := s.Models(bin)
		if err != nil || !slices.Contains(models, want) {
			return nil, "opencode has no model " + want
		}
	}
	return NewOpencode(OpencodeConfig{Bin: bin, Model: s.OpencodeModel, Agent: s.OpencodeAgent, Dir: s.Dir, Timeout: s.Timeout}), ""
}

// opencodeModels lists opencode's models, one provider/model per line.
func opencodeModels(bin string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "models").Output()
	if err != nil {
		return nil, errors.Wrap(err, "opencode models")
	}
	return strings.Fields(string(out)), nil
}

func (s Settings) openai() (Completer, string) {
	if s.Endpoint.URL == "" || s.Endpoint.Model == "" {
		return nil, "no endpoint is set (--llm-url, --llm-model)"
	}
	return NewClient(s.Endpoint, s.Timeout), ""
}

func (s Settings) command() (Completer, string) {
	if len(s.Command) == 0 {
		return nil, "no command is set (llm.command)"
	}
	bin, err := s.LookPath(s.Command[0])
	if err != nil {
		return nil, "command " + s.Command[0] + " is not found"
	}
	return NewCommand(append([]string{bin}, s.Command[1:]...), s.Dir, s.Timeout), ""
}
