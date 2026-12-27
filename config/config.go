// Package config reads the checker's thresholds and exclusions. Defaults match
// golangci-lint v1.64 (funlen 60/40, gocognit 15, nestif 4, dupl 80); a YAML file overrides any part of them.
package config

import (
	"bytes"
	"os"
	"regexp"

	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"
)

// Config is the whole checker configuration.
type Config struct {
	// Exclude holds regexps matched against slash paths relative to the root.
	Exclude []string `yaml:"exclude"`
	// SkipGenerated skips files marked "Code generated ... DO NOT EDIT".
	SkipGenerated bool   `yaml:"skip-generated"`
	Report        Report `yaml:"report"`
	Score         Score  `yaml:"score"`
	LLM           LLM    `yaml:"llm"`
	Rules         Rules  `yaml:"rules"`
	// Frontend configures `codequality web`; Rules above are the Go rules.
	Frontend Frontend `yaml:"frontend"`
	// I18N configures `codequality i18n`, the message catalogues.
	I18N I18N `yaml:"i18n"`
	// Shell configures `codequality bash`, the shell scripts.
	Shell Shell `yaml:"shell"`
	// Python configures `code-quality python`.
	Python Python `yaml:"python"`
	// Java configures `code-quality java`.
	Java Java `yaml:"java"`
	// Rust configures `code-quality rust`.
	Rust Rust `yaml:"rust"`

	exclude []*regexp.Regexp
}

// Report shapes the human report.
type Report struct {
	Top int `yaml:"top"` // rows per ranking table
}

// Score turns findings into a debt estimate: each finding costs Minutes
// plus PerUnit for every unit over its limit (see Rule), and density is
// minutes per 1,000 lines. Grades are the upper density bounds of A to D;
// anything above the last is E.
type Score struct {
	Grades []float64 `yaml:"grades"`
}

// LLM shapes the opt-in slow path (--llm). Provider picks the backend:
// auto (opencode, else the endpoint, else skip), opencode, openai (any
// OpenAI-compatible endpoint) or command (a program of your own; see
// llm.Command). Keys never live in the config: name an environment
// variable or a file that holds the key.
type LLM struct {
	Provider string `yaml:"provider"`
	// OpencodeModel is provider/model#variant for the opencode backend; it is
	// used only when opencode lists that model.
	OpencodeModel string `yaml:"opencode-model"`
	// URL and Model are the OpenAI-compatible endpoint used when opencode
	// cannot be.
	URL   string `yaml:"url"`
	Model string `yaml:"model"`
	// APIKeyEnv names the environment variable holding the endpoint's key;
	// APIKeyFile is a file holding it (~ is the home directory). Both are
	// optional: a local server needs no key.
	APIKeyEnv  string `yaml:"api-key-env"`
	APIKeyFile string `yaml:"api-key-file"`
	// Command is the command provider's argv: it reads {"system","user"}
	// JSON on stdin and prints {"findings": [...]} on stdout.
	Command []string `yaml:"command"`
	// Agent is the agent provider's CLI (claude, codex, gemini, ...; see
	// code-quality's README); AgentModel is passed with its model flag and
	// AgentArgs are added to its command line.
	Agent      string   `yaml:"agent"`
	AgentModel string   `yaml:"agent-model"`
	AgentArgs  []string `yaml:"agent-args"`

	MaxCalls int `yaml:"max-calls"` // uncached calls per run
	// OpencodeAgent is the agent opencode runs for the slow path: a
	// read-only one, so a review can never change files.
	OpencodeAgent string `yaml:"opencode-agent"`
	Timeout       int    `yaml:"timeout"`   // seconds per call
	CacheDir      string `yaml:"cache-dir"` // default: the user cache directory
	Top           int    `yaml:"top"`       // full runs ask about this many costliest functions
	// Index holds path regexps of shared code the reuse check offers as
	// alternatives (exported functions with their first doc line).
	Index []string `yaml:"index"`

	index []*regexp.Regexp
}

// Rules are the Go rules: the base every language shares, and Go's own.
// Field names follow golangci-lint so its settings carry over unchanged.
type Rules struct {
	BaseRules    `yaml:",inline"`
	NamedResults Rule `yaml:"namedresults"`
}

// Rule is the settings of one rule; each rule reads only the fields it needs.
type Rule struct {
	Enabled bool `yaml:"enabled"`
	// ReportOnly shows the rule's findings but never fails a run: for
	// heuristics, and for metrics that only add context.
	ReportOnly bool `yaml:"report-only"`
	// Tests applies the rule to test files too; ReportOnlyTests keeps their
	// findings from failing a run.
	Tests           bool `yaml:"tests"`
	ReportOnlyTests bool `yaml:"report-only-tests"`
	// Exclude holds extra path regexps for this rule only.
	Exclude []string `yaml:"exclude"`

	// Minutes and PerUnit price a finding for the debt score: a fix costs
	// Minutes, plus PerUnit per unit over the limit (per line for clones,
	// commented-out code and dead functions). Report-only rules cost nothing.
	Minutes float64 `yaml:"minutes"`
	PerUnit float64 `yaml:"per-unit"`

	MinComplexity  int  `yaml:"min-complexity"`  // gocognit, gocyclo: > ; nestif: >=
	Lines          int  `yaml:"lines"`           // funlen
	Statements     int  `yaml:"statements"`      // funlen
	IgnoreComments bool `yaml:"ignore-comments"` // funlen
	Threshold      int  `yaml:"threshold"`       // dupl, in tokens
	MinOccurrences int  `yaml:"min-occurrences"` // magicstrings: repeated uses in one file
	MinMethods     int  `yaml:"min-methods"`     // cohesion: smallest type checked
	MaxParams      int  `yaml:"max-params"`      // signature
	MaxResults     int  `yaml:"max-results"`     // signature: flag above
	// Constructors is a regexp on the names of functions without a receiver
	// that return a value: the signature rule does not count their parameters,
	// so constructor-based dependency injection (NewX(deps...)) passes.
	Constructors string   `yaml:"constructors"`
	MaxComments  int      `yaml:"max-comments"`  // commentdensity: comment lines in a body
	MaxOperators int      `yaml:"max-operators"` // condition: && and || in one condition
	MaxMethods   int      `yaml:"max-methods"`   // typesize: methods of one type or class
	Methods      []string `yaml:"methods"`       // testassert
	StructSuffix string   `yaml:"struct-suffix"` // funcfields
	// DependencyTypes is a regexp on type names that count as dependencies
	// for the setter rule.
	DependencyTypes string     `yaml:"dependency-types"`
	Deny            []DenyRule `yaml:"deny"`         // imports
	MaxProps        int        `yaml:"max-props"`    // web props
	MaxDepth        int        `yaml:"max-depth"`    // web templatedepth
	Script          string     `yaml:"script"`       // web blocklang: <script lang>
	Template        string     `yaml:"template"`     // web blocklang: <template lang>
	Style           string     `yaml:"style"`        // web blocklang: <style lang>
	Allow           []string   `yaml:"allow"`        // emits: event names or last words; magicstrings: exact literal values
	PhraseWords     int        `yaml:"phrase-words"` // msgid: short phrases up to this many words
	// KeepPrefixes (msgid) are ID prefixes a project looks up by building the
	// key at runtime (a settings page's "setting_" + name): such IDs have no
	// literal users, so the rule never asks to delete or rename one, and a
	// duplicate of one is the entry to delete.
	KeepPrefixes []string `yaml:"keep-prefixes"`

	exclude     []*regexp.Regexp
	dependency  *regexp.Regexp
	constructor *regexp.Regexp
}

// DenyRule forbids importing Pkg (or a package under it) outside AllowIn.
type DenyRule struct {
	Pkg     string   `yaml:"pkg"`
	AllowIn []string `yaml:"allow-in"` // path regexps where the import is fine
	Reason  string   `yaml:"reason"`

	allowIn []*regexp.Regexp
}

// Load reads the YAML file at path over the defaults.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "read config")
	}
	return Parse(data, path)
}

// Parse reads YAML over the defaults; empty data gives the defaults. name
// labels errors.
func Parse(data []byte, name string) (*Config, error) {
	cfg := Default()
	if len(bytes.TrimSpace(data)) > 0 {
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(cfg); err != nil {
			return nil, errors.Wrapf(err, "parse config %s", name)
		}
	}
	return cfg, cfg.compile()
}

// Default is the configuration used when no file is given.
func Default() *Config {
	return &Config{
		Exclude: []string{
			`(^|/)vendor/`, `(^|/)testdata/`, `(^|/)node_modules/`, `(^|/)\.venv/`,
			`(^|/)mocks?/`, `(^|/|_)mocks?\.go$`, `\.pb\.go$`,
		},
		SkipGenerated: true,
		Report:        Report{Top: 20},
		Score:         Score{Grades: []float64{50, 125, 250, 500}}, // golang.org/x/tools grades C
		LLM: LLM{
			Provider: "auto", APIKeyEnv: "CODEQUALITY_LLM_API_KEY",
			MaxCalls: 20, OpencodeAgent: "plan", Timeout: 600, Top: 10,
		},
		Rules:    goRules(),
		Frontend: defaultFrontend(),
		Shell:    defaultShell(),
		Python:   defaultPython(),
		Java:     defaultJava(),
		Rust:     defaultRust(),
		I18N:     defaultI18N(),
	}
}

// goRules are the Go rules' defaults: the shared base, and what Go decides
// for itself.
func goRules() Rules {
	rs := Rules{
		BaseRules:    baseRules(),
		NamedResults: Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 3},
	}
	rs.Signature.MaxResults = 2
	rs.TestAssert.Methods = []string{"Error", "Errorf", "Fatal", "Fatalf"}
	rs.Setter.DependencyTypes = `(` + dependencyNames + `)$`
	return rs
}
