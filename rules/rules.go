// Package rules holds the checks. Per-file checks only need syntax, so they
// run on every core; duplication looks across files and dead code needs the
// type-checked program.
package rules

import (
	"fmt"
	"go/ast"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"codequality/base"
	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// Checker runs the per-file rules with one configuration.
type Checker struct {
	rules *config.Rules
}

type fileCheck struct {
	rule *config.Rule
	run  func(*source.File, *config.Rule) []model.Finding
}

// New returns a checker for cfg's rules.
func New(cfg *config.Config) *Checker {
	return &Checker{rules: &cfg.Rules}
}

// Checker

// Files checks every file in parallel and returns findings sorted by position.
func (c *Checker) Files(files []*source.File) []model.Finding {
	results := make([][]model.Finding, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range jobs {
				results[i] = c.File(files[i])
			}
		})
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var out []model.Finding
	for _, r := range results {
		out = append(out, r...)
	}
	base.Sort(out)
	return out
}

// File runs every per-file rule that applies to f.
func (c *Checker) File(f *source.File) []model.Finding {
	var out []model.Finding
	for _, fc := range c.checks() {
		if fc.rule.Applies(f.Rel) {
			out = append(out, fc.run(f, fc.rule)...)
		}
	}
	return out
}

func (c *Checker) checks() []fileCheck {
	r := c.rules
	testAssert := r.TestAssert
	testAssert.Tests = true // the rule exists for tests
	return []fileCheck{
		{&r.Gocognit, cognitive},
		{&r.Gocyclo, cyclomatic},
		{&r.Funlen, funlen},
		{&r.Nestif, nesting},
		{&r.EarlyReturn, earlyReturns},
		{&r.Signature, signatures},
		{&r.NamedResults, namedResults},
		{&r.FlagParam, flagParams},
		{&r.CommentedCode, commentedCode},
		{&testAssert, testAssertions},
		{&r.Imports, imports},
		{&r.Init, initOperations},
		{&r.Setter, setters},
		{&r.FuncFields, funcFields},
		{&r.RestateDoc, restatedDocs},
		{&r.CommentDensity, commentDensity},
		{&r.Stepdown, stepdown},
		{&r.Mnd, magicNumbers},
		{&r.MagicStrings, magicStrings},
		{&r.Swallowed, swallowedErrors},
		{&r.Condition, complexConditions},
		{&r.Negation, negations},
		{&r.FileSize, fileSize},
		{&r.NoiseComment, noiseComments},
	}
}

// importName is the local name of the import of path in f, or "".
func importName(f *ast.File, path string) string {
	for _, spec := range f.Imports {
		if importPath(spec) != path {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return path[strings.LastIndex(path, "/")+1:]
	}
	return ""
}

// importPath is an import's path. go/parser only accepts well-formed string
// literals there, so a failure to unquote one is a bug, not bad input.
func importPath(spec *ast.ImportSpec) string {
	p, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		panic(fmt.Sprintf("go/parser accepted the import path %s: %v", spec.Path.Value, err))
	}
	return p
}

// newFinding fills in fd's file, package and function from f.
func newFinding(f *source.File, fd model.Finding) model.Finding {
	fd.File, fd.Package, fd.Func = f.Rel, f.Dir, f.FuncAt(fd.Line)
	return fd
}
