package config

import (
	"regexp"
	"strings"

	"github.com/pkg/errors"
)

// Config

// Excluded reports whether the root-relative slash path is out of scope.
func (c *Config) Excluded(rel string) bool {
	return matchAny(c.exclude, rel)
}

func (c *Config) compile() error {
	var err error
	if c.exclude, err = compileAll(c.Exclude); err != nil {
		return errors.Wrap(err, "exclude")
	}
	if c.LLM.index, err = compileAll(c.LLM.Index); err != nil {
		return errors.Wrap(err, "llm.index")
	}
	if c.Report.Top <= 0 {
		c.Report.Top = 20
	}
	for name, r := range c.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	if err := c.Frontend.compile(); err != nil {
		return errors.Wrap(err, "frontend")
	}
	if err := c.I18N.compile(); err != nil {
		return err
	}
	if err := c.Shell.compile(); err != nil {
		return err
	}
	if err := c.Python.compile(); err != nil {
		return errors.Wrap(err, "python")
	}
	if err := c.Java.compile(); err != nil {
		return errors.Wrap(err, "java")
	}
	return errors.Wrap(c.Rust.compile(), "rust")
}

// LLM

// Indexed reports whether the file at rel is shared code for the reuse index.
func (l *LLM) Indexed(rel string) bool {
	return matchAny(l.index, rel)
}

// Rules

// Gates reports whether findings of the named rule can fail a run.
func (rs *Rules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *Rules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *Rules) byName() map[string]*Rule {
	rules := rs.BaseRules.byName()
	rules["namedresults"] = &rs.NamedResults
	return rules
}

// Rule

// Applies reports whether the rule runs on the file at rel.
func (r *Rule) Applies(rel string) bool {
	if !r.Enabled || (strings.HasSuffix(rel, "_test.go") && !r.Tests) {
		return false
	}
	return !r.Excludes(rel)
}

// Excludes reports whether the rule's own exclusions cover the file at rel.
func (r *Rule) Excludes(rel string) bool {
	return matchAny(r.exclude, rel)
}

func (r *Rule) compile() error {
	var err error
	if r.exclude, err = compileAll(r.Exclude); err != nil {
		return err
	}
	if r.DependencyTypes != "" {
		if r.dependency, err = regexp.Compile(r.DependencyTypes); err != nil {
			return errors.Wrap(err, "dependency-types")
		}
	}
	if r.Constructors != "" {
		if r.constructor, err = regexp.Compile(r.Constructors); err != nil {
			return errors.Wrap(err, "constructors")
		}
	}
	for i := range r.Deny {
		if r.Deny[i].allowIn, err = compileAll(r.Deny[i].AllowIn); err != nil {
			return errors.Wrapf(err, "deny %s", r.Deny[i].Pkg)
		}
	}
	return nil
}

// IsDependencyType reports whether a type name counts as a dependency.
func (r *Rule) IsDependencyType(name string) bool {
	return r.dependency != nil && r.dependency.MatchString(name)
}

// IsConstructorName reports whether a function name counts as a constructor
// for the signature rule.
func (r *Rule) IsConstructorName(name string) bool {
	return r.constructor != nil && r.constructor.MatchString(name)
}

// DenyRule

// Forbids reports whether a file at rel may not import path.
func (d *DenyRule) Forbids(path, rel string) bool {
	if path != d.Pkg && !strings.HasPrefix(path, d.Pkg+"/") {
		return false
	}
	return !matchAny(d.allowIn, rel)
}

func compileAll(patterns []string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, errors.Wrapf(err, "pattern %q", p)
		}
		out = append(out, re)
	}
	return out, nil
}

func matchAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
