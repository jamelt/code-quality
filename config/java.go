package config

import (
	"regexp"

	"github.com/pkg/errors"
)

// Java configures `code-quality java`. Concepts shared with Go keep the Go
// rule names, limits and prices, so all languages report on one scale.
type Java struct {
	// Exclude holds extra path regexps for Java only.
	Exclude []string `yaml:"exclude"`
	// Tests are path regexps for test files.
	Tests []string `yaml:"tests"`
	// Release is the Java language level to parse; 0 is the JDK's own.
	Release int       `yaml:"release"`
	Rules   JavaRules `yaml:"rules"`

	exclude, tests []*regexp.Regexp
}

// JavaRules are the Java rules: the base every language shares, and parse.
type JavaRules struct {
	BaseRules `yaml:",inline"`
	Parse     Rule `yaml:"parse"`
}

func defaultJava() Java {
	rs := JavaRules{BaseRules: baseRules(), Parse: Rule{Enabled: true, Tests: true, Minutes: 30}}
	rs.TestAssert.Tests = true // the rule exists for tests
	// Spring-style collaborators join the shared names.
	rs.Setter.DependencyTypes = `(` + dependencyNames + `|Template|DataSource)$`
	rs.Deadcode.ReportOnly = true // only private methods, found by name
	return Java{
		Tests: []string{`(^|/)src/[^/]*[tT]est[^/]*/`, `(^|/)tests?/`, `(Test|Tests|TestCase|IT)\.java$`},
		Rules: rs,
	}
}

// Java

// Excluded reports whether the root-relative path is out of scope for Java.
func (j *Java) Excluded(rel string) bool {
	return matchAny(j.exclude, rel)
}

// Applies reports whether rule r runs on the file at rel.
func (j *Java) Applies(r *Rule, rel string) bool {
	if !r.Enabled || (!r.Tests && j.IsTest(rel)) {
		return false
	}
	return !r.Excludes(rel)
}

// IsTest reports whether the file at rel is a test.
func (j *Java) IsTest(rel string) bool {
	return matchAny(j.tests, rel)
}

func (j *Java) compile() error {
	var err error
	if j.exclude, err = compileAll(j.Exclude); err != nil {
		return errors.Wrap(err, "exclude")
	}
	if j.tests, err = compileAll(j.Tests); err != nil {
		return errors.Wrap(err, "tests")
	}
	for name, r := range j.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	return nil
}

// JavaRules

// Gates reports whether findings of the named rule can fail a run.
func (rs *JavaRules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *JavaRules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *JavaRules) byName() map[string]*Rule {
	rules := rs.BaseRules.byName()
	rules["parse"] = &rs.Parse
	return rules
}
