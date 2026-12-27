package config

import (
	"regexp"
	"strings"

	"github.com/pkg/errors"
)

// Rust configures code-quality rust.
type Rust struct {
	Exclude []string  `yaml:"exclude"`
	Tests   []string  `yaml:"tests"`
	Edition int       `yaml:"edition"`
	Rules   RustRules `yaml:"rules"`

	exclude, tests []*regexp.Regexp
}

// RustRules contains only rules the source checker implements.
type RustRules struct {
	Gocognit    Rule `yaml:"gocognit"`
	Gocyclo     Rule `yaml:"gocyclo"`
	Funlen      Rule `yaml:"funlen"`
	Nestif      Rule `yaml:"nestif"`
	Dupl        Rule `yaml:"dupl"`
	EarlyReturn Rule `yaml:"earlyreturn"`
	Signature   Rule `yaml:"signature"`
	FlagParam   Rule `yaml:"flagparam"`
	Imports     Rule `yaml:"imports"`
	FileSize    Rule `yaml:"filesize"`
	Parse       Rule `yaml:"parse"`
}

func defaultRust() Rust {
	var rules RustRules
	defaults := baseRules()
	shared := defaults.byName()
	for name, rule := range rules.byName() {
		if shared[name] != nil {
			*rule = *shared[name]
		}
	}
	rules.Parse = Rule{Enabled: true, Tests: true, Minutes: 30}
	return Rust{Tests: []string{`(^|/)tests/`}, Rules: rules}
}

func (r *Rust) compile() error {
	if r.Edition != 0 && !ValidRustEdition(r.Edition) {
		return errors.New("edition must be 2015, 2018, 2021, or 2024")
	}
	var err error
	if r.exclude, err = compileAll(r.Exclude); err != nil {
		return errors.Wrap(err, "exclude")
	}
	if r.tests, err = compileAll(r.Tests); err != nil {
		return errors.Wrap(err, "tests")
	}
	for name, rule := range r.Rules.byName() {
		if err := rule.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	if r.Rules.Dupl.Enabled && r.Rules.Dupl.Threshold < 1 {
		return errors.New("rules.dupl.threshold must be positive")
	}
	return nil
}

// ValidRustEdition reports whether the installed parser supports an edition.
func ValidRustEdition(edition int) bool {
	return edition == 2015 || edition == 2018 || edition == 2021 || edition == 2024
}

// Excluded and IsTest match repository-relative slash paths.
func (r *Rust) Excluded(rel string) bool { return matchAny(r.exclude, rel) }
func (r *Rust) IsTest(rel string) bool   { return matchAny(r.tests, rel) }

// Applies checks policy for a file or a span of Rust source.
func (r *Rust) Applies(rule *Rule, rel string, test bool) bool {
	return rule != nil && rule.Enabled && (rule.Tests || !test) && !rule.Excludes(rel)
}

// Get returns the rule named by a finding.
func (r *RustRules) Get(name string) *Rule { return r.byName()[name] }

// Gates reports whether the rule can fail a run.
func (r *RustRules) Gates(name string) bool {
	rule := r.Get(name)
	return rule != nil && !rule.ReportOnly
}

func (r *RustRules) byName() map[string]*Rule {
	return map[string]*Rule{
		"gocognit": &r.Gocognit, "gocyclo": &r.Gocyclo, "funlen": &r.Funlen,
		"nestif": &r.Nestif, "dupl": &r.Dupl, "earlyreturn": &r.EarlyReturn,
		"signature": &r.Signature, "flagparam": &r.FlagParam, "imports": &r.Imports,
		"filesize": &r.FileSize, "parse": &r.Parse,
	}
}

// ForbidsRustImport matches a written import on Rust path segment boundaries.
func (d *DenyRule) ForbidsRustImport(imported, rel string) bool {
	pkg := strings.TrimPrefix(d.Pkg, "::")
	return (pkg == imported || strings.HasPrefix(imported, pkg+"::")) && !matchAny(d.allowIn, rel)
}
