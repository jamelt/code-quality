package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"

	"github.com/pkg/errors"
	"golang.org/x/tools/go/callgraph/rta"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"

	"codequality/base"
	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// program is one type-checked module ready for reachability analysis.
type program struct {
	fset    *token.FileSet
	prog    *ssa.Program
	initial []*packages.Package
	roots   []*ssa.Function
}

// Deadcode reports functions in the given files that no main package of
// their module can reach, as golang.org/x/tools/cmd/deadcode does (Rapid Type
// Analysis). It type-checks whole modules, so it is the slow rule.
func Deadcode(files []*source.File, r *config.Rule) ([]model.Finding, error) {
	if !r.Enabled {
		return nil, nil
	}
	inScope := map[string]*source.File{}
	for _, f := range files {
		if r.Applies(f.Rel) {
			inScope[f.Abs] = f
		}
	}
	var out []model.Finding
	for _, mod := range moduleDirs(inScope) {
		fs, err := moduleDeadcode(mod, inScope, r.Tests)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
	}
	base.Sort(out)
	return out, nil
}

func moduleDeadcode(dir string, inScope map[string]*source.File, tests bool) ([]model.Finding, error) {
	p, err := loadProgram(dir, tests)
	if err != nil || p == nil {
		return nil, err
	}
	live := p.reachable()
	var out []model.Finding
	seen := map[token.Position]bool{}
	for _, fn := range p.sourceFuncs() {
		pos := p.fset.Position(fn.Pos())
		f := inScope[pos.Filename]
		if f == nil || live[pos] || seen[pos] {
			continue
		}
		seen[pos] = true
		fd := withEnd(f, newFinding(f, model.Finding{Rule: model.RuleDeadcode, Line: pos.Line}))
		fd.Value = fd.EndLine - fd.Line + 1 // the biggest dead functions rank first
		fd.Message = fmt.Sprintf("unreachable from every main package (%d lines)", fd.Value)
		out = append(out, fd)
	}
	return out, nil
}

func loadProgram(dir string, tests bool) (*program, error) {
	cfg := &packages.Config{Mode: packages.LoadAllSyntax | packages.NeedModule, Dir: dir, Tests: tests}
	initial, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, errors.Wrapf(err, "load packages in %s", dir)
	}
	if n := packages.PrintErrors(initial); n > 0 {
		return nil, errors.Errorf("deadcode: %d package errors in %s", n, dir)
	}
	prog, pkgs := ssautil.AllPackages(initial, ssa.InstantiateGenerics)
	var roots []*ssa.Function
	for _, m := range ssautil.MainPackages(pkgs) {
		roots = append(roots, m.Func("init"), m.Func("main"))
	}
	if len(roots) == 0 {
		return nil, nil // a library has no entry points to measure from
	}
	prog.Build()
	return &program{fset: prog.Fset, prog: prog, initial: initial, roots: roots}, nil
}

// program

// reachable holds the positions of live functions; test variants of a
// package repeat functions, so liveness is keyed by position.
func (p *program) reachable() map[token.Position]bool {
	res := rta.Analyze(p.roots, false)
	live := map[token.Position]bool{}
	for fn := range res.Reachable {
		if fn.Pos().IsValid() {
			live[p.fset.Position(fn.Pos())] = true
		}
	}
	return live
}

func (p *program) sourceFuncs() []*ssa.Function {
	var out []*ssa.Function
	packages.Visit(p.initial, nil, func(pkg *packages.Package) {
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				if obj, ok := pkg.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					out = append(out, p.prog.FuncValue(obj))
				}
			}
		}
	})
	return out
}

// moduleDirs are the directories of the go.mod files enclosing the files.
func moduleDirs(files map[string]*source.File) []string {
	dirs, mods := map[string]bool{}, map[string]bool{}
	var out []string
	for abs := range files {
		dir := filepath.Dir(abs)
		if dirs[dir] {
			continue
		}
		dirs[dir] = true
		if mod := moduleDir(dir); mod != "" && !mods[mod] {
			mods[mod] = true
			out = append(out, mod)
		}
	}
	sort.Strings(out)
	return out
}

func moduleDir(dir string) string {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
