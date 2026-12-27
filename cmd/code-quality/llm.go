package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/llm"
)

// slowPath is the model runner (nil when --llm is off or no backend is
// available) and notes for the report.
type slowPath struct {
	runner *llm.Runner
	notes  []string
}

// newSlowPath builds the model runner when --llm is set. With no backend
// available it has no runner, only a note: the slow path is optional and
// never fails a run.
func newSlowPath(f flags, cfg *config.Config, root string) (slowPath, error) {
	if !f.llm {
		return slowPath{}, nil
	}
	key, err := apiKey(cfg.LLM)
	if err != nil {
		return slowPath{}, err
	}
	choice, err := llm.Choose(llm.Settings{
		Provider:      firstSet(f.llmProvider, cfg.LLM.Provider),
		OpencodeModel: firstSet(f.opencodeModel, cfg.LLM.OpencodeModel),
		OpencodeAgent: cfg.LLM.OpencodeAgent,
		Endpoint: llm.Endpoint{
			URL:    firstSet(f.llmURL, cfg.LLM.URL),
			Model:  firstSet(f.llmModel, cfg.LLM.Model),
			APIKey: key,
		},
		Command: cfg.LLM.Command,
		Agent: llm.AgentConfig{
			Name: firstSet(f.llmAgent, cfg.LLM.Agent), Model: firstSet(f.agentModel, cfg.LLM.AgentModel), Args: cfg.LLM.AgentArgs,
		},
		Dir:     root,
		Timeout: time.Duration(cfg.LLM.Timeout) * time.Second,
	})
	if err != nil || choice.Model == nil {
		return slowPath{notes: notes(choice.Note)}, err
	}
	cache, err := llm.NewCache(cfg.LLM.CacheDir)
	if err != nil {
		return slowPath{}, err
	}
	return slowPath{runner: llm.NewRunner(choice.Model, cache, cfg.LLM.MaxCalls), notes: notes(choice.Note)}, nil
}

// apiKey reads the endpoint's key from llm.api-key-file, else from the
// environment variable llm.api-key-env names; no key is fine for a local
// server. Keys are never part of the config itself.
func apiKey(c config.LLM) (string, error) {
	if c.APIKeyFile != "" {
		return readKeyFile(c.APIKeyFile)
	}
	if c.APIKeyEnv != "" {
		return os.Getenv(c.APIKeyEnv), nil
	}
	return "", nil
}

// readKeyFile reads a key file; a leading ~/ is the home directory.
func readKeyFile(path string) (string, error) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.Wrap(err, "llm.api-key-file")
		}
		path = filepath.Join(home, rest)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.Wrap(err, "llm.api-key-file")
	}
	return strings.TrimSpace(string(data)), nil
}

// firstSet is the flag or environment value when given, else the config's.
func firstSet(override, configured string) string {
	if override != "" {
		return override
	}
	return configured
}

func notes(note string) []string {
	if note == "" {
		return nil
	}
	return []string{note}
}
