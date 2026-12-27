package config

import (
	"regexp"
	"strings"

	"github.com/pkg/errors"
)

// Python configures `code-quality python`. Concepts shared with Go keep the
// Go rule names, limits and prices, so all languages report on one scale.
type Python struct {
	// Projects are uv project directories (pyproject.toml and a .venv),
	// relative to the root.
	Projects []string `yaml:"projects"`
	// Exclude holds extra path regexps for Python only.
	Exclude []string `yaml:"exclude"`
	// Tests are path regexps for test files.
	Tests []string    `yaml:"tests"`
	Rules PythonRules `yaml:"rules"`

	exclude, tests []*regexp.Regexp
}

// PythonRules holds one block per Python rule.
type PythonRules struct {
	Gocognit       Rule `yaml:"gocognit"`
	Gocyclo        Rule `yaml:"gocyclo"`
	Funlen         Rule `yaml:"funlen"`
	Nestif         Rule `yaml:"nestif"`
	Dupl           Rule `yaml:"dupl"`
	Signature      Rule `yaml:"signature"`
	FlagParam      Rule `yaml:"flagparam"`
	EarlyReturn    Rule `yaml:"earlyreturn"`
	CommentedCode  Rule `yaml:"commentedcode"`
	CommentDensity Rule `yaml:"commentdensity"`
	RestateDoc     Rule `yaml:"restatedoc"`
	Stepdown       Rule `yaml:"stepdown"`
	Mnd            Rule `yaml:"mnd"`
	MagicStrings   Rule `yaml:"magicstrings"`
	Swallowed      Rule `yaml:"swallowed"`
	Condition      Rule `yaml:"condition"`
	Negation       Rule `yaml:"negation"`
	FileSize       Rule `yaml:"filesize"`
	TypeSize       Rule `yaml:"typesize"`
	NoiseComment   Rule `yaml:"noisecomment"`
	Cohesion       Rule `yaml:"cohesion"`
	Passthrough    Rule `yaml:"passthrough"`
	Setter         Rule `yaml:"setter"`
	TestAssert     Rule `yaml:"testassert"`
	Imports        Rule `yaml:"imports"`
	Deadcode       Rule `yaml:"deadcode"`
	Parse          Rule `yaml:"parse"`
}

func defaultPython() Python {
	return Python{
		Projects: []string{"."},
		Exclude:  []string{`(^|/)\.venv/`, `(^|/)build/`, `(^|/)dist/`},
		Tests:    []string{`(^|/)tests?/`, `(^|/)test_[^/]*\.py$`, `_test\.py$`, `(^|/)conftest\.py$`},
		Rules: PythonRules{
			// Tests meet the same standard, report-only there for now.
			Gocognit:       Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MinComplexity: 15, Minutes: 10, PerUnit: 2},
			Gocyclo:        Rule{Enabled: true, Tests: true, ReportOnly: true, MinComplexity: 15, Minutes: 5, PerUnit: 1},
			Funlen:         Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Lines: 60, Statements: 40, Minutes: 10, PerUnit: 0.5},
			Nestif:         Rule{Enabled: true, Tests: true, MinComplexity: 4, Minutes: 10, PerUnit: 3},
			Dupl:           Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Threshold: 80, Minutes: 15, PerUnit: 0.5},
			Signature:      Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MaxParams: 3, MaxResults: 2, Minutes: 10, PerUnit: 5},
			FlagParam:      Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 15},
			EarlyReturn:    Rule{Enabled: true, Tests: true, Minutes: 2},
			CommentedCode:  Rule{Enabled: true, Tests: true, Minutes: 2, PerUnit: 0.2, Allow: []string{`^#\s*(fmt|py\w+|type|noqa|ruff|mypy|pragma)\b`}},
			CommentDensity: Rule{Enabled: true, Tests: true, ReportOnly: true, MaxComments: 6, Minutes: 10, PerUnit: 1},
			RestateDoc:     Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
			Stepdown:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
			Mnd:            Rule{Enabled: true, ReportOnly: true, Minutes: 2}, // ruff PLR2004: comparisons
			MagicStrings:   Rule{Enabled: true, ReportOnly: true, Minutes: 2, MinOccurrences: 3},
			Swallowed:      Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 10},
			Condition:      Rule{Enabled: true, Tests: true, ReportOnly: true, MaxOperators: 3, Minutes: 5, PerUnit: 1},
			Negation:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
			FileSize:       Rule{Enabled: true, Tests: true, ReportOnly: true, Lines: 500, Minutes: 30, PerUnit: 0.1},
			TypeSize:       Rule{Enabled: true, ReportOnly: true, MaxMethods: 20, Minutes: 30, PerUnit: 2},
			NoiseComment:   Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
			Cohesion:       Rule{Enabled: true, ReportOnly: true, MinMethods: 4, Minutes: 60, PerUnit: 30},
			Passthrough:    Rule{Enabled: true, Minutes: 30, PerUnit: 5},
			Setter: Rule{
				Enabled: true, Minutes: 20,
				DependencyTypes: `(Service|Client|Store|Repo|Repository|Manager|Provider|Factory|Handler|Logger|Runner|Driver|Backend|Executor|Engine|DB|Conn|Pool|Session)$`,
			},
			TestAssert: Rule{Enabled: true, Tests: true, Minutes: 1},
			Imports:    Rule{Enabled: true, Tests: true, Minutes: 15},
			Deadcode:   Rule{Enabled: false, ReportOnly: true, Minutes: 5, PerUnit: 0.2},
			Parse:      Rule{Enabled: true, Tests: true, Minutes: 30},
		},
	}
}

// Python

// Excluded reports whether the root-relative path is out of scope for python.
func (p *Python) Excluded(rel string) bool {
	return matchAny(p.exclude, rel)
}

// Applies reports whether rule r runs on the file at rel.
func (p *Python) Applies(r *Rule, rel string) bool {
	if !r.Enabled || (!r.Tests && p.IsTest(rel)) {
		return false
	}
	return !r.Excludes(rel)
}

// IsTest reports whether the file at rel is a test.
func (p *Python) IsTest(rel string) bool {
	return matchAny(p.tests, rel)
}

func (p *Python) compile() error {
	var err error
	if p.exclude, err = compileAll(p.Exclude); err != nil {
		return errors.Wrap(err, "exclude")
	}
	if p.tests, err = compileAll(p.Tests); err != nil {
		return errors.Wrap(err, "tests")
	}
	for name, r := range p.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	if _, err := compileAll(p.Rules.CommentedCode.Allow); err != nil {
		return errors.Wrap(err, "rules.commentedcode.allow")
	}
	return nil
}

// PythonRules

// Gates reports whether findings of the named rule can fail a run.
func (rs *PythonRules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *PythonRules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *PythonRules) byName() map[string]*Rule {
	return map[string]*Rule{
		"gocognit": &rs.Gocognit, "gocyclo": &rs.Gocyclo, "funlen": &rs.Funlen, "nestif": &rs.Nestif,
		"dupl": &rs.Dupl, "signature": &rs.Signature, "flagparam": &rs.FlagParam,
		"earlyreturn": &rs.EarlyReturn, "commentedcode": &rs.CommentedCode,
		"commentdensity": &rs.CommentDensity, "restatedoc": &rs.RestateDoc, "stepdown": &rs.Stepdown, "cohesion": &rs.Cohesion,
		"mnd": &rs.Mnd, "magicstrings": &rs.MagicStrings, "swallowed": &rs.Swallowed, "condition": &rs.Condition, "negation": &rs.Negation,
		"filesize": &rs.FileSize, "typesize": &rs.TypeSize, "noisecomment": &rs.NoiseComment,
		"passthrough": &rs.Passthrough, "setter": &rs.Setter, "testassert": &rs.TestAssert,
		"imports": &rs.Imports, "deadcode": &rs.Deadcode, "parse": &rs.Parse,
	}
}

// AllowPatterns compiles the rule's allow list as regexps (commentedcode:
// comment text that is never code, such as tool directives).
func (r *Rule) AllowPatterns() []*regexp.Regexp {
	out, _ := compileAll(r.Allow) // validated when the config was loaded
	return out
}

// DenyRule

// ForbidsModule reports whether the rule forbids importing the Python module
// (Pkg or a module under it) in the file at rel.
func (d *DenyRule) ForbidsModule(module, rel string) bool {
	if module != d.Pkg && !strings.HasPrefix(module, d.Pkg+".") {
		return false
	}
	return !matchAny(d.allowIn, rel)
}
